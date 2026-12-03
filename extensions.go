package responsecache

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// Profile controls request admission, response admission, lifetime and partition.
// Embed DefaultProfile to override only the methods your application needs.
type Profile interface {
	Enabled(*web.Request) bool
	ShouldCacheRequest(*web.Request) bool
	ShouldCacheResponse(*web.Response) bool
	Lifetime(*web.Request, time.Duration) time.Duration
	Suffix(*web.Request) string
}

// DefaultProfile caches non-AJAX GETs with successful or redirect text/JSON
// responses. Authenticated users receive separate entries by their native ID.
type DefaultProfile struct{}

func (DefaultProfile) Enabled(*web.Request) bool { return true }
func (DefaultProfile) ShouldCacheRequest(r *web.Request) bool {
	return r.Method == http.MethodGet && !strings.EqualFold(r.Header.Get("X-Requested-With"), "XMLHttpRequest")
}
func (DefaultProfile) ShouldCacheResponse(res *web.Response) bool {
	status := res.Status
	if status == 0 {
		status = http.StatusOK
	}
	typeName := strings.ToLower(res.Header.Get("Content-Type"))
	if status >= 300 && status < 400 && res.Header.Get("Location") != "" && typeName == "" {
		return true
	}
	return status >= 200 && status < 400 && (strings.HasPrefix(typeName, "text/") || strings.Contains(typeName, "/json") || strings.Contains(typeName, "+json"))
}
func (DefaultProfile) Lifetime(_ *web.Request, configured time.Duration) time.Duration {
	return configured
}
func (DefaultProfile) Suffix(r *web.Request) string { return auth.ID(r) }

// Hasher identifies the inputs that vary a response. Add headers, cookies or
// request bodies here when your application varies on them.
type Hasher interface {
	Hash(r *web.Request, normalizedURL, suffix string) string
}

// DefaultHasher uses unambiguous JSON-framed SHA-256 fields, not PHP's xxh128.
// Cache bytes and keys are intentionally not shared with PHP or Rust.
type DefaultHasher struct{}

func (DefaultHasher) Hash(r *web.Request, normalizedURL, suffix string) string {
	return digest(normalizedURL, r.Method, suffix)
}

// CachedResponse is the binary-safe buffered representation supplied to hooks.
type CachedResponse struct {
	Status int         `json:"status"`
	Header http.Header `json:"headers"`
	Body   []byte      `json:"body"`
}

// Serializer replaces the storage encoding, including validation on decode.
type Serializer interface {
	Serialize(CachedResponse) ([]byte, error)
	Deserialize([]byte) (CachedResponse, error)
}

// JSONSerializer encodes bodies as base64, preserving arbitrary bytes.
type JSONSerializer struct{}

func (JSONSerializer) Serialize(res CachedResponse) ([]byte, error) { return json.Marshal(res) }
func (JSONSerializer) Deserialize(data []byte) (CachedResponse, error) {
	var res CachedResponse
	if err := json.Unmarshal(data, &res); err != nil {
		return res, err
	}
	if res.Status < 100 || res.Status > 599 || res.Header == nil {
		return res, errors.New("responsecache: invalid serialized response")
	}
	return res, nil
}

// RawBodySerializer stores JSON metadata, a newline, then untouched body bytes.
// It can also read JSONSerializer entries to support a gradual rollout.
type RawBodySerializer struct{}

func (RawBodySerializer) Serialize(res CachedResponse) ([]byte, error) {
	body := res.Body
	res.Body = nil
	metadata, err := json.Marshal(res)
	if err != nil {
		return nil, err
	}
	return append(append(metadata, '\n'), body...), nil
}
func (RawBodySerializer) Deserialize(data []byte) (CachedResponse, error) {
	metadata, body, found := bytes.Cut(data, []byte{'\n'})
	if !found {
		return (JSONSerializer{}).Deserialize(data)
	}
	res, err := (JSONSerializer{}).Deserialize(metadata)
	res.Body = bytes.Clone(body)
	return res, err
}

// Replacer prepares a stored copy and restores per-request dynamic content.
// Hooks never mutate the initial live response. Errors prevent storage or serving
// the cached body and are reported through Laravel's error reporter.
type Replacer interface {
	Prepare(*web.Request, *CachedResponse) error
	Replace(*web.Request, *CachedResponse) error
}

// CSRFTokenReplacer keeps the previous visitor's session token out of the cache.
// Install caching inside the session middleware, as route middleware normally is.
type CSRFTokenReplacer struct{}

const csrfPlaceholder = "<laravel-responsecache-csrf-token-here>"

func (CSRFTokenReplacer) Prepare(r *web.Request, res *CachedResponse) error {
	if r.HasSession() {
		if token := r.Session().Token(); token != "" {
			res.Body = bytes.ReplaceAll(res.Body, []byte(token), []byte(csrfPlaceholder))
		}
	}
	return nil
}
func (CSRFTokenReplacer) Replace(r *web.Request, res *CachedResponse) error {
	if bytes.Contains(res.Body, []byte(csrfPlaceholder)) {
		if !r.HasSession() || r.Session().Token() == "" {
			return errors.New("responsecache: cached CSRF placeholder requires session middleware")
		}
		res.Body = bytes.ReplaceAll(res.Body, []byte(csrfPlaceholder), []byte(r.Session().Token()))
	}
	return nil
}
