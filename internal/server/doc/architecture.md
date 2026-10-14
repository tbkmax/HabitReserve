# `internal/server` architecture

## Overview

`internal/server` is the HTTP lifecycle wrapper for the public service. It owns
no business logic, no database access, and no user-domain rules. Its job is to
compose an `http.Server`, configure its timeouts, expose a browser URL for local
operators, and provide a minimal `Start`/`Stop` lifecycle that matches the rest
of the application shutdown flow.

The authoritative implementation lives in [`server.go`](../server.go). The
runtime configuration it consumes comes from [`internal/config/config.go`](../../config/config.go).
The HTTP handlers themselves are provided by the composition root in the main
package and are passed into `New` rather than being built here.

## Component responsibilities

| Component | Responsibility | Ownership and source of truth |
| --- | --- | --- |
| `Server` | Holds the `http.Server`, display URL, and lifecycle methods. | [`server.go`](../server.go) |
| `browserURL` | Normalizes wildcard bind addresses such as `0.0.0.0` and `::` to `localhost` for user-facing URLs. | [`server.go`](../server.go) |
| `Config` | Host, port, timeouts, proxy and auth settings used by the service. | [`config.go`](../../config/config.go) |
| `handler http.Handler` | HTTP router and endpoint implementation supplied at construction time. | Called from main composition, not owned here |

## Runtime structure

```mermaid
classDiagram
    class Config {
        +Port string
        +Host string
        +ReadTimeout time.Duration
        +WriteTimeout time.Duration
        +IdleTimeout time.Duration
        +ShutdownTimeout time.Duration
        +Addr() string
    }
    class Server {
        -httpServer *http.Server
        -displayURL string
        +New(cfg *Config, handler http.Handler) *Server
        +Start()
        +Stop(ctx context.Context) error
    }
    class httpServer {
        <<net/http>>
        +Addr string
        +Handler http.Handler
        +ReadTimeout time.Duration
        +WriteTimeout time.Duration
        +IdleTimeout time.Duration
        +ListenAndServe() error
        +Shutdown(ctx context.Context) error
    }

    Config ..> Server : created with
    Server *-- httpServer
```

`Server` is intentionally narrow: it does not own routing, auth, storage, or
background workers. The handler is accepted as a dependency and the HTTP server
is configured from `Config` values. The package is a composition boundary, not a
feature implementation.

## Request and lifecycle flow

```mermaid
sequenceDiagram
    participant Main as main composition
    participant Config as internal/config
    participant Server as internal/server.Server
    participant HTTP as net/http.Server
    participant Client as Browser / client

    Main->>Config: Load environment settings
    Main->>Server: New(cfg, handler)
    Server->>HTTP: configure Addr, Handler, timeouts
    Main->>Server: Start()
    Server->>HTTP: ListenAndServe() in goroutine
    HTTP-->>Client: accept requests
    alt shutdown requested
        Main->>Server: Stop(ctx)
        Server->>HTTP: Shutdown(ctx)
        HTTP-->>Client: stop accepting new work
        HTTP-->>Server: server closed
    end
```

This flow is the public server lifecycle boundary. `Start` launches the listener
in a goroutine and logs the URL. `Stop` delegates to `http.Server.Shutdown`,
which lets active requests drain before the process closes network listeners.

## Data and ownership boundaries

- `Config` values come from environment configuration and are validated by the
  config package before server construction.
- `Server` stores only the `*http.Server` instance and the display URL derived
  from the configured host and port.
- The router and endpoint behavior are injected from the calling composition,
  so the package remains reusable and testable.
- No request data, database rows, or user state are stored here.

## Security and operational concerns

- Wildcard bind addresses are converted to `localhost` in the browser URL so the
  logs display a usable access URL while keeping the actual listener address
  configurable.
- The package does not bypass or alter request validation, CSRF checks, proxy
  trust, or database authentication; those are enforced elsewhere.
- `Start` treats `http.ErrServerClosed` as a normal shutdown condition and only
  logs a real error when the listener fails unexpectedly.
- The `ShutdownTimeout` configuration is part of the app's graceful shutdown
  policy, but the actual shutdown call is performed by the caller using the
  server's `Stop` method.

## Relevant sources

- [`server.go`](../server.go)
- [`server_test.go`](../server_test.go)
- [`config.go`](../../config/config.go)
- [`cmd/server/main.go`](../../../cmd/server/main.go)
- [`doc/reuse_as_server_template.md`](../../../doc/reuse_as_server_template.md)

This package is deliberately thin and should remain small; service behavior,
worker logic, and persistence belong in the handler, database, and application
packages above it.
