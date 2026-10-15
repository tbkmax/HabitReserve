# `internal/config` architecture

## Overview

`internal/config` reads operating-system environment variables into a `Config`
value for either the public HTTP service or the private admin service. It owns
defaults and the validation performed by `LoadPublic` and `LoadAdmin`. It does
not read `.env` files, connect to PostgreSQL, start listeners, or run jobs.
Docker Compose reads `.env` for substitution and passes selected variables to
each container; direct Go runs need those variables in the process environment.
See [`config.go`](../config.go), [`.env.example`](../../../.env.example), and
[`docker-compose.yml`](../../../docker-compose.yml).

## Components and consumers

| Component | Responsibility | Consumer |
| --- | --- | --- |
| `Config` | Holds public and private metrics addresses, HTTP timeouts, credentials, feature gates, proxy trust input, passkey settings, and `abuse.Config`. | [`cmd/server/main.go`](../../../cmd/server/main.go), [`cmd/admin/main.go`](../../../cmd/admin/main.go) |
| `LoadPublic` | Loads shared values, parses public cleanup and passkey flags, and requires `DATABASE_URL` and a valid `JWT_SECRET`. | Public service startup |
| `LoadAdmin` | Loads shared values, strictly validates admin session lifetime and admin flags, and requires `DATABASE_URL`. It does not require a JWT secret. | Private admin service and its one-shot commands |
| `loadRateLimits` | Starts from `abuse.DefaultConfig` and applies positive environment overrides. | Public [`handler.NewAbuseProtection`](../../handler/abuse.go) through `Config.RateLimits` |
| `Addr` | Joins `Host` and `Port` for the HTTP listener address. | [`internal/server`](../../server/server.go) |

The loaders return a new `*Config` or an error before service composition
continues. Configuration is loaded at startup; there is no reload mechanism.
[`config_test.go`](../config_test.go) covers the package's documented defaults,
required values, strict flags, admin session bounds, and fallback behavior.

## Runtime flows

The public entry point calls `LoadPublic`, then validates trusted proxy CIDRs in
[`requestinfo.New`](../../requestinfo/requestinfo.go), connects to PostgreSQL,
configures the public token manager and passkeys, starts the HTTP server, and
conditionally starts the account-cleanup runner. The private entry point calls
`LoadAdmin`, connects to PostgreSQL, and either executes an admin command or
builds its own handler and HTTP server. The admin due-deletion worker starts only
when `AdminEnablePermanentDelete` is true. These composition and shutdown
sequences are owned by the two `main` packages, not by `internal/config`.

`load()` supplies common fields to both loaders. `LoadPublic` specifically
parses `ACCOUNT_CLEANUP_EXECUTION_ENABLED`, `PASSKEY_SIGNUP_REQUIRED`, and
`LOCAL_DEV_DISABLE_RATE_LIMITS`.
`LoadAdmin` specifically parses `ADMIN_ALLOW_INSECURE_LOCAL_HTTP`,
`ADMIN_AUTO_BOOTSTRAP`, `ADMIN_ENABLE_PERMANENT_DELETE`, and
`ACCOUNT_CLEANUP_EXECUTION_ENABLED`, and checks `ADMIN_SESSION_TTL` is within
5–60 minutes. Admin-only gates are not activated by `LoadPublic`.

## Data and configuration ownership

