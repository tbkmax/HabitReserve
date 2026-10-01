# Repository guide for coding agents

## What this repository contains

This is a HabitReserve product with three runnable parts:

- `cmd/server`: the public Go HTTP service and vanilla HTML/CSS/JavaScript web app.
- `cmd/admin`: a separate private Go admin service.
- `desktop`: a Windows Python/PySide6 timer client.

Both Go services use the same PostgreSQL database and embedded, forward-only migrations. The public service also owns in-memory Server-Sent Events (SSE) and the hourly inactive-account cleanup job. The code is still intended to be reusable as a server template; read `doc/reuse_as_server_template.md` before removing product-specific behavior.

Treat the code, `go.mod`, `desktop/pyproject.toml`, and `.env.example` as authoritative when older prose disagrees. See `doc/project_architecture.html` for a visual map.

## Start here

- `cmd/server/main.go`: public service composition and shutdown order.
- `cmd/admin/main.go`: private admin composition and owner bootstrap/reset flow.
- `internal/handler/routes.go`: public pages, APIs, and SSE routes.
- `internal/admin/handler.go`: admin routes, sessions, CSRF checks, and permissions.
- `internal/user/user.go`: public domain types, sentinel errors, and the `Store` interface.
- `internal/database/user_store.go`: public PostgreSQL store and HabitReserve transactions.
- `internal/admin/store.go`: admin PostgreSQL operations and audit writes.
- `internal/database/database.go` and `internal/database/migrations/`: connection pool and migrations.
- `internal/accountcleanup`: hourly account-cleanup runner and shared policy types.
- `web/pages`, `web/static`: framework-free public frontend; there is no build step.
- `web/admin`: private admin pages and assets, served only by `cmd/admin`.
- `desktop/src/time_bank_tracker`: Qt desktop UI, browser/PKCE login, API client, overlay, and hotkeys.
- `doc/DESIGN.txt`: UI rules. Read the focused file in `doc/` before changing a feature contract.

## Architecture and boundaries

Normal public requests follow:

```text
Browser or desktop -> logger -> panic recovery -> handler -> user.Store -> PostgreSQL
```

Admin requests use a separate router and `admin.Store`, but share configuration, middleware, server lifecycle code, password hashing, migrations, and PostgreSQL.

- `internal/config`: environment parsing and defaults only.
- `internal/server`: `http.Server` construction and lifecycle only.
- `internal/middleware`: reusable logging and recovery wrappers.
- `internal/auth`: password hashing and signed public API tokens.
- `internal/user`: public domain contract; no HTTP or PostgreSQL details.
- `internal/database`: public SQL and transaction logic.
- `internal/handler`: public validation, auth, pages, APIs, and in-process event hubs.
- `internal/admin`: private admin domain, handlers, sessions, authorization, audit, and SQL store.
- `internal/accountcleanup`: cleanup policy types and scheduling, independent of HTTP.

When `user.Store` changes, update the in-memory store in `internal/handler/auth_test.go`. Keep the public and admin processes separate; do not expose admin routes through the public mux.

## Behavior to preserve

### HTTP and security

- `/api/` responses are JSON; errors use `{"error":"message"}`. Pages return HTML, `/health` is plain text, and event routes use `text/event-stream`.
- Reject unsupported methods and set `Allow`. Use the existing strict, size-limited JSON decoders.
- Public authentication accepts the HTTP-only session cookie or a Bearer token. Keep protected routes behind `AuthHandler.Authenticate`.
- Admin authentication uses a separate short-lived cookie, CSRF tokens, roles, rate limiting, and audit records. Dangerous actions require the existing confirmation and re-authentication checks.
- Never return password hashes or expose database, token, stack-trace, or other internal details. Do not commit `.env`, credentials, or real tokens.
- Preserve page security headers. Expand the Content Security Policy only when required and as narrowly as possible.

### PostgreSQL and HabitReserve

- Add a new numbered `*.up.sql` migration for schema changes. Never edit or remove an applied migration; automatic down migrations are not supported.
- Put multi-step writes in transactions and preserve `internal/user` sentinel errors so handlers can map statuses correctly.
- HabitReserve actions lock the user's state row and settle elapsed time atomically. The server stores an anchor; it does not write every second or trust client totals.
- Completed sessions update balance and leaderboard aggregates together. A running interval is excluded from rankings until settled.
- Normal public-service shutdown stops the cleanup runner, closes SSE streams, drains HTTP traffic, settles all running timers to idle, then closes PostgreSQL. Preserve that order.

### Live events and clients

- HabitReserve, friend/presence, ranking, and direct-message updates use in-memory SSE hubs. Durable messages, read receipts, announcements, and timer state live in PostgreSQL; typing indicators are ephemeral.
- SSE handlers remove the ordinary write deadline, send keepalives, honor cancellation, unsubscribe, and publish without blocking. Add any new hub to `AuthHandler.CloseEventStreams` and test shutdown.
- Hubs support one public server process only. Multi-replica delivery requires shared fan-out such as PostgreSQL notifications or Redis.
- Guest browser timer data is stored in `localStorage`; signed-in data is server-authoritative. Preserve both paths where a page supports both.
- The Windows client uses browser login with PKCE, stores the rotating refresh token in the OS keyring, and calls the same authoritative HabitReserve API/SSE stream. Never collect the user's password in the desktop app.

## Frontend changes

- Use plain HTML, CSS, and JavaScript unless a framework is explicitly requested.
- Only `/static/` is public. Page files are read by Go; shared navigation replaces `<!-- APP_NAVIGATION -->`.
- For a new sidebar page, update the page, route, `TimeBankServer` allowlist, shared navigation, assets, cache version when appropriate, and handler tests.
- Reuse shared CSS and follow `doc/DESIGN.txt`. `account-nav.js` owns shared signed-in navigation/presence; `direct-messages.js` owns shared DM behavior.
- Keep `EventSource` reconnect and authoritative reload behavior safe after transient failures.

## Verification

Run the smallest focused checks first, then the full relevant suite for substantial changes:

```text
go test ./...                                      All Go tests
go vet ./...                                       Go static checks
node --test web/static/js/direct-messages.test.js Browser DM tests
cd desktop && python -m pytest                    Desktop tests
make test                                          Go + browser tests
make build                                         Build public and admin binaries
docker compose config                              Validate Compose configuration
docker compose up --build                          Run app, admin, and PostgreSQL
```

Format changed Go files with `gofmt`. Public handler tests normally use `httptest` and the in-memory store. Cover success, validation, method, authentication/authorization, and relevant failure paths. For browser changes, manually check guest and signed-in flows when both are affected; for desktop changes, check login, refresh, timer actions, SSE reconnect, overlay, and hotkeys as applicable.

## Configuration and safe editing

- Update `internal/config/config.go`, `.env.example`, and config tests together when configuration changes. Go reads OS environment variables; it does not load `.env` itself. Compose uses `.env` for substitution.
- Keep Docker's stop grace period longer than `SHUTDOWN_TIMEOUT`. PostgreSQL stays on the private network; the admin port remains loopback-only unless deployment architecture is deliberately changed.
- Update `README.md` for user-facing setup or endpoints, and the focused `doc/` file for behavior or invariants.
- Preserve unrelated working-tree changes. `TODO.md` and `doc/Completed_TODO.md` may contain user edits; do not rewrite them as part of another task.
- Do not run `scripts/resetDb.sh` unless the user explicitly asks to reset local data. It is destructive and environment-specific.
