# Repository guide for coding agents

## Purpose

This repository is a Go HTTP server and a vanilla HTML/CSS/JavaScript Time Bank application. It includes accounts, profiles, a work/play timer, friends, rankings, direct messages, PostgreSQL persistence, and Server-Sent Events (SSE). It is also intended to remain reusable as a server template; read `doc/reuse_as_server_template.md` before removing product-specific code.

Keep this file concise. Use it as a map, then inspect the implementation and the relevant document before changing behavior. Treat `go.mod`, the code, and `.env.example` as authoritative when older prose disagrees.

## Start here

- `cmd/server/main.go`: composition root and startup/shutdown order.
- `internal/handler/routes.go`: central route registration.
- `internal/user/user.go`: domain data types, sentinel errors, and the `Store` interface used by handlers.
- `internal/database/user_store.go`: PostgreSQL implementation of accounts, Time Bank, friends, rankings, and messages.
- `internal/database/database.go`: connection pool and embedded migration runner.
- `internal/database/migrations/`: ordered, forward-only schema migrations.
- `internal/handler/auth.go`: authentication middleware, account/profile endpoints, strict JSON decoding, and shared response helpers.
- `internal/handler/timebank.go`: page/static-file serving and shared application navigation.
- `web/pages/`: HTML pages. Pages with the application sidebar require `<!-- APP_NAVIGATION -->`.
- `web/static/css/` and `web/static/js/`: framework-free browser assets; there is no frontend build step.
- `doc/backend.md`: short request-flow and backend behavior overview.
- `doc/responses.md`: response-format contract.
- `doc/time_bank_sync.md`, `doc/ranking_and_settings.md`, and `doc/direct_messages.md`: feature invariants.
- `doc/DESIGN.txt`: visual design rules for UI work.
- `TODO.md`: future work, not a statement that unchecked items are already implemented.

## Runtime flow

The application is assembled in `cmd/server/main.go`:

1. Load environment configuration.
2. Connect to PostgreSQL and run migrations.
3. Create the database store, token manager, handlers, router, and middleware.
4. Start the HTTP server.
5. On SIGINT/SIGTERM, close event streams, gracefully stop HTTP traffic, settle running timers, and close the database pool.

The normal request path is browser/client -> request logger -> panic recovery -> route handler -> store -> PostgreSQL. Preserve the shutdown ordering when adding long-lived connections or background state.

## Package boundaries

- `internal/config`: environment parsing and defaults only.
- `internal/server`: `http.Server` construction and lifecycle only.
- `internal/middleware`: reusable HTTP wrappers. API panic responses are JSON; browser-route panic responses are plain text.
- `internal/auth`: password hashing and signed authentication tokens.
- `internal/user`: domain types and storage contract; it must not depend on HTTP or PostgreSQL details.
- `internal/database`: SQL and transaction logic implementing `user.Store`.
- `internal/handler`: HTTP validation, authentication, response formatting, page serving, and in-process event hubs.

Add a feature by updating the domain/store contract, database implementation, handler, route table, browser assets, tests, and documentation as applicable. When `user.Store` changes, update the in-memory test implementation in `internal/handler/auth_test.go` as well.

## HTTP and security conventions

- Routes under `/api/` return JSON. Errors use `{"error":"message"}` through the shared helpers in `internal/handler/auth.go`.
- `/health` returns plain text. Page routes return HTML, and SSE routes use `text/event-stream`.
- Reject unsupported methods and set the `Allow` header. Follow nearby handlers rather than silently accepting extra methods.
- Decode JSON with the existing strict helper: bodies are limited, unknown fields are rejected, and only one JSON object is allowed.
- Do not expose database, token, stack-trace, or other internal error details to clients. Log internal detail and return a stable client-safe message.
- Keep protected routes behind `AuthHandler.Authenticate`. Authentication currently accepts the HTTP-only session cookie or a Bearer token.
- Never return password hashes. Do not commit `.env`, credentials, real tokens, or production secrets.
- Preserve the page security headers in `servePage`. If external assets or connections are added, update the Content Security Policy deliberately and narrowly.

## Database and Time Bank invariants

