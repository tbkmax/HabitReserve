# Reusing this project as a Go server template

This repository contains two parts:

1. Reusable server infrastructure: configuration, HTTP timeouts, graceful
   shutdown, logging, panic recovery, PostgreSQL connection, and migrations.
2. The HabitReserve application: its pages, users, profiles, timers, API handlers,
   database tables, and live event stream.

For an unrelated project, keep the infrastructure and replace the HabitReserve
application. Follow the steps below in order.

## Step 1: Choose what to keep

Choose one starting point before deleting files.

### Option A: Server foundation only

Use this for an unrelated API or website. Keep:

- `cmd/server/main.go`, but simplify it in Step 5;
- `internal/config`;
- `internal/server`;
- `internal/middleware`;
- `internal/database/database.go` and the migrations folder if PostgreSQL is
  needed;
- `internal/handler/health.go` and its test;
- `Dockerfile`, `docker-compose.yml`, `.env.example`, and `Makefile` after
  updating them.

Delete the HabitReserve and account implementation listed in Step 3.

### Option B: Keep login and profiles

Use this if the new project needs email/password accounts. Keep:

- everything from Option A;
- `internal/auth` for bcrypt password hashing and signed tokens;
- the user parts of `internal/user/user.go`;
- `internal/database/user_store.go`, `user_account_store.go`,
  `user_registration_store.go`, and `user_presence_store.go` for the retained
  account and profile behavior;
- `internal/handler/auth.go`, `session_handler.go`,
  `registration_handler.go`, `profile_handler.go`, `validation.go`, and
  `api_helpers.go` for register, login, logout, authentication, profiles, and
  settings;
- migrations `000001`, `000002`, and `000003` if their schema fits the new app.

HabitReserve HTTP behavior is isolated in `timebank_api.go`, and its PostgreSQL
behavior is isolated in `user_timebank_store.go`. Registration still imports an
optional local HabitReserve state, so remove that request field and the related
transaction steps when keeping accounts without HabitReserve. See Step 4.

### Option C: Keep the complete HabitReserve application

Use this only when the new project is another version of HabitReserve. Rename the
module and product, then add features without deleting the application files.

## Step 2: Copy and rename the project

Copy the repository into a new directory or create a new repository from it.
Do not copy generated or private data:

- `.git` — old repository history, unless intentionally preserving it;
- `.env` — local secrets;
- `bin` — compiled programs.

Choose a real Go module path, for example:

```text
example.com/your-name/your-server
```

Change it with:

```text
go mod edit -module example.com/your-name/your-server
```

Then replace every Go import beginning with `app/` with the new module path:

```text
app/internal/config
```

becomes:

```text
example.com/your-name/your-server/internal/config
```

Finally run:

```text
go mod tidy
go test ./...
```

Do this before feature work so import errors are easy to identify.

## Step 3: Remove HabitReserve-specific files

For Option A, delete:

```text
web/
internal/handler/pages.go
internal/handler/timebank_api.go
internal/handler/timebank_test.go
internal/handler/timebank_events.go
internal/handler/timebank_events_test.go
internal/handler/auth.go
internal/handler/session_handler.go
internal/handler/registration_handler.go
internal/handler/profile_handler.go
internal/handler/presence_handler.go
internal/handler/validation.go
internal/handler/api_helpers.go
internal/handler/auth_test.go
internal/database/user_store.go
internal/database/user_*_store.go
internal/user/
internal/auth/
internal/database/migrations/000001_create_users.up.sql
internal/database/migrations/000002_create_user_settings.up.sql
internal/database/migrations/000003_add_profile_banner.up.sql
internal/database/migrations/000004_create_time_bank_states.up.sql
doc/habitreserve_sync.md
doc/users_data_table.md
doc/timebank_design.txt
TODO.md
```

`doc/timebank_design.txt` is product-specific and can be removed separately.


For Option B, delete only the HabitReserve files and migration `000004`. In the
remaining files, remove:

- `TimeBankState` and `TimeBankInitial` from `internal/user/user.go`;
- the `TimeBankStore` capability and its embedding in the aggregate
  `user.Store`;
