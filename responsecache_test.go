package responsecache_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rc "github.com/spatie/laravel-responsecache-go"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/eventtest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func app(t testing.TB, pkg laravel.Package, middleware web.Middleware, handler web.Handler, options ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	options = append([]laraveltest.Option{laraveltest.Env(map[string]string{"APP_URL": "http://example.com"})}, options...)
	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/page", handler).Middleware(middleware)
			route.Post("/page", handler).Middleware(middleware)
			route.Get("/other", handler).Middleware(rc.For(time.Hour, "other"))
		}},
	}, options...)
}

func numbered(counter *atomic.Int64) web.Handler {
	return func(*web.Request) *web.Response { return web.Text(fmt.Sprint(counter.Add(1))) }
}

func TestCachesNormalizedURLsAndExpiresAtTheLifetime(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(func(c *rc.Config) { c.Debug.Enabled = true }), rc.For(10*time.Second), numbered(&count))
	events := eventtest.New(client)
	client.Get("/page?b=two&a=1&utm_source=mail").AssertSee("1").AssertHeader("X-Cache-Status", "MISS")
	client.Travel(9 * time.Second)
	client.Get("/page?a=1&b=two&utm_source=other").AssertSee("1").AssertHeader("X-Cache-Status", "HIT").AssertHeader("X-Cache-Age", "9")
	client.Get("/page?a=2&b=two").AssertSee("2")
	client.Travel(time.Second)
	client.Get("/page?a=1&b=two").AssertSee("3").AssertHeader("X-Cache-Status", "MISS")
	events.AssertDispatchedTimes[rc.Hit](1)
	events.AssertDispatchedTimes[rc.Missed](3)
}

func TestCacheAdmissionAndBypass(t *testing.T) {
	for _, test := range []struct {
		name                       string
		status                     int
		contentType, header, value string
		middleware                 web.Middleware
		post                       bool
		cached                     bool
	}{
		{name: "text", status: 200, contentType: "text/html", cached: true},
		{name: "json", status: 201, contentType: "application/problem+json", cached: true},
		{name: "redirect", status: 302, contentType: "text/html", cached: true},
		{name: "error", status: 422, contentType: "text/html"},
		{name: "binary", status: 200, contentType: "image/png"},
		{name: "post", status: 200, contentType: "text/plain", post: true},
		{name: "ajax", status: 200, contentType: "text/plain", header: "X-Requested-With", value: "XMLHttpRequest"},
		{name: "livewire empty header", status: 200, contentType: "text/plain", header: "X-Livewire"},
		{name: "inertia", status: 200, contentType: "text/plain", header: "X-Inertia", value: "true"},
		{name: "bypass", status: 200, contentType: "text/plain", header: "Bypass", value: "secret"},
		{name: "wrong bypass", status: 200, contentType: "text/plain", header: "Bypass", value: "wrong", cached: true},
		{name: "zero lifetime", status: 200, contentType: "text/plain", middleware: rc.For(0)},
		{name: "veto", status: 200, contentType: "text/plain", middleware: web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
			return (rc.CacheResponse{}).Handle(r, func(r *web.Request) *web.Response { return (rc.DoNotCache{}).Handle(r, next) })
		})},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var count atomic.Int64
			m := test.middleware
			if m == nil {
				m = rc.CacheResponse{}
			}
			client := app(t, rc.New(func(c *rc.Config) { c.BypassHeader = "Bypass"; c.BypassValue = "secret" }), m, func(*web.Request) *web.Response {
				return web.Text(fmt.Sprint(count.Add(1))).WithStatus(test.status).WithHeader("Content-Type", test.contentType)
			})
			if test.header != "" {
				client = client.WithHeader(test.header, test.value)
			}
			for range 2 {
				if test.post {
					client.Post("/page", nil)
				} else {
					client.WithoutRedirects().Get("/page")
				}
			}
			want := int64(2)
			if test.cached {
				want = 1
			}
			if got := count.Load(); got != want {
				t.Fatalf("rendered %d times, want %d", got, want)
			}
		})
	}
}

