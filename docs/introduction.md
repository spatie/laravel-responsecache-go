---
title: Introduction
weight: 1
---

This Laravel Go package can cache an entire response. By default it caches successful GET requests that return text based content, such as HTML and JSON, for a week. Logged in users each have their own separate cache.

The first time a request comes in, the package saves a copy of the response after sending it to the user. When the same request comes in again, the cached response is returned without running the handler or middleware inside the cache.

```go
pages := route.Middleware(responsecache.For(10 * time.Minute))
pages.Get("/posts", posts.Index)
pages.Get("/posts/{post}", posts.Show)
```

For pages where brief staleness is acceptable, use flexible caching. After the lifetime expires, the stale response is served while the cache refreshes after the response has been sent. Once the grace period is over, the next request waits for a new response.

```go
route.Get("/dashboard", dashboard.Show).
    Middleware(responsecache.FlexibleCacheResponse{
        Lifetime: time.Hour,
        Grace:    5 * time.Minute,
    })
```

Clear the cache programmatically with `responsecache.From(ctx).Clear(ctx)` or run `laravel responsecache:clear`.

Start with [installation and setup](/docs/laravel-responsecache-go/v1/installation-setup), then read [caching responses](/docs/laravel-responsecache-go/v1/basic-usage/caching-responses). See [configuration](/docs/laravel-responsecache-go/v1/advanced-usage/configuration) for differences from PHP.
