---
title: Configuration
weight: 5
---

Configure the package with environment variables and callbacks passed to `responsecache.New`. Callbacks run after the environment settings.

## Cache store

By default, Laravel's configured cache store is used. You can change it to another registered store:

```env
RESPONSE_CACHE_DRIVER=redis
```

Tags work with every store. Use a shared store when serving requests from multiple processes or clearing the cache through a console command.

## Cache lifetime

The default cache lifetime is one week (604800 seconds). You can change it via the environment variable:

```env
RESPONSE_CACHE_LIFETIME=3600
```

In a configuration callback, set `Lifetime` to a `time.Duration`, such as `time.Hour`.

## Minimum requests before caching

By default, every cacheable response is stored on its first request. When URLs are requested only once, such as crawlers walking through a catalog, those responses fill the cache without ever being served from it.

Set `RESPONSE_CACHE_MINIMUM_REQUESTS=2` to require a second eligible request. This works like nginx's `proxy_cache_min_uses`. Counters expire after one day. The window starts with the first eligible response and is not extended by later requests. Configure the window with `RESPONSE_CACHE_MINIMUM_REQUESTS_LIFETIME` and a separate counter store with `RESPONSE_CACHE_MINIMUM_REQUESTS_STORE`.

Requests count once per key per HTTP request, even with overlapping middleware. Failed responses and fresh hits do not count. The threshold also applies to stale refreshes.

## Disabling the cache

Set `RESPONSE_CACHE_ENABLED=false` to disable response caching entirely.

## Ignored query parameters

By default, common tracking parameters like `utm_source`, `gclid`, and `fbclid` are stripped from the cache key. This means that `https://example.com/page` and `https://example.com/page?utm_source=google&gclid=abc` share the same cached response.

Customize `IgnoredQueryParameters` in your configuration callback. Its defaults are `utm_source`, `utm_medium`, `utm_campaign`, `utm_term`, `utm_content`, `gclid` and `fbclid`. Set it to an empty slice to include all query parameters in the cache key.

## Excluded request headers

Requests containing any of the `ExcludedRequestHeaders` bypass both cache reads and writes, for regular and flexible caching. By default, these are `X-Livewire`, `X-Livewire-Navigate` and `X-Inertia`. Header names are case-insensitive. Only their presence matters, not their value.

You can add your own headers or set the slice to empty to disable the check. If a URL returns different responses depending on request headers, use a [custom hasher](customizing-the-hasher.md) to keep those responses separate. The default profile also excludes AJAX requests identified by `X-Requested-With: XMLHttpRequest`.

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

Go lifetime fields use `time.Duration`. Environment lifetimes use integer seconds. A zero lifetime disables cache reads and writes.

You can replace `Profile`, `Hasher`, `Serializer` and `Replacers` in a callback. See the corresponding advanced usage pages for examples.
