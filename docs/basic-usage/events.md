---
title: Events
weight: 6
---

There are several native Laravel events you can use to monitor and debug response caching.

## Hit

`responsecache.Hit` is dispatched when a cached response is returned. It carries `URL`, the storage `Key`, `Age` as a `time.Duration` and the route `Tags`.

## Missed

`responsecache.Missed` is dispatched when an eligible request has no usable cached response. It carries `URL` and `Key`. Requests that bypass caching do not dispatch this event.

## Clearing

`responsecache.Clearing` is dispatched before clearing or forgetting entries.

## Cleared

`responsecache.Cleared` is dispatched after invalidation succeeds.

## ClearingFailed

`responsecache.ClearingFailed` carries `Err` when the store rejects invalidation. The clearing method also returns that error.

Register listeners with `laravel.Listen` in your application. Events contain values rather than a live request. Listener errors from hit, miss and clearing dispatches propagate to the caller. A failure listener's own error is reported while preserving the original storage error.
