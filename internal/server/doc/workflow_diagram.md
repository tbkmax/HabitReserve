# `internal/server` workflow diagrams

These diagrams describe the lifecycle responsibilities defined in
[`server.go`](../server.go) and the configuration contract in
[`config.go`](../../config/config.go). Durable state is not managed here; the
package acts as the HTTP server boundary between application composition and the
Go runtime.

## Composition and server lifecycle

```mermaid
classDiagram
    class Config {
        +Host string
        +Port string
        +ReadTimeout time.Duration
        +WriteTimeout time.Duration
        +IdleTimeout time.Duration
        +ShutdownTimeout time.Duration
        +Addr() string
    }
    class HTTPServer {
        +Addr string
        +Handler http.Handler
        +ReadTimeout time.Duration
        +WriteTimeout time.Duration
        +IdleTimeout time.Duration
        +ListenAndServe() error
        +Shutdown(ctx context.Context) error
    }
    class Server {
        -httpServer *HTTPServer
        -displayURL string
        +New(cfg *Config, handler http.Handler) *Server
        +Start()
        +Stop(ctx context.Context) error
    }

    Config --> Server : configures
    Server --> HTTPServer : wraps
```

The class diagram makes the ownership boundary explicit: configuration owns the
runtime values, the server wrapper owns the concrete `net/http.Server`, and the
caller injects the application handler. The package does not define routes or
application features.

## Startup and shutdown flow

```mermaid
sequenceDiagram
    participant App as app main / caller
    participant Builder as New(cfg, handler)
    participant Server as internal/server.Server
    participant HTTP as net/http.Server
    participant OS as runtime

    App->>Builder: create server with config and handler
    Builder->>Server: return Server
    App->>Server: Start()
    Server->>HTTP: ListenAndServe() in goroutine
    HTTP->>OS: bind address and serve requests
    App->>Server: Stop(ctx)
    Server->>HTTP: Shutdown(ctx)
    HTTP-->>App: graceful drain complete
    HTTP-->>OS: close listeners
```

The important invariant is that both start and shutdown are orchestrated by the
same `Server` instance. A wildcard bind address is normalized for presentation,
but the actual listener still binds to the configured host and port. The code in
[`server.go`](../server.go) treats an expected closure as a normal condition and
only logs a real failure when the server exits unexpectedly.

## Boundaries and omitted detail

- The package is not responsible for database access, authentication, or user
  sessions.
- The caller decides the ordering of shutdown steps across the whole service,
  including the database and background workers.
- This doc describes the package contract, not the end-to-end behavior of the
  public application.

Source of truth:

- [`server.go`](../server.go)
- [`server_test.go`](../server_test.go)
- [`config.go`](../../config/config.go)
