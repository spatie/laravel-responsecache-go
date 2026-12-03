---
title: Flexible caching (SWR)
weight: 2
---

Sometimes you want fast responses without serving data that's too outdated. Flexible caching uses the stale-while-revalidate pattern. It serves a cached response while refreshing it after the response has been sent.

```go
route.Get("/api/posts", posts.Index).
    Middleware(responsecache.FlexibleCacheResponse{
        Lifetime: time.Hour,
        Grace:    5 * time.Minute,
        Tags:     []string{"posts", "api"},
    })
```

This is what happens with the configuration above.

- For the first 60 minutes, the cached response is served directly.
- Between 60 and 65 minutes, the stale response is served and a refresh is scheduled after sending it.
- After 65 minutes, the cache has expired. The next request waits for a fresh response.

The `Lifetime` field defines how long a cached response is considered up-to-date. `Grace` defines how much additional time the old response can still be served while a new one is generated. Both use `time.Duration` values.

During the grace period, the stale response is sent first. Laravel's post-response callback then regenerates it. Use read-only handlers and a shared cache store so the refresh lock can coordinate multiple server processes.

## Using middleware

Use the struct on a route or group.

```go
stats := route.Middleware(responsecache.FlexibleCacheResponse{
    Lifetime: 5 * time.Minute,
    Grace:    time.Hour,
    Tags:     []string{"stats"},
})
stats.Get("/dashboard", dashboard.Show)
stats.Get("/stats", dashboard.Stats)
```

## Using attributes

Go has no attributes. A group applies the same middleware to multiple handlers.
