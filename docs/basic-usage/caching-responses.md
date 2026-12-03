---
title: Caching responses
weight: 1
---

After installing the package, the `CacheResponse` middleware caches successful non-AJAX GET requests returning text based content for a week. Logged in users each have their own separate cache.

## Using middleware

You can configure caching per route using `For`.

```go
pages := route.Middleware(responsecache.For(10 * time.Minute))
pages.Get("/about", pagesHandler.About)
pages.Get("/contact", pagesHandler.Contact)

route.Get("/posts", posts.Index).
    Middleware(responsecache.For(5 * time.Minute))

route.Get("/posts/{post}", posts.Show).
    Middleware(responsecache.For(time.Hour, "posts"))
```

Lifetimes are `time.Duration` values. `CacheResponse{}` uses the profile's lifetime. `For(0)` disables both reads and writes. A route's explicit lifetime takes precedence over the profile.

## Using attributes

Go has no controller attributes. Use typed route middleware instead of PHP's `#[Cache]`, `#[FlexibleCache]` and `#[NoCache]`. A route group replaces a class-level attribute. Keep exceptional routes outside that group or put `DoNotCache` before the cache.

## Cookies

Cookies belong to a visitor, not to a cached page. Both middleware leave cookies out of the stored copy. The visitor whose request first caches the page still receives cookies set by the handler.

On later requests, the handler does not run. If you need to set a cookie on every request, set it in middleware before the response cache middleware.

```go
lastVisit := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
    return next(r).WithCookie(&http.Cookie{
        Name:  "last_visit",
        Value: date.Now(r).Format(time.RFC3339),
    })
})

route.Get("/posts", posts.Index).
    Middleware(lastVisit, responsecache.For(10 * time.Minute))
```

Session and CSRF cookies continue to work in Laravel's usual web middleware group. The built-in replacer removes the original CSRF token before storage and inserts the current session's token on hits. A cached placeholder without an active session is treated as a miss, never served to a visitor.

## ETags and replacers

An ETag identifies a version of a page. Replacers may change the cached body before it reaches the visitor, so the package removes `ETag` and `Content-Length` whenever a replacer changes the body. Unchanged bodies keep their validators. Laravel computes the outgoing content length.

Put middleware that computes final ETags outside response caching. Do not mark pages containing CSRF tokens or other visitor-specific content as public browser or proxy cache entries.

Only buffered responses can be cached. Files, downloads and streams are not cached. Use route middleware for response reads and writes, as there is no direct response-storage API.
