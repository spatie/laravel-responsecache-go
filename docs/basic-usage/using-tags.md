---
title: Using tags
weight: 5
---

You can tag cached responses to clear groups without clearing the entire response cache.

## Tagging with middleware

```go
route.Get("/posts", posts.Index).
    Middleware(responsecache.For(5 * time.Minute, "posts"))
route.Get("/api/posts", posts.APIIndex).
    Middleware(responsecache.For(5 * time.Minute, "posts", "api"))
```

## Tagging with attributes

Use typed middleware instead of PHP attributes. `FlexibleCacheResponse` has a `Tags []string` field too.

## Global tags

Set `Config.Tags` to tag every response.

```go
responsecache.New(func(cfg *responsecache.Config) {
    cfg.Tags = []string{"responsecache", "pages"}
})
```

`RESPONSE_CACHE_TAG` sets a single global tag from the environment.

## Clearing by tag

```go
func clearPosts(ctx context.Context) error {
    return responsecache.From(ctx).Clear(ctx, "posts")
}
```

Import `context` alongside the package.

Tags work with every configured cache store. Clearing a tag invalidates every response bearing that tag, including responses that have other tags too.