func TestExcludedHeadersCannotReadOrOverwriteAnExistingEntry(t *testing.T) {
	for _, middleware := range []web.Middleware{rc.CacheResponse{}, rc.FlexibleCacheResponse{Lifetime: time.Minute, Grace: time.Minute}} {
		var count atomic.Int64
		client := app(t, rc.New(), middleware, numbered(&count))
		client.Get("/page").AssertSee("1")
		client.WithHeader("X-Inertia", "true").Get("/page").AssertSee("2")
		client.Get("/page").AssertSee("1")
	}
}

func TestThresholdCountsOncePerEligibleRequestAndResets(t *testing.T) {
	var count atomic.Int64
	m := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		return (rc.CacheResponse{}).Handle(r, func(r *web.Request) *web.Response { return (rc.CacheResponse{}).Handle(r, next) })
	})
	client := app(t, rc.New(func(c *rc.Config) { c.MinimumRequests = 3; c.MinimumRequestsLifetime = 10 * time.Second }), m, numbered(&count))
	client.Get("/page").AssertSee("1")
	client.Get("/page").AssertSee("2")
	client.Travel(10 * time.Second)
	client.Get("/page").AssertSee("3")
	client.Get("/page").AssertSee("4")
	client.Get("/page").AssertSee("5")
	client.Get("/page").AssertSee("5")
}

func TestClearingTagsAndURLsPreservesOtherCacheValues(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.For(time.Hour, "posts", "api"), numbered(&count))
	ctx := client.Context()
	s := rc.From(ctx)
	if err := cache.Put(ctx, "unrelated", "keep", time.Hour); err != nil {
		t.Fatal(err)
	}
	client.Get("/page").AssertSee("1")
	client.Get("/other").AssertSee("2")
	if err := s.Clear(ctx, "posts"); err != nil {
		t.Fatal(err)
	}
	client.Get("/page").AssertSee("3")
	client.Get("/other").AssertSee("2")
	request, _ := http.NewRequestWithContext(ctx, "GET", "http://example.com/page", nil)
	if err := s.Forget(&web.Request{Request: request}, "api", "posts"); err != nil {
		t.Fatal(err)
	}
	client.Get("/page").AssertSee("4")
	client.Command("responsecache:clear").AssertSuccessful()
	client.Get("/other").AssertSee("5")
	value, _, err := cache.Get[string](ctx, "unrelated")
	if err != nil || value != "keep" {
		t.Fatalf("unrelated cache = %q, %v", value, err)
	}
	client.Command("responsecache:clear --url=/other").AssertSuccessful()
	// The command targets untagged guest GETs, not the tagged /other route.
	client.Get("/other").AssertSee("5")
}

type user struct {
	ID int64 `json:"id"`
}

func (u user) AuthIdentifier() string  { return strconv.FormatInt(u.ID, 10) }
func (user) AuthPassword() string      { return "" }
func (user) AuthRememberToken() string { return "" }

func TestUsersAndExplicitSuffixesAreIsolated(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.CacheResponse{}, numbered(&count))
	alice := client.ActingAs(&user{ID: 7})
	bob := client.ActingAs(&user{ID: 42})
	alice.Get("/page").AssertSee("1")
	bob.Get("/page").AssertSee("2")
	client.Get("/page").AssertSee("3")
	alice.Get("/page").AssertSee("1")
	req, _ := http.NewRequestWithContext(client.Context(), "GET", "http://example.com/page", nil)
	if err := rc.From(client.Context()).Forget(rc.WithSuffix(&web.Request{Request: req}, "7")); err != nil {
		t.Fatal(err)
	}
	alice.Get("/page").AssertSee("4")
	bob.Get("/page").AssertSee("2")
	client.Command("responsecache:clear --url=/page").AssertSuccessful()
	client.Get("/page").AssertSee("5")
	alice.Get("/page").AssertSee("4")
}

