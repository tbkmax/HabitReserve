# `internal/requestinfo` Workflows

These diagrams describe the request metadata boundary implemented by
[`requestinfo.go`](../requestinfo.go). The class diagram shows ownership and
the sequence diagram shows how direct and proxied requests are normalized.
The source code and [`requestinfo_test.go`](../requestinfo_test.go) are the
source of truth for fields, guards, and fallback behavior.

## Package structure

```mermaid
classDiagram
    class Resolver {
        -[]netip.Prefix trusted
        +New(rawCIDRs string) (*Resolver, error)
        +Resolve(r *http.Request) Details
        +Middleware(next http.Handler) http.Handler
    }

    class Details {
        +string ClientIP
        +bool HTTPS
        +string Host
        +bool TrustedProxy
    }

    class RequestContext {
        +Details details
    }

    class RequestConsumers {
        <<external packages>>
        +ClientIP(r)
        +IsHTTPS(r)
        +Host(r)
    }

    Resolver ..> Details : produces
    Resolver ..> RequestContext : stores details
    RequestConsumers ..> RequestContext : reads
```

The resolver owns the trusted CIDR list and produces request-local details.
Consumers do not parse forwarding headers themselves; they read normalized
context values through the package helpers. `RequestContext` represents the
request context value rather than a persisted type or a separate Go struct.

## Forwarded request resolution

```mermaid
sequenceDiagram
    participant Client
    participant Proxy as Nginx or direct peer
    participant Middleware as Resolver.Middleware
    participant Consumer as Logger / handler / abuse

    Client->>Proxy: HTTP request with possible forwarding headers
    Proxy->>Middleware: Request and direct RemoteAddr
    Middleware->>Middleware: Parse direct peer
    alt direct peer is not trusted
        Middleware->>Middleware: Ignore forwarding metadata
        Middleware->>Middleware: Remove Forwarded and X-Forwarded-* headers
        Middleware->>Consumer: Context(ClientIP=direct, HTTPS=TLS, Host=request.Host)
    else direct peer is trusted
        Middleware->>Middleware: Validate bounded X-Forwarded-For chain
        Middleware->>Middleware: Validate single proto and valid host
        alt field is malformed or chain exceeds 20 hops
            Middleware->>Middleware: Fall back for that field to direct data
        else field is valid
            Middleware->>Middleware: Use normalized forwarded value
        end
        Middleware->>Middleware: Remove Forwarded and rewrite X-Forwarded-* headers
        Middleware->>Consumer: Context with normalized Details
    end
    Consumer-->>Client: Continue normal HTTP handling or return application response
```

The untrusted path prevents a direct caller from changing rate-limit identity,
secure-cookie decisions, logging identity, or future host/scheme decisions.
The trusted path still validates every field independently. A malformed
forwarded field does not invalidate otherwise safe direct connection data.
Nginx’s header contract is defined in
[`deploy/nginx/habitreserve-proxy.conf`](../../../deploy/nginx/habitreserve-proxy.conf)
and explained in [`doc/reverse_proxy.md`](../../../doc/reverse_proxy.md).

## Startup and middleware order

```mermaid
sequenceDiagram
    participant Main as server or admin main
    participant Config
    participant Resolver
    participant Chain as middleware.Chain
    participant Handler as router

    Main->>Config: LoadPublic or LoadAdmin
    Config-->>Main: TrustedProxyCIDRs
    Main->>Resolver: New(TrustedProxyCIDRs)
    alt invalid CIDR
        Resolver-->>Main: error
        Main-->>Main: log configuration error and exit
    else valid or empty list
        Resolver-->>Main: Resolver
        Main->>Chain: resolver.Middleware, Logger, Recover
        Chain->>Handler: serve normalized request
    end
```

The resolver runs before the logger and router in both services, as composed
in [`cmd/server/main.go`](../../../cmd/server/main.go) and
[`cmd/admin/main.go`](../../../cmd/admin/main.go). There is no runtime
configuration reload or shutdown action for this package.

## Boundaries and omitted detail

- The diagrams omit authentication, CSRF, database, and application routing;
  those systems consume the resolved metadata but do not belong to this
  package.
- `Details` is in-memory request state. It is never written to PostgreSQL,
  cookies, or an event stream.
- The proxy may overwrite headers before the request reaches the Go service,
  but the resolver remains defensive if a request reaches the service directly.
