# Changelog

## v0.1.2

- Require Laravel Go v0.4.0, which renamed `Request.OnFinish` to `Request.AfterResponse`. Responses are still stored and refreshed after the visitor has the response. Applications on Laravel Go v0.2.0 or v0.3.0 keep using v0.1.1. Thanks to Mohamed Elkmeshi (@MElkmeshi).

## v0.1.1

- Require Laravel Go v0.2.0 and use its lazy named-cache selectors for responses, request thresholds and invalidation.

## v0.1.0

- Initial Laravel Go port of Responsecache.
- Regular and stale-while-revalidate middleware with per-route lifetimes and tags.
- Replaceable profiles, hashers, serializers, stores and content replacers.
- Per-user cache partitions, CSRF replacement and cookie-safe snapshots.
- Minimum-request thresholds, bypass headers, debug headers and native events.
- Namespace, tag and exact-request invalidation with a console command.
- PHP-shaped documentation with explicit Go differences. Streamed and file responses remain uncached.
