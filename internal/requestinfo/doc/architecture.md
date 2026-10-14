# `internal/requestinfo` Architecture

## System overview

The `requestinfo` package resolves security-sensitive request metadata at the
HTTP trust boundary. It determines the effective client IP, scheme, and host
from the direct socket connection and, only when the direct peer belongs to a
configured trusted proxy CIDR, validated `X-Forwarded-*` headers.

Both the public service and the private admin service construct a
[`Resolver`](../requestinfo.go), install its middleware before logging and
handlers, and fail startup when `TRUSTED_PROXY_CIDRS` is malformed. An empty
configuration is valid and means that forwarding metadata is never trusted.
The deployment contract for the normal Nginx topology is documented in
[`doc/reverse_proxy.md`](../../../doc/reverse_proxy.md).

## Components

| Component | Responsibility | Source |
| --- | --- | --- |
| `Resolver` | Stores normalized trusted proxy prefixes and resolves request metadata. | [`requestinfo.go`](../requestinfo.go) |
| `Details` | Carries normalized `ClientIP`, `HTTPS`, `Host`, and `TrustedProxy` values. | [`requestinfo.go`](../requestinfo.go) |
| `Middleware` | Resolves metadata, removes unsupported or untrusted forwarding headers, and places details in request context. | [`requestinfo.go`](../requestinfo.go) |
| `FromRequest` and helpers | Reads middleware results or safely falls back to direct connection data. | [`requestinfo.go`](../requestinfo.go) |
| Public composition | Loads `TRUSTED_PROXY_CIDRS` and applies the resolver to the public router. | [`cmd/server/main.go`](../../../cmd/server/main.go), [`internal/config/config.go`](../../config/config.go) |
| Admin composition | Loads the same trust configuration and applies the resolver to the admin router. | [`cmd/admin/main.go`](../../../cmd/admin/main.go), [`internal/config/config.go`](../../config/config.go) |
| Nginx boundary | Overwrites `Host` and `X-Forwarded-*`, removes `Forwarded`, and passes only the intended proxy metadata. | [`habitreserve-proxy.conf`](../../../deploy/nginx/habitreserve-proxy.conf) |

The package does not perform authentication, authorization, rate limiting, or
proxy discovery. It supplies normalized inputs to those layers. The abuse
package uses [`requestinfo.ClientIP`](../../abuse/abuse.go) for client-based
limits, and the logger records the resolved client IP in
[`middleware.Logger`](../../middleware/logger.go).

## Runtime flow

1. Configuration loading reads `TRUSTED_PROXY_CIDRS` as a comma-separated list.
   Each non-empty item must be a valid CIDR; prefixes are masked before storage.
2. The service calls `requestinfo.New`. A parsing error is logged and prevents
   either service from starting.
3. `Resolver.Middleware` resolves details before the downstream logger and
   handler.
4. The direct peer must parse as an IP and match a trusted prefix before any
   forwarding header is considered.
5. `X-Forwarded-For` is parsed as a bounded chain of at most 20 IP addresses.
   The chain is walked from right to left while the current peer is trusted;
   resolution stops at the first untrusted address.
6. `X-Forwarded-Proto` and `X-Forwarded-Host` are accepted only as single,
   syntactically valid values. Invalid values retain direct connection data.
7. `Forwarded` is always removed. For an untrusted direct peer, all supported
   `X-Forwarded-*` headers are removed. For a trusted peer, they are replaced
   with normalized values so downstream code does not consume raw input.
8. The normalized `Details` value is stored in request context. Direct calls
   without middleware remain safe because `FromRequest` ignores forwarding
   headers and uses the socket peer and TLS state.

## Data ownership and invariants

- `Resolver.trusted` is immutable after construction and owns the configured
  trust boundary for the process.
- `Details` is request-local, stored in context, and is not persisted.
- The socket peer and TLS state are authoritative when the peer is not trusted.
- Only `X-Forwarded-For`, `X-Forwarded-Proto`, and `X-Forwarded-Host` are
  supported forwarding inputs. The standardized `Forwarded` header is not part
  of this application contract.
- Forwarded chains are bounded to 20 entries. Malformed or excessive chains
  fall back to the direct peer rather than producing a partial result.
- Host validation permits DNS names, IP literals, and optional numeric ports,
  while rejecting whitespace, path/query delimiters, malformed labels, and
  invalid ports.
- A trusted peer does not make malformed metadata valid; each forwarded field
  is validated independently.

## Security boundaries

The direct socket peer is the trust decision. A client that can connect
directly to the Go service cannot spoof its client IP, scheme, or host by
sending forwarding headers. In the standard Compose deployment, only the
fixed Nginx proxy address is trusted; the application value is derived from
`PUBLIC_PROXY_IP` and documented in
[`doc/reverse_proxy.md`](../../../doc/reverse_proxy.md).

The package deliberately does not trust all private addresses. Operators
must enumerate only proxy infrastructure that is prevented from being
impersonated. If a load balancer is added, its header contract and address
range must be reviewed together with the forwarding-chain tests.

## Deployment and operations

`requestinfo` has no goroutines, timers, database calls, external services, or
shutdown hook. Its only deployment input is `TRUSTED_PROXY_CIDRS`. The public
and admin processes each create their own resolver, so changing configuration
requires restarting the affected service.

Focused behavior is covered by
[`requestinfo_test.go`](../requestinfo_test.go), including trusted and
untrusted peers, chain traversal, malformed values, excessive chains,
header removal, direct TLS, and invalid configuration.

## Current behavior versus future behavior

Current behavior supports a bounded `X-Forwarded-For` chain for a future
multi-proxy topology, but the current Nginx configuration sends only the
direct client address. No shared proxy registry, distributed trust decision,
or support for the standardized `Forwarded` header exists.
