---
title: Clearing the cache
weight: 4
---

## Clearing the entire cache

You can clear the entire response cache programmatically.

```go
func clearResponses(ctx context.Context) error {
    return responsecache.From(ctx).Clear(ctx)
}
```

Import `context` and `github.com/spatie/laravel-responsecache-go`. The following snippets belong in functions returning an error.

You can also clear it using the console command.

```sh
laravel responsecache:clear
```

Only response entries are invalidated. Unlike PHP's untagged whole-store flush, unrelated application cache values remain untouched. Old response bytes expire naturally.

## Forgetting specific URIs

You can forget guest GET URLs, relative to `APP_URL` or absolute.

```go
return responsecache.From(ctx).ForgetURLs(ctx, "/posts", "/about")
```

```sh
laravel responsecache:clear --url=/posts
```

These shortcuts select untagged guest GETs. Supply a request and the exact route tags for tagged entries, a user partition or a custom hasher.

## Forgetting a selection of cached items

Go's standard request builder replaces PHP's fluent selector. It can carry a method, parameters, headers, cookies and a remote address to the same hasher used by the middleware.

```go
req, err := http.NewRequestWithContext(ctx, http.MethodPut,
    "https://example.com/posts?category=go", nil)
if err != nil {
    return err
}
req.Header.Set("Accept-Language", "nl")
req.AddCookie(&http.Cookie{Name: "theme", Value: "dark"})
req.RemoteAddr = "192.0.2.1:1234"

request := responsecache.WithSuffix(web.NewRequest(req).WithContext(ctx), "100")
return responsecache.From(ctx).Forget(request, "posts")
```

`WithContext(ctx)` preserves the application's service scope after constructing the standalone request. The default hasher uses the host, path, normalized query, method and user suffix. A custom hasher may use the remaining request inputs. Tags must match the route's tag set, independent of order. Global tags are included automatically.

## Using model events

Register a native Laravel listener for the model events that should clear the response cache. Pass the listener's context to `responsecache.From(ctx).Clear(ctx)`. The package has no models, migrations or jobs of its own to replace.

## Clearing tagged content

```go
return responsecache.From(ctx).Clear(ctx, "posts")
```

Passing several tags invalidates entries bearing any of them, matching Laravel's tag invalidation behavior. In-flight writes retain old generation keys and cannot bring invalidated responses back.

For a memory store, the command clears only its own process. Use a shared store in production, or restart a memory-cached server.