- The application targets PostgreSQL through `pgx`; starting the real server requires a reachable database.
- Migrations are embedded in the binary, applied alphabetically at startup, and recorded in `schema_migrations`.
- Add a new numbered `*.up.sql` migration for schema changes. Do not edit or delete a migration that may already have been applied. Automatic down migrations are not supported.
- Multi-step writes belong in transactions. Preserve domain sentinel errors from `internal/user` so handlers can map them to correct HTTP statuses.
- Time Bank actions lock the user's state row and settle elapsed time atomically. Do not replace this with per-second database writes or client-authoritative totals.
- Running time is calculated from the stored anchor. Completed work/play totals drive rankings; a running interval is excluded until an action settles it.
- Resetting an activity must keep sessions, balance, state, and leaderboard aggregates consistent.
- Normal shutdown settles every running timer and changes it to idle so server downtime is not counted.

## Live-event invariants

- Time Bank, friend progress, ranking, and direct-message events use in-memory SSE hubs in `internal/handler`.
- SSE handlers intentionally remove the ordinary write deadline and send keepalives. Preserve request cancellation, unsubscribe cleanup, and non-blocking publication.
- Add every new long-lived hub to `AuthHandler.CloseEventStreams` and cover shutdown behavior with tests.
- The hubs support one server process only. Do not claim multi-replica delivery without adding shared fan-out such as PostgreSQL notifications or Redis.
- Durable messages/read receipts live in PostgreSQL; typing state is intentionally ephemeral.

## Frontend conventions

- Use plain HTML, CSS, and JavaScript; do not introduce a framework or build pipeline unless explicitly requested.
- Only `/static/` is publicly served. HTML source pages are read by the Go server and shared navigation is injected by `appNavigation`.
- For a new sidebar page, update the page file, route registration, the allowlist in `TimeBankServer`, shared navigation, associated CSS/JS, and handler tests.
- `account-nav.js` owns shared authentication-aware navigation. Direct-message behavior is shared through `direct-messages.js`.
- Guest Time Bank data/history is stored in browser `localStorage`; signed-in state is server-authoritative. Preserve both paths when changing the home page, charts, or registration import.
- Browser live updates use `EventSource`; reconnect and authoritative reload behavior should remain safe after transient failures.
- Keep cache-version query strings and `frontendVersion` consistent when intentionally versioning changed browser assets.
- Follow `doc/DESIGN.txt` for visual changes and reuse shared CSS before adding page-specific duplicates.

## Commands and verification

Use the smallest checks that cover the change, then run the full suite before handing off substantial work.

```text
make run                 Run the server (requires PostgreSQL)
make test                Run all Go tests and the Node direct-message test
make build               Build bin/server
go test ./...            Run all Go tests
go vet ./...             Run Go static checks
node --test web/static/js/direct-messages.test.js
docker compose up --build
docker compose config
```

- Format changed Go files with `gofmt`.
- Most handler tests use `httptest` and the in-memory `user.Store` in `internal/handler/auth_test.go`; prefer that pattern for HTTP behavior.
- Add success, validation, method, authentication/authorization, and relevant failure coverage for changed endpoints.
- If page serving or shared navigation changes, run `internal/handler/timebank_test.go` and verify both route and static-file restrictions.
- If SSE behavior changes, test initial delivery or broadcast behavior and clean shutdown without leaking a blocked stream.
- If browser behavior changes, manually verify guest and signed-in flows when both are affected.
- Do not run the destructive `scripts/resetDb.sh` unless the user explicitly asks to reset the local development database; it deletes local database data and contains environment-specific assumptions.

## Configuration and documentation

- `internal/config/config.go` defines runtime defaults. `.env.example` documents supported variables. Update both and their tests when configuration changes.
- The Go application reads operating-system environment variables; it does not load `.env` itself. Docker Compose uses `.env` for substitution.
- Keep Docker's stop grace period longer than `SHUTDOWN_TIMEOUT`.
- Update `README.md` for user-visible setup, commands, or endpoints. Update the focused file in `doc/` when feature contracts or invariants change.
- Preserve unrelated working-tree changes. In particular, do not rewrite `TODO.md` as part of another task.
