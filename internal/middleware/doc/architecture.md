# Middleware Architecture

## Overview

`internal/middleware` contains small, reusable HTTP middleware primitives shared
by the public server and the private admin server. The package does not own
routes, authentication, persistence, or server lifecycle. Its responsibilities
are:

- compose middleware in a predictable order;
- record completed HTTP requests with `log/slog`; and
- convert an unexpected handler panic into a safe `500 Internal Server Error`
  response while retaining the panic details in server logs.

The package is used by [`cmd/server/main.go`](../../../cmd/server/main.go) and
[`cmd/admin/main.go`](../../../cmd/admin/main.go). Request metadata is resolved
by [`internal/requestinfo`](../../requestinfo/requestinfo.go) before this
package logs the request, so the logger does not parse forwarding headers
itself.

## Components

| Component | Source | Responsibility | State |
| --- | --- | --- | --- |
| `Middleware` | [`middleware.go`](../middleware.go) | Function type for wrapping an `http.Handler` | None |
| `Chain` | [`middleware.go`](../middleware.go) | Applies wrappers so the first supplied middleware runs first | None |
| `Logger` | [`logger.go`](../logger.go) | Measures and logs method, path, status, duration, client IP, and remote address | Per-request start time and status |
| `responseWriter` | [`logger.go`](../logger.go) | Records the status code while preserving the underlying writer through `Unwrap` | Per-response status |
| `Recover` | [`recover.go`](../recover.go) | Logs panic value and stack, then returns a safe response | Deferred per-request recovery |

`responseWriter` starts with status `200 OK`, which also covers handlers that
write a body without explicitly calling `WriteHeader`. An explicit
`WriteHeader` replaces the recorded status and is forwarded to the underlying
writer. The wrapper exposes `Unwrap` so `http.ResponseController` can reach
optional response capabilities such as flushing and deadlines.

## Runtime composition

Both services currently construct the chain as:

```go
middleware.Chain(
    handler,
    requestResolver.Middleware,
    middleware.Logger,
    middleware.Recover,
)
```

Because [`Chain`](../middleware.go) wraps from right to left, execution is:

1. `requestinfo.Resolver.Middleware` normalizes trusted-proxy metadata and
   installs request details in the context.
2. `Logger` starts its timer and creates the status-recording writer.
3. `Recover` establishes the panic boundary.
4. The service handler runs.
5. The response unwinds through `Recover`, then `Logger`, which emits one
   completion log entry.

The public service passes `handler.NewMux(authHandler)` as the innermost
handler. The admin service passes `admin.Handler.Mux()` instead. The services
remain separate even though their HTTP middleware is shared.

## Boundaries and ownership

- [`internal/requestinfo`](../../requestinfo/requestinfo.go) owns trusted proxy
  resolution, normalized client IP, scheme, and host data.
- `internal/middleware` consumes that normalized data for logging and does not
  decide whether a proxy is trusted.
- Public and admin handlers own route validation, authentication,
  authorization, and response contracts.
- `Recover` owns only unexpected panic conversion. It does not retry requests,
  attempt recovery of application state, or expose panic details to clients.
- [`internal/server`](../../server/server.go) owns listener configuration,
  timeouts, startup, and graceful HTTP shutdown.

The middleware package has no durable state and makes no database calls. It is
safe to use in both services because it does not contain public/admin-specific
authorization logic.

## Error and security behavior

`Recover` logs the panic value and stack trace with `slog.Error`, but sends
generic output to the client:

- paths beginning with `/api/` receive `Content-Type: application/json`,
  status `500`, and `{"error":"internal server error"}`;
- all other paths use `http.Error` with `500 Internal Server Error` and plain
  text.

This path classification matches the repository response contract documented
in [`doc/backend.md`](../../../doc/backend.md). The panic message and stack
trace never enter the response body. A panic after response headers have
already been committed may limit what the client can receive; the middleware
does not attempt unsafe response rewriting.

`Logger` records the request path rather than the raw URL and includes
`requestinfo.ClientIP(r)`. The value is safe only because the resolver
middleware runs before it in the service composition. Direct use of `Logger`
without the resolver remains safe but logs the direct peer fallback.

## Failure handling and shutdown

`Recover` prevents a handler panic from taking down the serving goroutine and
lets the server continue accepting later requests. It does not catch errors
returned by handlers because `http.Handler` has no error return value.

The package owns no goroutines, timers, streams, or shutdown hooks. Normal
shutdown is coordinated by the two service entry points and the server
package; middleware simply finishes requests that are allowed to drain.

## Verification

Focused behavior is covered by
[`middleware_test.go`](../middleware_test.go), including status preservation,
browser and API panic responses, and wrapper execution order. Run:

```text
go test ./internal/middleware
```