- `user_timebank_store.go` and the HabitReserve initialization steps from
  `user_registration_store.go`;
- `timebank_api.go`, `timebank_events.go`, and the HabitReserve hub fields and
  shutdown calls from `AuthHandler`;
- `time_bank` registration input and its validation;
- `/api/time-bank` and `/api/time-bank/events` from the route table;
- the `TimeBank`-named shutdown calls from `cmd/server/main.go`.

Only delete migrations when creating a new database for the new project. Never
remove or edit an already-applied migration in a deployed application; add a
new migration instead.

## Step 4: Replace the routes

`internal/handler/routes.go` is the central route table. For a minimal server,
replace its HabitReserve routes with something like:

```go
package handler

import "net/http"

func NewMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", Health)
	return mux
}
```

Add each new feature explicitly:

```go
mux.HandleFunc("GET /api/widgets", widgets.List)
mux.HandleFunc("POST /api/widgets", widgets.Create)
```

Using method-aware patterns prevents the same handler from manually accepting
or rejecting every HTTP method. This requires Go 1.22 or newer; this project
currently targets Go 1.26.

Keep API routes under `/api/` because panic recovery uses that prefix to choose
JSON error responses. Browser and static routes may live outside `/api/`.

## Step 5: Simplify application startup and shutdown

The current `cmd/server/main.go` creates the HabitReserve user store, authentication
handler, live stream, and timer shutdown behavior. Remove those pieces for
Option A.

A database-backed generic server should perform this lifecycle:

```go
cfg := config.Load()

pool, err := database.Connect(context.Background(), cfg.DatabaseURL)
if err != nil {
	slog.Error("Database connection failed", "error", err)
	os.Exit(1)
}
if err := database.Migrate(context.Background(), pool); err != nil {
	pool.Close()
	slog.Error("Database migration failed", "error", err)
	os.Exit(1)
}

mux := handler.NewMux()
wrapped := middleware.Chain(mux, middleware.Logger, middleware.Recover)
srv := server.New(cfg, wrapped)
srv.Start()

signals := make(chan os.Signal, 1)
signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
<-signals

shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
defer cancel()
if err := srv.Stop(shutdownCtx); err != nil {
	slog.Error("Server shutdown incomplete", "error", err)
}
pool.Close()
```

If the new server has long-lived connections, such as WebSockets or event
streams, signal them to close before calling `srv.Stop`. If application data
must be finalized, do that after HTTP requests finish and before closing the
database.

If PostgreSQL is not needed, remove the connection, migration, and pool lines;
remove `DATABASE_URL` from the configuration; and remove the database service
from Docker Compose.

## Step 6: Create the new data model

For each new database feature:

1. Add a numbered migration under `internal/database/migrations`.
2. Add plain Go data types in a focused package under `internal`.
3. Add a store that contains SQL and accepts `context.Context`.
4. Add handlers that validate requests and call the store.
5. Register the handlers in `routes.go`.
6. Add happy-path and error-path tests.

Migration filenames run in alphabetical order. A useful format is:

```text
000001_create_widgets.up.sql
000002_add_widget_status.up.sql
```

The migration runner embeds these files into the program and records applied
filenames in `schema_migrations`. Create forward migrations for later changes;
the current runner does not support automatic rollback migrations.

## Step 7: Decide whether to keep authentication

If authentication is kept:

- change the `users` and `user_settings` schema to match the new product;
- keep password hashes out of every JSON response;
- keep protected routes behind `Authenticate`;
- use a long random `JWT_SECRET` in every non-development environment;
- decide whether accepting both cookies and Bearer tokens is necessary;
- preserve or replace the signed, session-bound CSRF protection before using
  public session cookies, and explicitly design any credentialed cross-origin
  browser access;
- add login/register rate limits before public deployment.

The current logout endpoint clears the browser cookie. It does not revoke a
Bearer token that was already copied, because tokens are self-contained. Add a
server-side session or token-revocation system if immediate revocation is a
requirement.

If authentication is removed, also remove `JWTSecret` and `TokenTTL` from the
configuration, their environment variables, and the unused `x/crypto`
dependency by running `go mod tidy`.

