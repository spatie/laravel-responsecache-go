# Speed up Laravel Go by caching responses

[![Latest version](https://img.shields.io/github/v/release/spatie/laravel-responsecache-go?style=flat-square)](https://github.com/spatie/laravel-responsecache-go/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/spatie/laravel-responsecache-go/ci.yml?branch=main&style=flat-square)](https://github.com/spatie/laravel-responsecache-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spatie/laravel-responsecache-go.svg)](https://pkg.go.dev/github.com/spatie/laravel-responsecache-go)

This Laravel Go package can cache an entire response. By default it caches successful non-AJAX GET requests that return text based content, such as HTML and JSON, for a week. Logged in users each have their own separate cache.

The first time a request comes in, the package saves the response after sending it to the user. When the same request comes in again, the cached response is returned without running the handler.

## Support us

[<img src="https://spatie.be/github-ad-image/laravel-responsecache-go.jpg" alt="Support Spatie's open source work" width="419px" />](https://spatie.be/github-ad-click/laravel-responsecache-go)

We invest a lot of resources into creating [best in class open source packages](https://spatie.be/open-source). You can support us by [buying one of our paid products](https://spatie.be/open-source/support-us).

We highly appreciate you sending us a postcard from your hometown, mentioning which of our package(s) you are using. You'll find our address on [our contact page](https://spatie.be/about-us). We publish all received postcards on [our virtual postcard wall](https://spatie.be/open-source/postcards).

## Installation

Requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.2.0` or newer.

```sh
go get github.com/spatie/laravel-responsecache-go@v0.1.1
```

Install the package explicitly in `bootstrap/app.go`:

```go
import (
    "github.com/spatie/laravel-responsecache-go"
    laravel "go.laravel.com"
)

func Options() laravel.Options {
    return laravel.Options{
        Packages: []laravel.Package{ responsecache.New() },
    }
}
```

## Usage

```go
route.Get("/posts", posts.Index).
    Middleware(responsecache.For(10 * time.Minute, "posts"))

route.Get("/dashboard", dashboard.Show).
    Middleware(responsecache.FlexibleCacheResponse{
        Lifetime: time.Hour,
        Grace:    5 * time.Minute,
    })
```

Clear all responses with `responsecache.From(ctx).Clear(ctx)`, or clear a tag with `Clear(ctx, "posts")`. The `responsecache:clear` command also supports `--url=/posts` for untagged guest GETs.

Route middleware runs after the session and authentication middleware. Keep authentication and authorization outside the cache so hits cannot skip them. Cookies are never stored. The built-in CSRF replacer restores the current session's token. Streamed and file responses are not cached.

Configuration callbacks passed to `New` override environment defaults. Use `Config.Profile`, `Hasher`, `Serializer` and `Replacers` for application implementations, rather than registering duplicate services.

See the [documentation](https://spatie.be/docs/laravel-responsecache-go/v1/introduction) or read it [in this repository](docs/introduction.md).

## Testing

```sh
go test -race ./...
```

## Changelog

Please see [CHANGELOG](CHANGELOG.md) for more information on what has changed recently.

## Contributing

Please see [CONTRIBUTING](CONTRIBUTING.md) for details. Coding agents should read [AGENTS.md](AGENTS.md) and load the relevant skills in `.agents/skills/`.

## Security Vulnerabilities

Please review [our security policy](SECURITY.md) on how to report security vulnerabilities.

## Credits

- [Freek Van der Herten](https://github.com/freekmurze)
- [All Contributors](https://github.com/spatie/laravel-responsecache-go/graphs/contributors)

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
