// Package responsecache caches buffered Laravel Go HTTP responses.
package responsecache

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/event"
	"go.laravel.com/web"
)

// Config holds application-scoped settings. Extension implementations must be safe
// for concurrent requests. Callbacks passed to New run after environment defaults.
type Config struct {
	Enabled                 bool
	Store                   string
	Lifetime                time.Duration
	Tags                    []string
	MinimumRequests         int
	MinimumRequestsLifetime time.Duration
	MinimumRequestsStore    string
	BypassHeader            string
	BypassValue             string
	IgnoredQueryParameters  []string
	ExcludedRequestHeaders  []string
	Debug                   DebugHeaders
	Profile                 Profile
	Hasher                  Hasher
	Serializer              Serializer
	Replacers               []Replacer
}

// DebugHeaders names optional diagnostic headers. Key is emitted only when
// Laravel's APP_DEBUG is also enabled.
type DebugHeaders struct {
	Enabled bool
	Time    string
	Status  string
	Age     string
	Key     string
}

// Package installs a response cache service and the responsecache:clear command.
// Middleware remains explicit so applications control ordering and route scope.
type Package struct{ configure []func(*Config) }

// New returns a repeatable package registration.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register installs a fresh service in the application.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Enabled:                 env.Bool("RESPONSE_CACHE_ENABLED", true),
		Store:                   env.String("RESPONSE_CACHE_DRIVER", app.Config().Cache.Store),
		Lifetime:                time.Duration(env.Int("RESPONSE_CACHE_LIFETIME", 604800)) * time.Second,
		MinimumRequests:         env.Int("RESPONSE_CACHE_MINIMUM_REQUESTS", 1),
		MinimumRequestsLifetime: time.Duration(env.Int("RESPONSE_CACHE_MINIMUM_REQUESTS_LIFETIME", 86400)) * time.Second,
		MinimumRequestsStore:    env.String("RESPONSE_CACHE_MINIMUM_REQUESTS_STORE", ""),
		BypassHeader:            env.String("CACHE_BYPASS_HEADER_NAME", ""),
		BypassValue:             env.String("CACHE_BYPASS_HEADER_VALUE", ""),
		IgnoredQueryParameters:  []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "gclid", "fbclid"},
		ExcludedRequestHeaders:  []string{"X-Livewire", "X-Livewire-Navigate", "X-Inertia"},
		Debug:                   DebugHeaders{Enabled: app.Config().App.Debug, Time: "X-Cache-Time", Status: "X-Cache-Status", Age: "X-Cache-Age", Key: "X-Cache-Key"},
		Profile:                 DefaultProfile{}, Hasher: DefaultHasher{}, Serializer: JSONSerializer{},
		Replacers: []Replacer{CSRFTokenReplacer{}},
	}
	if tag := env.String("RESPONSE_CACHE_TAG", ""); tag != "" {
		cfg.Tags = []string{tag}
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if cfg.Profile == nil || cfg.Hasher == nil || cfg.Serializer == nil {
		return errors.New("responsecache: profile, hasher and serializer are required")
	}
	if cfg.Lifetime < 0 || cfg.MinimumRequests < 1 || cfg.MinimumRequestsLifetime <= 0 {
		return errors.New("responsecache: invalid lifetime or minimum request settings")
	}
	if cfg.MinimumRequestsStore == "" {
		cfg.MinimumRequestsStore = cfg.Store
	}
	service := &Service{config: cfg}
	app.Services(service)
	app.Commands(&ClearCommand{})
	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(finalizeResponse{})
	})
	return nil
}

// Service owns cache policy. Stored data belongs to Laravel's configured store,
// not to a process-global map.
type Service struct{ config Config }

// From returns the service installed in ctx's application.
func From(ctx context.Context) *Service { return laravel.ServicesOf[*Service](ctx) }

// Key returns the canonical request identity before tag and invalidation versions.
func (s *Service) Key(r *web.Request) string {
	query := r.URL.Query()
	for _, name := range s.config.IgnoredQueryParameters {
		query.Del(name)
	}
	u := &url.URL{Host: strings.ToLower(r.Host), Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: query.Encode()}
	suffix, ok := r.Value(suffixKey{}).(string)
	if !ok {
		suffix = s.config.Profile.Suffix(r)
	}
	return s.config.Hasher.Hash(r, u.String(), suffix)
}