func TestFlexibleWindowsAndFailedRefresh(t *testing.T) {
	var count atomic.Int64
	var fail atomic.Bool
	client := app(t, rc.New(), rc.FlexibleCacheResponse{Lifetime: 10 * time.Second, Grace: 3 * time.Second}, func(*web.Request) *web.Response {
		n := count.Add(1)
		if fail.Load() {
			return web.Text("failure").WithStatus(500)
		}
		return web.Text(fmt.Sprint(n))
	})
	client.Get("/page").AssertSee("1")
	client.Travel(9 * time.Second)
	client.Get("/page").AssertSee("1")
	fail.Store(true)
	client.Travel(time.Second)
	client.Get("/page").AssertOK().AssertSee("1")
	if count.Load() != 2 {
		t.Fatal("stale response was not refreshed at fresh boundary")
	}
	fail.Store(false)
	client.Get("/page").AssertSee("1")
	client.Get("/page").AssertSee("3")
	client.Travel(13 * time.Second)
	client.Get("/page").AssertSee("4")
}

type postProfile struct{ rc.DefaultProfile }

func (postProfile) ShouldCacheRequest(*web.Request) bool               { return true }
func (postProfile) Lifetime(*web.Request, time.Duration) time.Duration { return 2 * time.Second }
func (postProfile) Suffix(r *web.Request) string                       { return r.Header.Get("Tenant") }

type languageHasher struct{ rc.DefaultHasher }

func (h languageHasher) Hash(r *web.Request, u, suffix string) string {
	return h.DefaultHasher.Hash(r, u, suffix) + r.Header.Get("Accept-Language")
}

type prefixSerializer struct{ rc.RawBodySerializer }

func (s prefixSerializer) Serialize(res rc.CachedResponse) ([]byte, error) {
	data, err := s.RawBodySerializer.Serialize(res)
	return append([]byte("custom:"), data...), err
}
func (s prefixSerializer) Deserialize(data []byte) (rc.CachedResponse, error) {
	if !bytes.HasPrefix(data, []byte("custom:")) {
		return rc.CachedResponse{}, errors.New("wrong serializer")
	}
	return s.RawBodySerializer.Deserialize(bytes.TrimPrefix(data, []byte("custom:")))
}

type visitorReplacer struct{}

func (visitorReplacer) Prepare(_ *web.Request, res *rc.CachedResponse) error {
	res.Body = bytes.ReplaceAll(res.Body, []byte("original"), []byte("<visitor>"))
	return nil
}
func (visitorReplacer) Replace(r *web.Request, res *rc.CachedResponse) error {
	res.Body = bytes.ReplaceAll(res.Body, []byte("<visitor>"), []byte(r.Header.Get("Visitor")))
	return nil
}

func TestCustomProfileHasherSerializerAndReplacerThroughHostRoute(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(func(c *rc.Config) {
		c.Profile = postProfile{}
		c.Hasher = languageHasher{}
		c.Serializer = prefixSerializer{}
		c.Replacers = []rc.Replacer{visitorReplacer{}}
	}), rc.CacheResponse{}, func(*web.Request) *web.Response {
		return web.Text(fmt.Sprintf("original:%d", count.Add(1))).WithHeader("ETag", "fixed").WithHeader("Set-Cookie", "private=one").WithCookie(&http.Cookie{Name: "handler-cookie", Value: "one"})
	})
	en := client.WithHeader("Tenant", "a").WithHeader("Accept-Language", "en")
	en.Post("/page", nil).AssertSee("original:1").AssertCookiePresent("handler-cookie").AssertHeader("ETag", "fixed")
	en.WithHeader("Visitor", "new-visitor").Post("/page", nil).AssertSee("new-visitor:1").AssertCookieMissing("handler-cookie").AssertHeaderMissing("Set-Cookie").AssertHeaderMissing("ETag")
	client.WithHeader("Tenant", "b").WithHeader("Accept-Language", "en").Post("/page", nil).AssertSee("original:2")
	en.WithHeader("Accept-Language", "nl").Post("/page", nil).AssertSee("original:3")
	client.Travel(2 * time.Second)
	en.Post("/page", nil).AssertSee("original:4")
}

