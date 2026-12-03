package responsecache

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/event"
	"go.laravel.com/web"
)

type suffixKey struct{}
type vetoKey struct{}
type admission struct {
	mu       sync.Mutex
	skipped  bool
	counts   map[string]bool
	response *web.Response
}

type finalizeResponse struct{}

func (finalizeResponse) Handle(r *web.Request, next web.Next) *web.Response {
	state := &admission{counts: map[string]bool{}}
	r = r.WithContext(context.WithValue(r.Context(), vetoKey{}, state))
	res := next(r)
	state.mu.Lock()
	state.response = res
	state.skipped = state.skipped || r.Err() != nil
	state.mu.Unlock()
	return res
}

// WithSuffix overrides the profile's partition for a request, including an empty
// string to explicitly select the guest partition.
func WithSuffix(r *web.Request, suffix string) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), suffixKey{}, suffix))
}

// DoNotCache disables reads and writes when ordered before CacheResponse. When
// nested inside caching it vetoes writes only, because a hit skips inner middleware.
type DoNotCache struct{}

func (DoNotCache) Handle(r *web.Request, next web.Next) *web.Response {
	if state, ok := r.Value(vetoKey{}).(*admission); ok {
		state.mu.Lock()
		state.skipped = true
		state.mu.Unlock()
		return next(r)
	}
	return next(r.WithContext(context.WithValue(r.Context(), vetoKey{}, &admission{skipped: true})))
}

// CacheResponse caches responses for Lifetime, or the profile's default when nil.
// A pointer to zero explicitly disables storage. Tags scope lookup and clearing.
type CacheResponse struct {
	Lifetime *time.Duration
	Tags     []string
}

// For returns middleware with an explicit lifetime and optional tags.
func For(lifetime time.Duration, tags ...string) CacheResponse {
	return CacheResponse{Lifetime: &lifetime, Tags: tags}
}
func (m CacheResponse) Handle(r *web.Request, next web.Next) *web.Response {
	return From(r).handle(r, next, m.Lifetime, 0, m.Tags)
}

// FlexibleCacheResponse serves stale responses for Grace after Lifetime elapses.
// Refresh runs after the response is sent, under a distributed per-entry lock.
// Use only read-only handlers. Refresh does not replay the outer middleware stack.
type FlexibleCacheResponse struct {
	Lifetime time.Duration
	Grace    time.Duration
	Tags     []string
}

func (m FlexibleCacheResponse) Handle(r *web.Request, next web.Next) *web.Response {
	return From(r).handle(r, next, &m.Lifetime, m.Grace, m.Tags)
}

type entry struct {
	Response   []byte    `json:"response"`
	CreatedAt  time.Time `json:"created_at"`
	FreshUntil time.Time `json:"fresh_until"`
}

// Hit describes a cache hit without retaining the live request in queued listeners.
type Hit struct {
	URL, Key string
	Age      time.Duration
	Tags     []string
}

// Missed describes an admitted request without a usable cached response.
type Missed struct{ URL, Key string }

// Clearing is dispatched before invalidation.
type Clearing struct{}

// Cleared is dispatched after successful invalidation.
type Cleared struct{}

// ClearingFailed is dispatched if the cache store rejects invalidation.
type ClearingFailed struct{ Err error }

