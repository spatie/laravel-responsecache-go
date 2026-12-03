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

The Go port implements tags with random invalidation generations in Laravel's cache store. It does not require native driver tag support. Tags are deduplicated and sorted, so their order does not change an entry's identity. Clearing one tag invalidates all entries containing it, even when those entries also have other tags.