| Input | Current rule | Subsequent owner |
| --- | --- | --- |
| `DATABASE_URL` | Required and trimmed for both services; connection validity is checked when connecting. | [`internal/database`](../../database/database.go) |
| `METRICS_ADDR` | Defaults to `127.0.0.1:9090` for public and `127.0.0.1:9091` for admin direct runs; Compose sets `0.0.0.0:9090` inside each container on its private network. | [`internal/observability`](../../observability/metrics.go) |
| `JWT_SECRET` | Public only: required, at least 32 characters, and neither documented placeholder; admin sessions do not use it. | [`internal/auth`](../../auth/token.go) for public token signing |
| `HOST`, `PORT`, HTTP timeouts | Defaults are `""`, `8080`, `10s` read, `10s` write, `120s` idle, and `10s` shutdown. Invalid duration strings fall back; positive bounds are not enforced here. | [`internal/server`](../../server/server.go) and the entry points |
| `TOKEN_TTL` | Defaults to `24h`; invalid duration strings fall back. | Public token manager |
| `ADMIN_SESSION_TTL` | Admin load defaults to `30m` and requires 5–60 minutes. | [`internal/admin`](../../admin/handler.go) |
| `TRUSTED_PROXY_CIDRS` | Trimmed string; syntax and trust are checked later by `requestinfo.New`. Empty means no trusted proxies. | [`internal/requestinfo`](../../requestinfo/requestinfo.go) |
| `WEBAUTHN_RP_ID`, `WEBAUTHN_ORIGIN`, `PASSKEY_SIGNUP_REQUIRED` | Public load defaults to `localhost`, `https://localhost`, and `true`; passkey setup validates the effective values later. | Public auth handler |
| `RATE_LIMIT_*` | Positive integer/duration overrides; invalid or nonpositive values fall back to defaults. Maximum login cooldown is raised to at least the base delay. | [`internal/abuse`](../../abuse/abuse.go) and public handlers |
| `LOCAL_DEV_DISABLE_RATE_LIMITS` | Strict default-off Boolean; enabled only with `WEBAUTHN_RP_ID=localhost` and `WEBAUTHN_ORIGIN=https://localhost`. It bypasses public request throttles, login cooldowns, and the pending-signup cap. | Public auth handler and security store |
| Deletion and cleanup gates | Strict literal `true`/`false`; both execution gates default to false. | Public cleanup runner; admin handler and deletion worker |

The config package persists no rows, owns no event stream, and schedules no job.
Database-managed inactivity policy is a separate requirement from the deployment
gate. See [`doc/account_auto_delete.md`](../../../doc/account_auto_delete.md)
and [`doc/account_deletion.md`](../../../doc/account_deletion.md).

## Security boundaries

- Required credentials have no development fallback. Keep real secrets in the
  deployment environment; never commit `.env`. Admin bootstrap credentials are
  loaded as values, but normal admin serving rejects their presence and the
  one-shot commands validate them in [`cmd/admin/main.go`](../../../cmd/admin/main.go).
- `TRUSTED_PROXY_CIDRS` is only an input here. The resolver rejects malformed
  CIDRs and trusts forwarding headers only from configured direct peers. See
  [`doc/reverse_proxy.md`](../../../doc/reverse_proxy.md).
- `ADMIN_ALLOW_INSECURE_LOCAL_HTTP` is a strict, default-off local exception.
  The admin handler enforces its loopback restriction; Compose keeps admin HTTP
  and HTTPS ports on loopback. See
  [`doc/production_configuration.md`](../../../doc/production_configuration.md).
- The deployment deletion gates alone do not authorize deletion: database
  policy, admin capability, re-authentication, confirmation, and audit rules
  remain in their owning packages.

## Deployment and operations

The checked-in [`.env.example`](../../../.env.example) documents operator inputs;
[`docker-compose.yml`](../../../docker-compose.yml) constructs container
`DATABASE_URL` values and sets proxy CIDRs for the isolated public and admin
networks. The public and private processes load separately and do not share an
HTTP mux. On a load error, each entry point logs the error and exits before
opening a listener. `SHUTDOWN_TIMEOUT` is consumed by the entry points when
they stop their HTTP servers and workers; the config package has no shutdown
work of its own. Keep container stop grace longer than that timeout.

For changes to this contract, update [`config.go`](../config.go),
[`config_test.go`](../config_test.go), [`.env.example`](../../../.env.example),
and the relevant deployment documentation together. The reusable foundation
boundary is described in
[`doc/reuse_as_server_template.md`](../../../doc/reuse_as_server_template.md).