// Clear invalidates all response entries, or entries bearing any supplied tag.
// Other application cache values are never flushed. Old bytes expire naturally.
func (s *Service) Clear(ctx context.Context, tags ...string) error {
	if err := event.Dispatch(ctx, Clearing{}); err != nil {
		return err
	}
	names := []string{"all"}
	if len(tags) > 0 {
		names = nil
		for _, tag := range tags {
			names = append(names, "tag:"+tag)
		}
	}
	for _, name := range names {
		if err := s.rotate(ctx, name); err != nil {
			laravel.Report(ctx, event.Dispatch(ctx, ClearingFailed{Err: err}))
			return err
		}
	}
	return event.Dispatch(ctx, Cleared{})
}

// Forget invalidates the exact request, including its method, suffix and tags.
// Supply a request with custom headers, cookies or an IP when a custom hasher
// depends on them. WithSuffix selects another user's partition.
func (s *Service) Forget(r *web.Request, tags ...string) error {
	if err := event.Dispatch(r, Clearing{}); err != nil {
		return err
	}
	err := s.rotate(r, "request:"+s.requestID(r, tags))
	if err != nil {
		laravel.Report(r, event.Dispatch(r, ClearingFailed{Err: err}))
		return err
	}
	return event.Dispatch(r, Cleared{})
}

// ForgetURLs invalidates guest GET requests. URLs may be relative to APP_URL.
// Use Forget with a constructed request for other methods or user partitions.
func (s *Service) ForgetURLs(ctx context.Context, urls ...string) error {
	base, err := url.Parse(config.From(ctx).App.URL)
	if err != nil {
		return err
	}
	for _, target := range urls {
		u, err := url.Parse(target)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.ResolveReference(u).String(), nil)
		if err != nil {
			return err
		}
		request := web.NewRequest(req).WithContext(ctx)
		if err := s.Forget(WithSuffix(request, "")); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) requestID(r *web.Request, tags []string) string {
	tags = slices.Concat(s.config.Tags, tags)
	slices.Sort(tags)
	tags = slices.Compact(tags)
	return digest(append([]string{s.Key(r)}, tags...)...)
}

func (s *Service) storageKey(r *web.Request, tags []string) (string, error) {
	id := s.requestID(r, tags)
	names := []string{"all", "request:" + id}
	for _, tag := range slices.Concat(s.config.Tags, tags) {
		names = append(names, "tag:"+tag)
	}
	slices.Sort(names)
	names = slices.Compact(names)
	versions := []string{id}
	for _, name := range names {
		value, err := s.version(r, name)
		if err != nil {
			return "", err
		}
		versions = append(versions, value)
	}
	return "responsecache:entry:" + digest(versions...), nil
}

// Random versions prevent an expired generation from resurrecting older entries.
// Writers keep the versions they read before rendering, so an overlapping clear
// also invalidates in-flight writes and stale refreshes.
func (s *Service) version(ctx context.Context, name string) (string, error) {
	store := cache.Named(ctx, s.config.Store)
	key := "responsecache:version:" + digest(name)
	if value, ok, err := store.Get[string](ctx, key); err != nil || ok {
		return value, err
	}
	value := rand.Text()
	added, err := store.Add(ctx, key, value, 365*24*time.Hour)
	if err != nil || added {
		return value, err
	}
	value, _, err = store.Get[string](ctx, key)
	return value, err
}

func (s *Service) rotate(ctx context.Context, name string) error {
	return cache.Named(ctx, s.config.Store).Put(ctx, "responsecache:version:"+digest(name), rand.Text(), 365*24*time.Hour)
}

func digest(fields ...string) string {
	data, _ := json.Marshal(fields)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// ClearCommand clears responses, optionally for one guest GET URL.
type ClearCommand struct{ url string }

func (*ClearCommand) Name() string        { return "responsecache:clear" }
func (*ClearCommand) Description() string { return "Clear the response cache" }
func (c *ClearCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.url, "url", "", "Only clear this guest GET URL")
}
func (c *ClearCommand) Run(ctx context.Context, out *console.Console) error {
	var err error
	if c.url == "" {
		err = From(ctx).Clear(ctx)
	} else {
		err = From(ctx).ForgetURLs(ctx, c.url)
	}
	if err != nil {
		return err
	}
	out.Info("Response cache cleared!")
	return nil
}

var _ laravel.Package = (*Package)(nil)