func (s *Service) handle(r *web.Request, next web.Next, lifetime *time.Duration, grace time.Duration, tags []string) *web.Response {
	if !s.config.Enabled || !s.config.Profile.Enabled(r) || !s.config.Profile.ShouldCacheRequest(r) || s.bypass(r) {
		return next(r)
	}
	state, ok := r.Value(vetoKey{}).(*admission)
	if !ok {
		state = &admission{counts: map[string]bool{}}
		r = r.WithContext(context.WithValue(r.Context(), vetoKey{}, state))
	}
	state.mu.Lock()
	skipped := state.skipped
	state.mu.Unlock()
	if skipped {
		return next(r)
	}
	ttl := s.config.Profile.Lifetime(r, s.config.Lifetime)
	if lifetime != nil {
		ttl = *lifetime
	}
	if ttl <= 0 || grace < 0 || grace > time.Duration(1<<63-1)-ttl {
		return next(r)
	}
	key, err := s.storageKey(r, tags)
	if err != nil {
		r.Report(err)
		return next(r)
	}
	store := cache.Named(r, s.config.Store)
	value, found, err := store.Get[entry](r, key)
	if err != nil {
		r.Report(err)
	}
	if err == nil && found {
		cached, err := s.config.Serializer.Deserialize(value.Response)
		if err == nil {
			err = s.replace(r, &cached, false)
		}
		if err == nil {
			age := date.Now(r).Sub(value.CreatedAt)
			res := &web.Response{Status: cached.Status, Header: cached.Header, Body: cached.Body}
			s.debug(r, res, true, key, value.CreatedAt)
			if grace > 0 && !date.Now(r).Before(value.FreshUntil) {
				r.OnFinish(func() {
					ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
					defer cancel()
					_, err := store.Lock(key+":refresh", time.Minute).Run(ctx, func(ctx context.Context) error {
						latest, exists, err := store.Get[entry](ctx, key)
						if err != nil || !exists || !latest.CreatedAt.Equal(value.CreatedAt) {
							return err
						}
						refresh := r.WithContext(ctx)
						response := next(refresh)
						return s.store(refresh, response, key, ttl, grace, state)
					})
					if err != nil {
						laravel.Report(ctx, err)
					}
				})
			}
			if err := event.Dispatch(r, Hit{URL: r.URL.String(), Key: key, Age: age, Tags: append([]string(nil), tags...)}); err != nil {
				return web.Fail(err)
			}
			return res
		}
		r.Report(fmt.Errorf("responsecache: reading cached response: %w", err))
	}
	response := next(r)
	approvedStatus, approvedType := response.Status, mediaType(response)
	s.debug(r, response, false, key, time.Time{})
	if err := event.Dispatch(r, Missed{URL: r.URL.String(), Key: key}); err != nil {
		return web.Fail(err)
	}
	r.OnFinish(func() {
		state.mu.Lock()
		final := state.response
		state.mu.Unlock()
		if final == nil {
			final = response
		}
		if final.Status != approvedStatus || mediaType(final) != approvedType {
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
		defer cancel()
		if err := s.store(r.WithContext(ctx), final, key, ttl, grace, state); err != nil {
			r.Report(err)
		}
	})
	return response
}

func (s *Service) bypass(r *web.Request) bool {
	for _, name := range s.config.ExcludedRequestHeaders {
		if _, ok := r.Header[http.CanonicalHeaderKey(name)]; ok {
			return true
		}
	}
	return s.config.BypassHeader != "" && s.config.BypassValue != "" && r.Header.Get(s.config.BypassHeader) == s.config.BypassValue
}

func (s *Service) store(r *web.Request, res *web.Response, key string, ttl, grace time.Duration, state *admission) error {
	state.mu.Lock()
	skipped := state.skipped
	state.mu.Unlock()
	redirect := res.Status >= 300 && res.Status < 400 && res.Header.Get("Location") != ""
	if skipped || (res.Body == nil && !redirect) || res.Cause() != nil || !s.config.Profile.ShouldCacheResponse(res) {
		return nil
	}
	if s.config.MinimumRequests > 1 {
		state.mu.Lock()
		admitted, counted := state.counts[key]
		if !counted {
			count, err := cache.Named(r, s.config.MinimumRequestsStore).IncrementOrAdd(r, key+":requests", 1, s.config.MinimumRequestsLifetime)
			if err != nil {
				state.mu.Unlock()
				return err
			}
			admitted = count >= int64(s.config.MinimumRequests)
			state.counts[key] = admitted
		}
		state.mu.Unlock()
		if !admitted {
			return nil
		}
	}
	status := res.Status
	if status == 0 {
		status = http.StatusOK
	}
	cached := CachedResponse{Status: status, Header: res.Header.Clone(), Body: bytes.Clone(res.Body)}
	cached.Header.Del(s.config.Debug.Status)
	cached.Header.Del(s.config.Debug.Age)
	cached.Header.Del(s.config.Debug.Key)
	cached.Header.Del("X-Request-ID")
	if err := s.replace(r, &cached, true); err != nil {
		return err
	}
	encoded, err := s.config.Serializer.Serialize(cached)
	if err != nil {
		return err
	}
	return cache.Named(r, s.config.Store).Put(r, key, entry{Response: encoded, CreatedAt: date.Now(r), FreshUntil: date.Now(r).Add(ttl)}, ttl+grace)
}

func (s *Service) replace(r *web.Request, cached *CachedResponse, prepare bool) error {
	before := bytes.Clone(cached.Body)
	for _, replacer := range s.config.Replacers {
		var err error
		if prepare {
			err = replacer.Prepare(r, cached)
		} else {
			err = replacer.Replace(r, cached)
		}
		if err != nil {
			return err
		}
	}
	if cached.Header == nil {
		cached.Header = http.Header{}
	}
	cached.Header.Del("Set-Cookie")
	if !bytes.Equal(before, cached.Body) {
		cached.Header.Del("ETag")
		cached.Header.Del("Content-Length")
	}
	return nil
}

func (s *Service) debug(r *web.Request, res *web.Response, hit bool, key string, created time.Time) {
	d := s.config.Debug
	if !d.Enabled {
		return
	}
	set := func(name, value string) {
		if name != "" {
			res.Header.Set(name, value)
		}
	}
	if hit {
		set(d.Status, "HIT")
		set(d.Age, strconv.FormatInt(int64(date.Now(r).Sub(created)/time.Second), 10))
		set(d.Time, created.Format(time.RFC1123Z))
	} else {
		set(d.Status, "MISS")
	}
	if config.From(r).App.Debug {
		set(d.Key, key)
	}
}

func mediaType(res *web.Response) string {
	value, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	return value
}
