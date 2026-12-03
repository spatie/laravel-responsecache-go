---
title: Customizing the serializer
weight: 3
---

A serializer converts a buffered response into bytes for storage and rebuilds it from those bytes. `JSONSerializer` stores the status, headers and base64-encoded body. It preserves bytes that are not valid UTF-8.

## Using the RawBodySerializer

`RawBodySerializer` stores status and headers as JSON, followed by a newline and the untouched body. It can also read entries written by `JSONSerializer`.

```go
responsecache.New(func(cfg *responsecache.Config) {
    cfg.Serializer = responsecache.RawBodySerializer{}
})
```

Clear the response cache when switching back to `JSONSerializer`, which cannot read raw-body entries. During rolling deployments, use a compatible serializer across processes sharing the cache. Laravel still wraps the serialized bytes in its own JSON cache envelope, so the Go port does not promise PHP's raw-body performance characteristics.

## Creating a custom serializer

Implement both methods and assign the implementation to `Config.Serializer`.

```go
type Serializer interface {
    Serialize(responsecache.CachedResponse) ([]byte, error)
    Deserialize([]byte) (responsecache.CachedResponse, error)
}
```

Preserve status, all header values and body bytes. Validate decoded entries and return errors for malformed data. Read or decode failures are reported and treated as misses. Write failures are reported after sending the original response. A serializer must not return shared mutable response data to concurrent requests.