func TestCSRFTokensAreReplacedForEachBrowser(t *testing.T) {
	var count atomic.Int64
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{rc.New()},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/form", func(r *web.Request) *web.Response {
				count.Add(1)
				return web.HTML(r.Session().Token()).WithHeader("ETag", "session-specific")
			}).Middleware(rc.CacheResponse{})
		}},
	})
	first := client.Get("/form").AssertOK()
	second := client.NewBrowser().Get("/form").AssertOK().AssertHeaderMissing("ETag")
	if count.Load() != 1 || first.Body == second.Body || strings.Contains(second.Body, "csrf-token-here") {
		t.Fatal("cache did not restore the new browser's CSRF token")
	}
	if second.Body != second.Request.Session().Token() {
		t.Fatal("served a different session's token")
	}
}

func TestFinalResponseModificationsAndReplacementAreRespected(t *testing.T) {
	for _, mode := range []string{"body", "same type replacement", "different type", "different status"} {
		t.Run(mode, func(t *testing.T) {
			var count atomic.Int64
			outer := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				res := (rc.CacheResponse{}).Handle(r, next)
				switch mode {
				case "body":
					res.Body = bytes.TrimSpace(res.Body)
				case "same type replacement":
					return web.Text(strings.TrimSpace(string(res.Body)))
				case "different type":
					res.Header.Set("Content-Type", "application/json")
				case "different status":
					res.Status = 201
				}
				return res
			})
			client := app(t, rc.New(), outer, func(*web.Request) *web.Response { return web.Text(fmt.Sprintf(" %d ", count.Add(1))) })
			client.Get("/page")
			client.Get("/page")
			want := int64(1)
			if mode == "different type" || mode == "different status" {
				want = 2
			}
			if count.Load() != want {
				t.Fatalf("rendered %d times, want %d", count.Load(), want)
			}
		})
	}
}

func TestClearDuringRenderingDoesNotResurrectOldEntries(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.CacheResponse{}, func(r *web.Request) *web.Response {
		n := count.Add(1)
		if n == 1 {
			if err := rc.From(r).Clear(r); err != nil {
				return web.Fail(err)
			}
		}
		return web.Text(fmt.Sprint(n))
	})
	client.Get("/page").AssertSee("1")
	client.Get("/page").AssertSee("2")
	client.Get("/page").AssertSee("2")
}

func TestStreamsAreNotCached(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.CacheResponse{}, func(*web.Request) *web.Response {
		n := count.Add(1)
		return web.Stream(func(w io.Writer) error { _, err := fmt.Fprint(w, n); return err })
	})
	client.Get("/page").AssertSee("1")
	client.Get("/page").AssertSee("2")
}

func TestNativeRedirectsAreCachedWithoutTheirCookies(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.CacheResponse{}, func(*web.Request) *web.Response {
		return web.Redirect(fmt.Sprintf("/target/%d", count.Add(1))).
			WithCookie(&http.Cookie{Name: "private", Value: "first"})
	}).WithoutRedirects()
	client.Get("/page").AssertRedirect("/target/1").AssertCookiePresent("private")
	client.Get("/page").AssertRedirect("/target/1").AssertCookieMissing("private")
}

func TestCanceledRequestsDoNotPopulateTheCache(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.CacheResponse{}, numbered(&count))
	client.WithContext(func(ctx context.Context) context.Context {
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		return ctx
	}).Get("/page")
	client.Get("/page").AssertOK().AssertSee("2")
	client.Get("/page").AssertOK().AssertSee("2")
}

type checkedStore struct {
	cache.Store
	failRead, failWrite atomic.Bool
}

var errStore = errors.New("store unavailable")

func (s *checkedStore) Get(ctx context.Context, key string) ([]byte, error) {
	if s.failRead.Load() {
		return nil, errStore
	}
	return s.Store.Get(ctx, key)
}

