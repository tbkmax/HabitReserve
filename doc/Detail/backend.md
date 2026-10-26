# Backend guide

This is the short overview of the Go server and its important behavior.

To start a different application from this repository, follow
[`reuse_as_server_template.md`](reuse_as_server_template.md).

## Request flow

```text
Browser -> Logger -> Panic recovery -> Route handler -> PostgreSQL
```

- `cmd/server/main.go` starts and stops the application.
- `internal/config` reads environment variables.
- `internal/server` configures the HTTP server and its timeouts.
- `internal/handler` contains routes and feature-grouped HTTP behavior. The
  shared `AuthHandler` composition type stays in `auth.go`; session,
  registration, profile, presence, and HabitReserve endpoints live in focused
  files beside it.
- `internal/middleware` logs requests and handles unexpected panics.
- `internal/auth` hashes passwords and creates login tokens.
- `internal/database` runs migrations and stores user data. `UserStore` is one
  PostgreSQL adapter whose methods are grouped into `user_*_store.go` files by
  capability so cross-table transactions can remain atomic without one large
  source file.
- `internal/user` defines the user and TimeBank data types.

The Go package, rather than an individual file, is the architectural boundary.
Splitting handlers and stores by feature does not create separate databases or
change dependency construction: `cmd/server` still creates one `UserStore` and
one `AuthHandler`. Registration, HabitReserve settlement, account deletion, and
other multi-table operations must continue to commit as a single transaction.
`internal/user` exposes narrow account, security, presence, ranking, HabitReserve, friend,
message, announcement, and desktop-session store interfaces; its aggregate
`Store` embeds them for application composition. `AuthHandler` keeps each
feature dependency under the corresponding narrow interface.

The private admin package follows the same organization. Its session, user,
announcement, account-cleanup, and audit behavior is separated into focused
handler and store files while retaining one `Handler` and one `DatabaseStore`.
The handler stores those dependencies through capability-specific interfaces,
while `admin.Store` remains the aggregate accepted by `NewHandler`.

## API routes

| Method | Route | Login required | Purpose |
| --- | --- | --- | --- |
| `POST` | `/api/register` | No | Legacy signup only when `PASSKEY_SIGNUP_REQUIRED=false` is explicitly configured |
| `POST` | `/api/register/begin`, `/api/register/finish` | No | Complete new account creation after passkey registration |
| `POST` | `/api/login` | No | Sign in with account username and password; existing-email login is available only with the explicit rollback setting |
| `POST` | `/api/login/passkey/begin`, `/api/login/passkey/finish` | No | Sign in with an account username and passkey |
| `POST` | `/api/recovery/begin`, `/api/recovery/finish`, `/api/recovery/reset` | No | Prove passkey or recovery-code control and reset a password |
| `POST` | `/api/logout` | No | Clear the session cookie and end active presence |
| `GET` | `/api/me` | Yes | Get the current user and profile |
| `GET` | `/api/me/settings` | Yes | Get profile settings |
| `PATCH` | `/api/me/settings` | Yes | Update profile settings |
| `POST` | `/api/me/security/step-up/begin`, `/api/me/security/step-up/finish` | Yes | One-time passkey proof for a sensitive action |
| `GET` / `POST` | `/api/me/security/passkeys` and its `begin`, `finish`, `remove` routes | Yes | List, add, and remove passkeys |
| `POST` | `/api/me/security/recovery-codes` | Yes | Regenerate one-time recovery codes after passkey proof |
| `GET` | `/api/profiles/{id}` | No | Get a profile if its visibility allows it |
| `GET` | `/api/time-bank` | Yes | Get the current timer state |
| `POST` | `/api/time-bank` | Yes | Send `work`, `play`, `stop`, or `reset_activity` |
| `GET` | `/api/time-bank/events` | Yes | Receive live timer changes |
| `GET` / `POST` | `/api/time-bank/v2` | Yes | Read the stored millisecond boundary or apply an idempotent timer action |
| `GET` | `/api/time-bank/v2/events` | Yes | Receive V2 stored-boundary updates |
| `GET` | `/api/dms` | Yes | List direct-message conversations |
| `GET` | `/api/dms/{user_id}` | Yes | Load the latest 50 messages with one user |
| `POST` | `/api/dms/{user_id}` | Yes | Send a message if that user's visibility permits it |
| `POST` | `/api/dms/{user_id}/read` | Yes | Mark messages from that user as read |
| `POST` | `/api/dms/{user_id}/typing` | Yes | Send an ephemeral typing signal |
| `GET` | `/api/dm-events` | Yes | Receive live message, read, and typing events |
| `GET` | `/api/announcements` | Yes | List visible system updates and unread count |
| `GET` | `/api/announcements/unread-count` | Yes | Get the Updates navigation badge count |
| `POST` | `/api/announcements/read` | Yes | Mark visible announcements read through an ID |

API responses use JSON. API errors have this shape:

```json
{"error":"message"}
```

Account usernames are unique and independent of public display names. The
passkey signup path requires no email and returns recovery codes only once.
See [`account_recovery.md`](account_recovery.md) for the security contract.

Web pages return HTML and `/health` returns plain text. See
[`responses.md`](responses.md) for the complete response rule.

## Login and security

- Passwords are stored as bcrypt hashes, never as plain text.
- Login returns a token and also sets an HTTP-only session cookie.
- Protected routes accept either the session cookie or a Bearer token.
- Public tokens carry an account auth version. Password resets and account
  security changes revoke existing public tokens and desktop refresh sessions.
- Cookie-authenticated `POST`, `PUT`, `PATCH`, and `DELETE` requests require
  the signed session-bound CSRF token added by the shared browser API helper.
- Bearer requests do not require CSRF tokens. Login and registration require
  the same-origin browser marker and JSON content type.
- Set a strong, private `JWT_SECRET` in production.
- Invalid input receives a safe client error; internal details are logged only
  on the server.

See [`csrf.md`](csrf.md) for the complete route, cookie, and client policy.

## Database

PostgreSQL stores users, settings, and one HabitReserve state per user. Migrations
run automatically when the server starts. If the database connection or a
migration fails, the server does not start.

The timer is not written to PostgreSQL every second. The database stores its
mode and anchor time, and the server calculates elapsed seconds when the timer
is read or changed. Timer actions lock the user's row to prevent two devices
from overwriting each other.

## Live synchronization

The event-stream route keeps multiple open pages synchronized. It sends changes
after a timer action; it does not run or own the timer. The browser calculates
the visual second-by-second display from the authoritative server state.

This event hub works for one server instance. Multiple server replicas will
later require a shared event system such as PostgreSQL `LISTEN/NOTIFY` or Redis.

More detail is available in [`habitreserve_sync.md`](habitreserve_sync.md).

## Shutdown behavior

A normal Ctrl+C, `docker compose stop`, or `docker compose down` does the
following:

1. Closes live event streams.
2. Stops accepting requests and finishes active requests.
3. Calculates every running timer through the shutdown moment.
4. Saves each running timer as `idle`.
5. Closes PostgreSQL.

Server downtime is not counted as work or play time. A forced kill or power loss
cannot run this cleanup.

## Run and verify

```text
make run                 Run locally
make test                Run all tests
go run ./scripts/generate_dev_tls.go
docker compose up --build proxy
docker compose down
```

Important settings are documented in `.env.example`. The main ones are
`PORT`, required `DATABASE_URL`, required public-service `JWT_SECRET`, the HTTP
timeouts, and `SHUTDOWN_TIMEOUT`. Docker publishes the public application only through the
HTTPS Nginx reverse proxy. See [`reverse_proxy.md`](reverse_proxy.md).
