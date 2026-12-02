---
title: Creating a replacer
weight: 2
---

Replacers swap dynamic content with placeholders before caching, then replace the placeholders with fresh values on a hit. The package ships with `CSRFTokenReplacer`, which handles session CSRF tokens automatically.

## Creating a custom replacer

Implement the `Replacer` interface. Hooks receive a copy of the buffered response and the current request.

```go
type NonceReplacer struct{}

func (NonceReplacer) Prepare(r *web.Request, res *responsecache.CachedResponse) error {
    nonce := r.Header.Get("Trusted-Internal-Nonce")
    if nonce != "" {
        res.Body = bytes.ReplaceAll(res.Body, []byte(nonce), []byte("<nonce-placeholder>"))
    }
    return nil
}

func (NonceReplacer) Replace(r *web.Request, res *responsecache.CachedResponse) error {
    nonce := r.Header.Get("Trusted-Internal-Nonce")
    res.Body = bytes.ReplaceAll(res.Body, []byte("<nonce-placeholder>"), []byte(nonce))
    return nil
}
```

The example assumes trusted outer middleware sets the nonce header, not an untrusted client. Use values already validated for their output context. Replacers do not escape HTML for you.

Register your replacer alongside the default.

```go
responsecache.New(func(cfg *responsecache.Config) {
    cfg.Replacers = []responsecache.Replacer{
        responsecache.CSRFTokenReplacer{},
        NonceReplacer{},
    }
})
```

The initial live response is not changed. Preparation errors prevent storage. Replacement errors turn the entry into a miss. Both are reported through Laravel. Cookies are stripped after hooks and changed bodies lose ETag and Content-Length. Implementations must be safe for concurrent requests.