## Step 8: Update configuration

Review all fields in `internal/config/config.go` and `.env.example`.

Usually keep:

- `PORT` and `HOST`;
- `READ_TIMEOUT`, `WRITE_TIMEOUT`, and `IDLE_TIMEOUT`;
- `SHUTDOWN_TIMEOUT`;
- `DATABASE_URL` when PostgreSQL is used.

Remove HabitReserve or authentication settings that the new project does not use.
Add tests for every new setting and its fallback value. Credentials and
signing secrets should be required instead of receiving a development
fallback; use service-specific validation so one binary does not require an
unrelated service's secret.

Important: the Go application reads operating-system environment variables. It
does not load `.env` itself. Docker Compose reads `.env` for substitution. When
running with `go run`, set variables in the shell, use your IDE environment
settings, or intentionally add a `.env` loading library.

Never commit `.env` or real secrets. Keep safe examples in `.env.example`.

## Step 9: Update Docker and scripts

In `docker-compose.yml`:

- change the database name and credentials;
- remove `JWT_SECRET` and `TOKEN_TTL` when authentication is removed;
- add any new application settings;
- keep `stop_grace_period` longer than `SHUTDOWN_TIMEOUT`;
- remove the `db` service and `pgdata` volume if PostgreSQL is not used.

In `Dockerfile`:

- keep the multi-stage non-root runtime build;
- update readable image tags and immutable digests together, then rebuild and
  scan every image as described in `container_verification.md`;
- remove `COPY --from=builder /app/html /app/html` for an API-only server;
- replace `/app/html` if the new project has different static assets;
- update `EXPOSE` if the default port changes.

Update or delete `scripts/resetDb.sh` when reusing this foundation. It uses the
configured Compose database and destroys all application data, including the
admin owner. The next Compose start runs migrations and `admin-init` again.
Keep this reset operation limited to disposable development data.

Review the Makefile output name and commands. Keep `bin` and `.env` in
`.gitignore`.

Keep the Compose `read_only`, non-root user, dropped-capability, and
`no-new-privileges` settings unless the replacement application has a reviewed
writable-path requirement. Update `scripts/verify_containers.sh` when service
names, ports, health endpoints, database tables, or container users change.

## Step 10: Replace tests and documentation

Delete tests for removed features. Keep and adapt tests for:

- configuration defaults and overrides;
- HTTP server timeouts;
- request logging and panic recovery;
- `/health`;
- every new route's success and failure cases;
- authentication and authorization when enabled;
- database behavior, preferably with an integration test database.

Replace the project name, endpoint table, environment settings, and startup
instructions in `README.md`. Remove old HabitReserve documents that no longer match
the new application.

Run before committing:

```text
gofmt -w <changed Go files>
go mod tidy
go test ./...
go vet ./...
docker compose config
docker compose up --build
```

Then verify `/health`, the main API routes, database migrations, and Ctrl+C or
Docker Compose shutdown manually.

## Step 11: Review before production

This repository is a starting point, not a complete production policy. Decide
and test the following for the new application:

- trusted proxy and HTTPS behavior;
- CORS and CSRF rules;
- request and login rate limits;
- maximum request sizes and upload limits;
- database backups and migration recovery;
- a tested isolated restore and incident procedure (see
  [`database_backup_and_recovery.md`](database_backup_and_recovery.md));
- secret management;
- metrics, tracing, and alerting;
- token revocation or server-side sessions;
- behavior during forced termination;
- shared live-event infrastructure when running multiple replicas.

## Final checklist

- [ ] New module path and imports are correct.
- [ ] HabitReserve files and routes not needed by the new project are removed.
- [ ] `main.go` creates only the new project's dependencies.
- [ ] New routes, models, stores, and migrations are present.
- [ ] Old migrations were removed only before the new database was created.
- [ ] Configuration and `.env.example` match the new server.
- [ ] Docker, scripts, and static asset paths are updated.
- [ ] Real secrets are not committed.
- [ ] README and documents describe the new product.
- [ ] Formatting, tests, vet, container build, and graceful shutdown pass.
