# Repository guide for coding agents

## What this repository contains

HabitReserve has two runnable parts in this repository and one separate client repository:

- `cmd/server`: the public Go HTTP service and plain HTML/CSS/JavaScript web app.
- `cmd/admin`: a separate private Go admin service and dashboard.
- [`HabitReserve_Clients`](https://github.com/tbkmax/HabitReserve_Clients): the Windows Python/PySide6 timer client in a separate checkout. The server Makefile defaults to `../../HabitReserve_Clients`.

The Go services share PostgreSQL and embedded, forward-only migrations. The public service owns in-process Server-Sent Events (SSE) and, only when enabled by deployment configuration, the hourly inactive-account cleanup runner. The private admin service owns its own sessions, authorization, audit records, and an optional due-deletion worker. The Go foundation is also intended for reuse; read `doc/reuse_as_server_template.md` before removing product behavior.

Treat this repository's code, `go.mod`, `.env.example`, and `docker-compose.yml` as authoritative for the server; treat the separate client's code and `pyproject.toml` as authoritative for desktop releases when older prose disagrees. `doc/project_architecture.html` is a visual map; read the focused `doc/` file before changing a feature contract.

## Start here

- `cmd/server/main.go`: public service composition and shutdown order.
- `cmd/admin/main.go`: private composition, explicit owner bootstrap/password reset, and deletion worker.
- `internal/handler/routes.go`: public pages, APIs, and SSE routes.
- `internal/admin/handler.go` and `internal/admin/capabilities.go`: admin routes, CSRF, sessions, and role capabilities.
- `internal/user/user.go`: public domain types, sentinel errors, and the capability interfaces composing `Store`.
- `internal/database/user_timebank_v2_store.go`: canonical V2 timer transactions and action receipts; `user_timebank_store.go` supports legacy clients.
- `internal/database/user_*_store.go`: public PostgreSQL operations grouped by feature.
- `internal/admin/*_store.go`: private SQL operations and audit writes; `deletion_worker.go` finalizes due deletions.
- `internal/database/database.go` and `internal/database/migrations/`: connection pool and migrations.
- `internal/accountcleanup`: inactivity policy and optional hourly runner.
- `web/pages`, `web/static`: public frontend, with no build step; `web/admin`: private admin pages and assets.
- `HabitReserve_Clients/src/time_bank_tracker` in the separate checkout: Qt desktop UI, browser/PKCE login, API client, overlay, and hotkeys.
- `doc/DESIGN.txt`: UI rules.

## Package-local documentation

- Code directories may have a colocated `doc/` folder, such as `internal/config/doc/`. When investigating or editing code, read that directory's existing documentation first and use it alongside the source and tests. The code remains authoritative if documentation is stale.
- When editing code in a directory with a `doc/` folder, update the affected local documentation and record the change in its `doc/changelog.md`. Keep diagrams and behavior descriptions aligned with the implementation.
- When editing code in a directory without a `doc/` folder, create only that directory's `doc/changelog.md` and record the change there. Do not create architecture, backlog, or workflow files merely because the directory lacks them.
- Follow the corresponding files in `templates/doc/` for the format and content of each package-local document. Remove template prompt text from completed docs. Keep these folders beside their code, not in a `root_doc/` folder.
- Continue to update the focused repository-level `doc/` file when a change affects a broader feature contract or operational procedure.

## Architecture and boundaries

Normal public requests follow:

```text
Browser or desktop -> trusted-proxy resolver -> logger -> panic recovery -> handler -> user.Store -> PostgreSQL
```

Admin requests use a separate router and `admin.Store`, but share configuration, middleware, server lifecycle code, password hashing, migrations, and PostgreSQL.

- `internal/config`: environment parsing and defaults only.
- `internal/requestinfo`: trusted proxy and client-address resolution; trust forwarding headers only from configured proxy CIDRs.
- `internal/server`: `http.Server` construction and lifecycle only.
- `internal/middleware`: reusable logging and recovery wrappers.
- `internal/auth`: password hashing and signed public API tokens.
- `internal/abuse`: rate-limit policies and guards.
- `internal/user`: public domain contract; no HTTP or PostgreSQL details.
- `internal/database`: public SQL and transaction logic.
- `internal/handler`: public validation, auth, pages, APIs, and in-process event hubs.
- `internal/admin`: private domain, handlers, sessions, capability checks, audit, jobs, and SQL store.
- `internal/accountcleanup`: cleanup policy types and scheduling, independent of HTTP.

When `user.Store` changes, update the in-memory store in `internal/handler/auth_test.go`. Keep the public and admin processes separate; never expose admin routes through the public mux.

## Behavior to preserve

### HTTP and security

- `/api/` responses are JSON; errors use `{"error":"message"}`. Pages return HTML, `/health` is plain text, and event routes use `text/event-stream`.
- Reject unsupported methods and set `Allow`. Use the existing strict, size-limited JSON decoders.
- Public authentication accepts an HTTP-only session cookie or a Bearer token. Keep protected routes behind `AuthHandler.Authenticate` and preserve browser CSRF checks.
- Admin uses separate, short-lived sessions, CSRF tokens, capability checks, login rate limits, and audit records. `internal/admin/capabilities.go` is the authorization vocabulary; enforce capabilities on the server, not just in dashboard controls. Dangerous actions retain confirmation and password re-authentication.
- Admin browser access requires HTTPS through the loopback-only `admin-proxy` by default. The direct HTTP exception is limited to an explicitly enabled local loopback path. Preserve the public/admin proxy and network separation and narrow `TRUSTED_PROXY_CIDRS`.
- Never return password hashes or expose database, token, stack-trace, or other internal details. Do not commit `.env`, credentials, real tokens, or local TLS keys.
- Preserve page security headers. Expand the Content Security Policy only when required and as narrowly as possible.

### PostgreSQL and HabitReserve

- Add a new numbered `*.up.sql` migration for schema changes. Never edit or remove an applied migration; automatic down migrations are not supported.
- Put multi-step writes and their required audit events in transactions. Preserve `internal/user` sentinel errors so handlers can map statuses correctly.
- The V2 timer is canonical for the current browser home timer and desktop client: `GET/POST /api/time-bank/v2` and `GET /api/time-bank/v2/events`. Legacy `/api/time-bank` endpoints remain for older clients and other pages; both versions use the same PostgreSQL state.
- V2 GET, POST, and SSE report the same stored millisecond boundary and version; `sampled_at` is separate. Do not rewrite the stored boundary on reads or trust displayed client totals. Actions require a UUID `action_id` and `expected_version`; receipts make retries idempotent and stale versions conflict. Optional `client_action_at` is a bounded timing hint.
- Timer actions lock the user's state row and settle elapsed time, sessions, balance, and rankings atomically. The server stores an anchor rather than writing every second. Running intervals are excluded from completed rankings until settled.
- Normal public-service shutdown stops the cleanup runner, closes SSE streams, drains HTTP traffic, settles all running timers to idle, then closes PostgreSQL. Preserve that order.

### Account lifecycle and admin jobs

- Public self-deletion is disabled per account by default. Only an owner can grant or revoke that permission through the private admin service, with a reason and audit record. An allowed user must confirm the exact username; protected demo accounts stay protected.
- Admin deletion is owner-only and requires the current impact preview, reason, typed username, password re-authentication, CSRF, and `ADMIN_ENABLE_PERMANENT_DELETE=true`. A request suspends the account and schedules deletion after seven days; restore cancels a pending request. The admin worker runs at startup and hourly only when the gate is enabled.
- The admin worker deletes due accounts in transactions with audit writes. Accounts with external avatar/banner object keys remain queued until storage cleanup exists; do not orphan those objects. Preserve demo-account protection.
- Inactive-account cleanup has two gates: the database policy and `ACCOUNT_CLEANUP_EXECUTION_ENABLED=true`. The deployment gate defaults to false. The public runner starts only when it is enabled. Keep the preview, whitelist, job history, and audit behavior intact; this path currently has no warning or grace period.
- Keep secrets, TLS, database access, backup policy, and Docker resources in deployment configuration, not editable dashboard settings. Read `doc/database_backup_and_recovery.md` before changing deletion or recovery behavior.

### Live events and clients

- HabitReserve, friend/presence, ranking, and direct-message updates use in-memory SSE hubs. Durable messages, read receipts, announcements, and timer state live in PostgreSQL; typing indicators are ephemeral.
- SSE handlers remove the ordinary write deadline, send keepalives, honor cancellation, unsubscribe, and publish without blocking. Add any new hub to `AuthHandler.CloseEventStreams` and test shutdown.
- Hubs support one public server process only. Multi-replica delivery requires shared fan-out such as PostgreSQL notifications or Redis.
- The guest browser timer stores a millisecond boundary and revision in `localStorage` on actions; signed-in state is server-authoritative. Project both from snapshots rather than persisting a tick every second. Do not turn a failed account check into guest mode; preserve pending actions and reconciliation after reconnects.
- The Windows client uses browser login with PKCE, stores its rotating refresh token in the OS keyring, and calls the authoritative V2 API/SSE stream. Never collect the user's password in the desktop app. Keep local development CA verification aligned with `doc/reverse_proxy.md`.

## Frontend changes

- Use plain HTML, CSS, and JavaScript unless a framework is explicitly requested.
- Only `/static/` is public. Page files are read by Go; shared navigation replaces `<!-- APP_NAVIGATION -->`.
- For a new sidebar page, update the page, route, `TimeBankServer` allowlist, shared navigation, assets, cache version when appropriate, and handler tests.
- Reuse shared CSS and follow `doc/DESIGN.txt`. `account-nav.js` owns shared signed-in navigation/presence; `direct-messages.js` owns shared DM behavior. Alpine CSP is vendored in both public and admin static trees. `alpine-ui.js` and `alpine-admin.js` own interactive presentation state and trigger the CSS animation rules in their matching stylesheets; respect reduced-motion settings.
- Keep `EventSource` reconnect and authoritative reload behavior safe after transient failures.

## Verification

Run the smallest focused checks first, then the relevant broader suite for substantial changes:

```text
go test ./...
go vet ./...
node --test web/static/js/account-nav.test.js web/static/js/direct-messages.test.js web/static/js/home.test.js web/static/js/alpine-ui.test.js
node --test web/admin/static/js/dashboard.test.js
cd ../../HabitReserve_Clients && python -m pytest
make test
make build
docker compose config
make database-recovery-test
```

`make test` runs Go and the listed public browser tests; run the admin dashboard test separately when changing admin JavaScript. Compose validation needs the required environment values; the recovery test needs Docker. Format changed Go files with `gofmt`. Public handler tests normally use `httptest` and the in-memory store. Cover success, validation, method, authentication/authorization, and relevant failure paths. For browser changes, manually check guest and signed-in flows when both are affected. For desktop changes, check login, refresh, timer actions, SSE reconnect, overlay, and hotkeys as applicable. `.github/workflows/pull-request-ci.yml` also runs formatting, dependency/security checks, Compose validation, container builds, and recovery tests.

## Configuration and safe editing

- Update `internal/config/config.go`, `.env.example`, and config tests together when configuration changes. Go reads OS environment variables; it does not load `.env` itself. Compose uses `.env` for substitution.
- Required credentials have no development fallback: both Go services need `DATABASE_URL`, and the public service needs a non-placeholder `JWT_SECRET` of at least 32 characters. Owner creation uses the explicit `bootstrap-owner` command; recovery uses `reset-password`. Normal admin startup rejects bootstrap credentials.
- Keep Docker's stop grace period longer than `SHUTDOWN_TIMEOUT`. PostgreSQL stays on the private network; admin HTTP and HTTPS ports remain loopback-only unless the deployment architecture is deliberately changed. Local HTTPS setup is in `doc/reverse_proxy.md`.
- Update `README.md` for user-facing setup or endpoints, and the focused `doc/` file for behavior or invariants.
- Preserve unrelated working-tree changes. `TODO.md` and `doc/Completed_TODO.md` may contain user edits; do not rewrite them as part of another task.
- Do not run `scripts/resetDb.sh` unless the user explicitly asks to reset local data. It is destructive and environment-specific.
