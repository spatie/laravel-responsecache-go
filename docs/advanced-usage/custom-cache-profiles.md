---
title: Custom cache profiles
weight: 1
---

A cache profile determines which requests should be cached, for how long, and how to differentiate between users. `DefaultProfile` caches successful non-AJAX GET requests returning text or JSON, including redirects.

You can create your own profile by implementing `Profile`, or embed the default and override selected methods.

```go
type CustomProfile struct {
    responsecache.DefaultProfile
}

func (CustomProfile) ShouldCacheRequest(r *web.Request) bool {
    return r.Method == http.MethodGet || r.Method == http.MethodHead
}

func (CustomProfile) Lifetime(r *web.Request, configured time.Duration) time.Duration {
    return 30 * time.Minute
}

func (CustomProfile) Suffix(r *web.Request) string {
    return auth.ID(r)
}
```

Register it in the configuration.

```go
responsecache.New(func(cfg *responsecache.Config) {
    cfg.Profile = CustomProfile{}
})
```

The interface also has `Enabled(*web.Request) bool` and `ShouldCacheResponse(*web.Response) bool`. The default suffix uses Laravel's native authenticated user ID. Return an empty string only when the response may safely be shared with everyone. `WithSuffix(r, value)` overrides the profile for one request, including targeted invalidation.

Profiles may admit other methods. If their responses depend on the body, include that input in a custom hasher. Implementations are shared by concurrent requests and must be concurrency-safe.
