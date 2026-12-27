---
title: Installation & setup
weight: 4
---

## Upgrading to v0.1.4

Upgrade Laravel Go to v0.7.0 with this package. Apply the [v0.6 and v0.7 migration steps](https://github.com/laravel/go-framework/blob/v0.7.0/docs/upgrade.md) in order. Check inferred table and resource parameter names, custom commands and jobs, and decimal comparisons before deploying.

You can install the package with Go modules.

```sh
go get github.com/spatie/laravel-responsecache-go@v0.1.4
```

List the package in `bootstrap/app.go`. Installing a Go module does not register it automatically.

```go
import (
    "github.com/spatie/laravel-responsecache-go"
    laravel "go.laravel.com"
)

func Options() laravel.Options {
    return laravel.Options{
        Packages: []laravel.Package{responsecache.New()},
    }
}
```

## Registering the middleware

Add middleware to the routes you want to cache.

```go
route.Get("/posts", posts.Index).Middleware(responsecache.CacheResponse{})
```

By default, this caches successful GET requests returning text or JSON for a week. Use route middleware inside the normal web group, after session and authentication middleware. Authorization, tenant resolution and other checks that must run on every request belong before the cache.

The package installs a small global finalizer to observe the final response, but it never enables caching on its own. If an application prepends other global middleware, place that middleware inside the finalizer when it changes the response. Do not add the cache to both a group and its routes.

## Configuring the package

Go applications do not publish a PHP config file. Use environment settings or a configuration callback.

```go
responsecache.New(func(cfg *responsecache.Config) {
    cfg.Lifetime = 30 * time.Minute
    cfg.Tags = []string{"pages"}
    cfg.MinimumRequests = 3
    cfg.Serializer = responsecache.RawBodySerializer{}
})
```

Callbacks run after the environment is read. Read the [configuration reference](/docs/laravel-responsecache-go/v1/advanced-usage/configuration) for every setting.
