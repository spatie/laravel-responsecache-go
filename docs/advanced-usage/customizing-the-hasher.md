---
title: Customizing the hasher
weight: 4
---

The hasher generates a unique cache identity for each request. `DefaultHasher` includes the normalized host and URI, HTTP method and the profile's suffix. Ignored tracking parameters are removed before hashing. Query names are sorted while repeated values are preserved.

## Creating a custom hasher

Implement `Hasher` if your response varies on other inputs. Include the default fields rather than dropping user isolation accidentally.

```go
type LanguageHasher struct {
    responsecache.DefaultHasher
}

func (h LanguageHasher) Hash(r *web.Request, normalizedURL, suffix string) string {
    base := h.DefaultHasher.Hash(r, normalizedURL, suffix)
    sum := sha256.Sum256([]byte(base + "\n" + r.Header.Get("Accept-Language")))
    return hex.EncodeToString(sum[:])
}
```

Register it in the configuration.

```go
responsecache.New(func(cfg *responsecache.Config) {
    cfg.Hasher = LanguageHasher{}
})
```

`Service.Key(r)` exposes the canonical request identity. Storage keys additionally include route tags and invalidation generations. The command and exact-request forgetting APIs use the same hasher. Supply the same headers, cookies and suffix when selecting an entry for removal.
