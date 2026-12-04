---
title: Requirements
weight: 3
---

The laravel-responsecache-go package requires Go 1.27 or newer and Laravel Go `go.laravel.com v0.2.0` or newer.

No external binaries or other Spatie Go packages are required. The package uses Laravel's configured cache store. Use a shared database or Redis store when serving requests from multiple processes. A memory store belongs to one process, so a separate console process cannot clear a running server's memory cache.
