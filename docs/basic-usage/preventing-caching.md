---
title: Preventing caching
weight: 3
---

## Using the DoNotCache middleware

You can prevent caching for specific routes with `DoNotCache`. Put it before the cache so it prevents reads as well as writes.

```go
route.Get("/preview", preview.Show).
    Middleware(responsecache.DoNotCache{}, responsecache.CacheResponse{})
```

If it runs inside the cache, it can veto a newly rendered response, but it cannot prevent an existing hit from skipping the inner middleware. Prefer excluding the route from the cached group.

## Using the NoCache attribute

Go has no attributes. Use the middleware ordering above instead of PHP's `#[NoCache]`.

## Bypassing the cache

Set both environment variables, then send the exact header value to bypass reads and writes.

```env
CACHE_BYPASS_HEADER_NAME=X-Cache-Bypass
CACHE_BYPASS_HEADER_VALUE=your-secret-value
```

By default, requests containing `X-Livewire`, `X-Livewire-Navigate` or `X-Inertia` bypass both regular and flexible caching, including an empty header value. Customize `Config.ExcludedRequestHeaders` to change this list.

Set `RESPONSE_CACHE_ENABLED=false` to disable all caching. A profile's `Enabled` method may disable it for individual requests, but cannot override the application-wide disabled setting.
