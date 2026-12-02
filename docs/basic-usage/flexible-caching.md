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

`Lifetime` is the fresh duration. `Grace` is additional time, not the total lifetime. Both are Go `time.Duration` values. The fresh and total-expiry boundaries are exact. Failed or ineligible refresh responses leave the stale entry intact until its original expiry. Bypass, excluded headers, custom profiles, tags, minimum requests and replacers apply to flexible caching too.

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

## Refresh lifecycle

The Go port uses `Request.OnFinish`, not a raw goroutine or a serialized queue job. The stale bytes are flushed first. Refresh invokes only the downstream handler and middleware with an uncanceled, one-minute context. A one-minute Laravel cache lock prevents simultaneous refreshes. The lock and entries must use a shared store to coordinate multiple processes.

Use read-only handlers. The original response is already sent and outer middleware is not rerun. Refresh must not depend on consuming request bodies, temporary uploads or changing session cookies. A process crash can lose a scheduled refresh. In that case a later stale request retries, or the next expired request regenerates synchronously.

Clearing while a refresh runs cannot resurrect the old entry. A refresh keeps the invalidation versions read by its request and writes only into that old namespace.
