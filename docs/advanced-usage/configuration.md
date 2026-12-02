---
title: Configuration
weight: 5
---

Configure the package with environment variables and callbacks passed to `responsecache.New`. Callbacks run last. Settings belong to each application, not to a global singleton.

## Cache store

By default, Laravel's configured cache store is used. You can select another registered store with `RESPONSE_CACHE_DRIVER=redis`. Tags work with every store, not only stores with native tag support. Use a shared store for multiple server processes and console invalidation.

## Cache lifetime

The default cache lifetime is one week (604800 seconds). Change it with `RESPONSE_CACHE_LIFETIME=3600` or `Config.Lifetime = time.Hour`.

## Minimum requests before caching

By default, every cacheable response is stored on its first request. When URLs are requested only once, such as crawlers walking through a catalog, those responses fill the cache without ever being served from it.

Set `RESPONSE_CACHE_MINIMUM_REQUESTS=2` to require a second eligible request. This works like nginx's `proxy_cache_min_uses`. Counters expire after one day. The window starts with the first eligible response and is not extended by later requests. Configure the window with `RESPONSE_CACHE_MINIMUM_REQUESTS_LIFETIME` and a separate counter store with `RESPONSE_CACHE_MINIMUM_REQUESTS_STORE`.

Requests count once per key per HTTP request, even with overlapping middleware. Failed responses and fresh hits do not count. The threshold also applies to stale refreshes.

## Disabling the cache

Set `RESPONSE_CACHE_ENABLED=false` to disable response caching entirely.

## Ignored query parameters

`IgnoredQueryParameters` defaults to `utm_source`, `utm_medium`, `utm_campaign`, `utm_term`, `utm_content`, `gclid` and `fbclid`. Other parameters remain part of the key. Query names are sorted and repeated values are preserved. Set the slice to nil to ignore no parameters.

## Excluded request headers

`ExcludedRequestHeaders` defaults to `X-Livewire`, `X-Livewire-Navigate` and `X-Inertia`. Their presence bypasses reads and writes. Use an empty slice to disable the check. If these requests return different content, partition them with a custom hasher before allowing them into the cache.

## Debug headers

`APP_DEBUG=true` enables diagnostic headers by default. `Debug.Time`, `Status`, `Age` and `Key` default to `X-Cache-Time`, `X-Cache-Status`, `X-Cache-Age` and `X-Cache-Key`. An empty name disables that header. Time and age appear on hits. The key also requires Laravel's `APP_DEBUG` to be enabled.

## Configuration fields

| Config field | Environment | Default |
| --- | --- | --- |
| Enabled | RESPONSE_CACHE_ENABLED | true |
| Store | RESPONSE_CACHE_DRIVER | Laravel's CACHE_STORE |
| Lifetime | RESPONSE_CACHE_LIFETIME | 604800 seconds |
| Tags | RESPONSE_CACHE_TAG | none |
| MinimumRequests | RESPONSE_CACHE_MINIMUM_REQUESTS | 1 |
| MinimumRequestsLifetime | RESPONSE_CACHE_MINIMUM_REQUESTS_LIFETIME | 86400 seconds |
| MinimumRequestsStore | RESPONSE_CACHE_MINIMUM_REQUESTS_STORE | response store |
| BypassHeader | CACHE_BYPASS_HEADER_NAME | empty |
| BypassValue | CACHE_BYPASS_HEADER_VALUE | empty |
| Debug.Enabled | APP_DEBUG | false |

Go lifetime fields use `time.Duration`. Environment lifetimes use integer seconds. Invalid typed environment values stop startup. Negative lifetimes, nonpositive counter windows and minimum counts below one are rejected. A zero lifetime disables cache reads and writes.

The replaceable defaults are `Profile: DefaultProfile{}`, `Hasher: DefaultHasher{}`, `Serializer: JSONSerializer{}` and `Replacers: []Replacer{CSRFTokenReplacer{}}`. Use these explicit configuration fields instead of registering another service with the same type. The framework beta returns the first matching service registration.

## Differences from PHP

- Go route middleware and groups replace controller attributes, middleware strings and facade calls.
- Manual response seeding and PHP's low-level repository methods are not exposed. Use route middleware for response reads and writes, and the service for invalidation.
- Files and streams remain uncached because Laravel Go does not expose their bodies as buffered response bytes.
- The default store is Laravel's configured cache store. Laravel Go has no built-in file cache store.
- Tags and namespace clearing use generation keys and never flush unrelated application data. Markers expire after one year. Old response bytes keep their original TTL.
- SHA-256 with framed fields replaces xxh128. Keys include the host and port, normalized query, method and user suffix. They are not wire-compatible with PHP or Rust.
- Both serializers preserve arbitrary body bytes. RawBodySerializer still passes through Laravel's outer JSON storage envelope.
- Refresh uses post-response cleanup with a distributed lock rather than PHP's defer API. It is not a queue job and is not durable across crashes.
- There are no configurable models or jobs because this PHP package does not own any. Profiles, hashers, serializers, replacers and cache stores remain replaceable.

Headers, cookies and body inputs do not partition entries by default. If a response varies by language, tenant, permissions or any other input, include it in the profile suffix or hasher. Always keep authorization outside the cache. Do not share private responses merely by returning an empty suffix.
