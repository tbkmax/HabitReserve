# Middleware Workflows

These diagrams describe the current shared HTTP middleware boundary. The
service entry points and package implementations are the sources of truth:
[`cmd/server/main.go`](../../../cmd/server/main.go),
[`cmd/admin/main.go`](../../../cmd/admin/main.go),
[`middleware.go`](../middleware.go), [`logger.go`](../logger.go), and
[`recover.go`](../recover.go).

## Middleware class diagram

```mermaid
classDiagram
    class Handler {
        <<net/http>>
        +ServeHTTP(ResponseWriter, Request)
    }
    class Middleware {
        <<function type>>
        +func(Handler) Handler
    }
    class Chain {
        +Chain(Handler, ...Middleware) Handler
    }
    class Logger {
        +Logger(Handler) Handler
    }
    class Recover {
        +Recover(Handler) Handler
    }
    class ResponseWriter {
        <<wrapper>>
        +statusCode int
        +WriteHeader(int)
        +Unwrap() ResponseWriter
    }
    class RequestInfoMiddleware {
        <<external package>>
        +Middleware(Handler) Handler
    }

    Chain ..> Middleware : applies
    Chain ..> Handler : returns
    Logger ..|> Middleware : compatible wrapper
    Recover ..|> Middleware : compatible wrapper
    RequestInfoMiddleware ..|> Middleware : compatible wrapper
    Logger ..> ResponseWriter : records status
    Logger --> Handler : wraps
    Recover --> Handler : wraps
```

`http.Handler` and `http.ResponseWriter` are standard-library interfaces; the
diagram intentionally omits their complete method sets. `RequestInfoMiddleware`
is implemented by [`internal/requestinfo.Resolver`](../../requestinfo/requestinfo.go),
not by this package. `Chain` does not create a new service or own a route—it
returns a wrapper around the supplied handler.

## Request and panic sequence

```mermaid
sequenceDiagram
    participant Client
    participant Resolver as requestinfo.Resolver.Middleware
    participant Logger as middleware.Logger
    participant Recover as middleware.Recover
    participant Handler as Public/Admin Handler
    participant Log as slog

    Client->>Resolver: HTTP request
    Resolver->>Resolver: Normalize trusted-proxy metadata
    Resolver->>Logger: Request with context details
    Logger->>Logger: Start timer and status=200
    Logger->>Recover: Wrapped response writer
    Recover->>Handler: ServeHTTP
    alt Handler completes
        Handler-->>Recover: Response
        Recover-->>Logger: Return
        Logger->>Log: HTTP request with status and duration
        Logger-->>Client: Handler response
    else Handler panics
        Handler-->>Recover: panic
        Recover->>Log: Panic value and stack trace
        Recover-->>Logger: Generic 500 response
        Logger->>Log: HTTP request with status and duration
        Logger-->>Client: JSON 500 for /api/, plain-text 500 otherwise
    end
```

The panic path is the normal protection boundary only when headers have not
already been committed. A response that has started cannot always be replaced.
Panic details are durable only in the configured server log sink; the client
receives no internal error detail.

## Chain ordering

```mermaid
sequenceDiagram
    participant Caller
    participant First as middleware[0]
    participant Second as middleware[1]
    participant Last as middleware[n]
    participant Handler

    Caller->>First: ServeHTTP
    First->>Second: ServeHTTP
    Second->>Last: ServeHTTP
    Last->>Handler: ServeHTTP
    Handler-->>Last: return
    Last-->>Second: return
    Second-->>First: return
    First-->>Caller: return
```

The implementation iterates from the last middleware to the first while
building wrappers. Therefore the supplied order is also the entry order, and
the return order is reversed. The test
[`TestChain`](../middleware_test.go) is the executable contract for this
behavior.