func (s *checkedStore) Put(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if s.failWrite.Load() {
		return errStore
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.Store.Put(ctx, key, value, ttl)
}

func TestNamedStoreSurvivesRequestCleanupAndFailsOpen(t *testing.T) {
	store := &checkedStore{Store: cache.NewMemoryStore()}
	var count atomic.Int64
	client := app(t, rc.New(func(c *rc.Config) { c.Store = "checked" }), rc.CacheResponse{}, numbered(&count),
		laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.CacheStores = map[string]cache.Store{"checked": store}
		}))
	client.Get("/page").AssertOK().AssertSee("1")
	client.Get("/page").AssertOK().AssertSee("1")
	store.failRead.Store(true)
	client.Get("/page").AssertOK().AssertSee("2")
	store.failRead.Store(false)
	store.failWrite.Store(true)
	events := eventtest.New(client)
	err := rc.From(client.Context()).Clear(client.Context())
	if !errors.Is(err, errStore) {
		t.Fatalf("clear error = %v", err)
	}
	events.AssertDispatched[rc.Clearing]()
	events.AssertDispatched[rc.ClearingFailed]()
	client.Get("/page?new=1").AssertOK().AssertSee("3")
	client.Get("/page?new=1").AssertOK().AssertSee("4")
	store.failWrite.Store(false)
	client.Get("/page?new=1").AssertOK().AssertSee("5")
	client.Get("/page?new=1").AssertOK().AssertSee("5")
}

type failingSerializer struct {
	rc.JSONSerializer
	write bool
}

func (s failingSerializer) Serialize(res rc.CachedResponse) ([]byte, error) {
	if s.write {
		return nil, errors.New("cannot serialize")
	}
	return s.JSONSerializer.Serialize(res)
}

func (s failingSerializer) Deserialize(data []byte) (rc.CachedResponse, error) {
	return rc.CachedResponse{}, errors.New("cannot deserialize")
}

func TestSerializerFailuresServeTheLiveResponse(t *testing.T) {
	for _, write := range []bool{false, true} {
		var count atomic.Int64
		client := app(t, rc.New(func(c *rc.Config) { c.Serializer = failingSerializer{write: write} }), rc.CacheResponse{}, numbered(&count))
		client.Get("/page").AssertOK().AssertSee("1")
		client.Get("/page").AssertOK().AssertSee("2")
	}
}

func TestRegistrationIsRepeatableAndCallbacksOverrideEnvironment(t *testing.T) {
	pkg := rc.New(func(c *rc.Config) { c.Enabled = true })
	for range 2 {
		var count atomic.Int64
		client := app(t, pkg, rc.CacheResponse{}, numbered(&count), laraveltest.Env(map[string]string{"RESPONSE_CACHE_ENABLED": "false"}))
		client.Get("/page").AssertSee("1")
		client.Get("/page").AssertSee("1")
	}
}

func TestConcurrentRequestsUseTheSharedStoreWithoutRaces(t *testing.T) {
	var count atomic.Int64
	client := app(t, rc.New(), rc.CacheResponse{}, numbered(&count))
	client.Get("/page").AssertSee("1")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { client.NewBrowser().Get("/page").AssertSee("1") })
	}
	wg.Wait()
}

func TestSerializersRoundTripBinaryAndRejectCorruption(t *testing.T) {
	want := rc.CachedResponse{Status: 203, Header: http.Header{"Content-Type": {"text/plain"}, "Multi": {"first", "second"}}, Body: []byte{0, '\n', 255, 128}}
	for _, serializer := range []rc.Serializer{rc.JSONSerializer{}, rc.RawBodySerializer{}} {
		encoded, err := serializer.Serialize(want)
		if err != nil {
			t.Fatal(err)
		}
		got, err := serializer.Deserialize(encoded)
		if err != nil || got.Status != 203 || !bytes.Equal(got.Body, want.Body) || len(got.Header.Values("Multi")) != 2 {
			t.Fatalf("round trip = %#v, %v", got, err)
		}
		if _, err := serializer.Deserialize([]byte(`{"status":200}`)); err == nil {
			t.Fatal("accepted a corrupt entry")
		}
	}
}
