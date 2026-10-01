# HabitReserve

A server-authoritative work/play time tracker that helps people build
better habits by earning leisure time through focused work. The repository also
remains structured as a reusable, production-oriented Go server template.

---

## 🚀 Quick Start

### Prerequisites

- [Go](https://go.dev/dl/) `1.24+` installed
- *(Optional)* [Docker](https://www.docker.com/) & [Docker Compose](https://docs.docker.com/compose/)

### 1. Clone & Run Locally

```bash
# Clone the repository
git clone https://github.com/tbkmax/go_server_template.git
cd go_server_template

# Create .env file if not exist
make setup

# Run the server directly
make run
```

Or using standard Go toolchain:

```bash
go run ./cmd/server
```

The server will start at **`http://localhost:8080`**.

### Windows HabitReserve

The focused Windows desktop timer lives in `desktop/`. It signs in through the
browser, controls the same server-authoritative timer as the website, and
includes the configurable always-on-top overlay. See
[`doc/habitreserve_desktop.md`](doc/habitreserve_desktop.md) for behavior and
[`doc/desktop_build_and_release.md`](doc/desktop_build_and_release.md) for the
local build, production CD, and cleanup runbook.

### Frontend layout

The browser UI follows a small production-oriented structure without requiring a frontend framework:

```text
web/
├── pages/          # Server-rendered HTML page bodies
├── static/
    ├── css/        # Shared and page-specific styles
    └── js/         # Shared and page-specific browser code
└── admin/          # Private admin pages and assets (served by cmd/admin only)
```

Application navigation is injected by the Go server from one shared definition. Only `/static/` is publicly exposed; source pages and design documentation are not served directly.

### Compatibility identifiers

HabitReserve keeps the existing `/api/time-bank` contract, `time_bank_*`
database objects, `timebank_*` cookies, browser storage keys, and timestamped
`timebank-*` backup-set format. These are stable protocol and persistence
identifiers, not the visible product name. Keeping them prevents the rename
from invalidating sessions, local guest data, clients, applied migrations, or
existing backups.

### 2. Run Tests

```bash
make test
# or: go test -v ./...
```

### 3. Build & Run Binary

```bash
# Compile binary to bin/server
make build

# Execute binary
make exe
```

---

## 🌐 Endpoints

| Method | Endpoint | Description | Sample Response |
| :--- | :--- | :--- | :--- |
| `GET` | `/` | HabitReserve dashboard | `index.html` |
| `GET` | `/charts` | HabitReserve charts view | `charts.html` |
| `GET` | `/updates` | Durable, read-only product and service notices | `announcements.html` |
| `GET` | `/health` | Health check endpoint | `OK` (Status 200) |

---

## ⚙️ Configuration

The application is configured using environment variables. Operational
settings have local defaults, but database credentials and signing secrets do
not. Missing security-critical values stop startup in every environment.

| Variable | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `PORT` | `string` | `8080` | Port the HTTP server listens on |
| `HOST` | `string` | `""` *(all interfaces)* | Host IP address to bind to |
| `READ_TIMEOUT` | `duration` | `10s` | Maximum duration for reading request |
| `WRITE_TIMEOUT` | `duration` | `10s` | Maximum duration for writing response |
| `IDLE_TIMEOUT` | `duration` | `120s` | Maximum time to wait for next request on keep-alive |
| `SHUTDOWN_TIMEOUT` | `duration` | `10s` | Grace period for completing active requests on exit |
| `DATABASE_URL` | `PostgreSQL URL` | required | PostgreSQL connection used by either Go service |
| `JWT_SECRET` | `string` | required by public service | Random public token/CSRF signing secret of at least 32 characters |
| `PUBLIC_HOST` | `string` | `localhost` | Exact hostname accepted by the Compose Nginx proxy |
| `TRUSTED_PROXY_CIDRS` | `CIDR list` | empty | Direct peers allowed to supply forwarding metadata; Compose sets the fixed Nginx address internally |
| `RATE_LIMIT_MAX_ENTRIES` | `integer` | `50000` | Maximum in-memory abuse-protection keys before new keys fail closed |
| `ADMIN_ENABLE_PERMANENT_DELETE` | `boolean` | `false` | Deployment interlock for immediate private-dashboard deletion |
| `ACCOUNT_CLEANUP_EXECUTION_ENABLED` | `boolean` | `false` | Deployment interlock for the hourly inactive-account deletion runner |

Registration, login, desktop authorization/token exchange, friend search, and
direct-message operations have separate production-oriented request limits.
Their `RATE_LIMIT_*` count, window, burst, and progressive-login-cooldown
settings are listed in `.env.example`. See
[`doc/rate_limiting.md`](doc/rate_limiting.md) for behavior, tuning, and the
trusted-proxy client identity policy.

Cookie-authenticated browser writes use a signed, session-bound CSRF token;
Bearer-token desktop/API requests remain separate. The public browser UI is
same-origin only. See [`doc/csrf.md`](doc/csrf.md) for the route and cookie
policy.

### Example: Running with Custom Environment

Set `DATABASE_URL` and `JWT_SECRET` in the shell or process supervisor, then
run `go run ./cmd/server`. See
[`doc/production_configuration.md`](doc/production_configuration.md) for the
complete fail-closed configuration and administrator-bootstrap procedure.

---

## 🐳 Docker & Containerization

### Build the public image

```bash
# Build the public Docker image
docker build --target public -t habitreserve-public .
```

The standalone public image does not terminate TLS. Use the Compose topology
below for normal local or production-style operation so requests pass through
the trusted Nginx boundary.

### Run with Docker Compose (includes PostgreSQL)

```bash
# Copy the template, then fill POSTGRES_PASSWORD and JWT_SECRET.
cp .env.example .env

# Create a development-only localhost certificate once
go run ./scripts/generate_dev_tls.go

# Start PostgreSQL, the public app, and Nginx
docker compose up -d proxy

# On the first database only, export ADMIN_BOOTSTRAP_EMAIL and
# ADMIN_BOOTSTRAP_PASSWORD in this shell, then create the owner once.
docker compose run --rm -e ADMIN_BOOTSTRAP_EMAIL -e ADMIN_BOOTSTRAP_PASSWORD admin bootstrap-owner

# Start the private admin service after an owner exists
docker compose up -d admin

# View application logs
docker compose logs -f app

# Stop containers
docker compose down
```

On a Linux host that has Docker but not Go, generate the same development-only
certificate through the pinned helper image:

```bash
docker compose --profile tools build certgen
docker compose --profile tools run --rm --no-deps --user "$(id -u):$(id -g)" certgen -out /output
```

The public app is available through Nginx at `https://localhost`; port 80
redirects to HTTPS. The generated development CA must be accepted or trusted
locally. The Go application's port 8080 is not published. The separate
admin service is bound only to `127.0.0.1` at `http://localhost:8081`;
PostgreSQL has no published host port. Owner creation is a one-shot command;
the bootstrap password is not passed to the long-running admin container.
The four long-running containers use read-only root filesystems, explicit
non-root identities, dropped capabilities, and `no-new-privileges`. A
network-disabled one-shot helper prepares the TLS key for unprivileged Nginx.

Before a release, run `make container-verify` on a clean Linux Docker host.
It performs an isolated build, startup and persistence test, validates the
runtime restrictions, and scans every Compose image. See
[`doc/container_verification.md`](doc/container_verification.md) for the scan
policy, image pins, generated evidence, and safe cleanup boundary.

For a real deployment, set `PUBLIC_HOST` and replace the ignored files under
`deploy/nginx/certs/` with the real certificate and private key. See
[`doc/reverse_proxy.md`](doc/reverse_proxy.md) for the trust boundary, TLS,
SSE, and real-domain verification procedure.

Permanent admin deletion is locked by default. After verifying a database
backup and restore, an operator may explicitly set
`ADMIN_ENABLE_PERMANENT_DELETE=true`. The dashboard requires an owner role,
an impact preview, a reason, the exact username, password re-authentication,
and CSRF validation.

Use `make database-backup`, `make database-backup-status`, and
`make database-restore-drill BACKUP_SET=...` for the repository's safe local
backup and isolated-restore workflow. A local archive is not sufficient for
production: it must be copied to encrypted off-host storage and restored in a
real-host drill before either destructive-operation flag is enabled. See
[`doc/database_backup_and_recovery.md`](doc/database_backup_and_recovery.md)
for retention, running-timer handling, migration recovery, and the manual
production incident checklist.

Bootstrap credentials create an owner only on the first startup and never
silently replace its password. To explicitly reset that owner's password,
set `ADMIN_BOOTSTRAP_EMAIL` and a new unique `ADMIN_BOOTSTRAP_PASSWORD` in the
current shell, then run:

```bash
docker compose run --rm -e ADMIN_BOOTSTRAP_EMAIL -e ADMIN_BOOTSTRAP_PASSWORD admin reset-password
```

The one-shot command revokes existing sessions and records the recovery action
in the audit table.

---

## 🛠️ Makefile Commands

| Command | Action |
| :--- | :--- |
| `make run` | Runs the server locally with `go run` |
| `make run-admin` | Runs the private admin service locally |
| `make test` | Executes all unit tests across all packages |
| `make build` | Builds the public and admin binaries |
| `make exe` | Executes the built binary in `bin/server` |
| `make setup` | Copies `.env.example` to `.env` if not present |
| `make dev-cert` | Generates the ignored localhost development CA and TLS certificate |
| `make container-verify` | Runs the isolated clean-host Compose, hardening, persistence, and image-scan checks on Linux |
| `make container-scan` | Builds/pulls and vulnerability-scans every Compose image on Linux |
| `make database-backup DATABASE_BACKUP_DIR=...` | Creates and verifies a PostgreSQL backup set outside the database volume |
| `make database-backup-status DATABASE_BACKUP_DIR=...` | Checks the newest local backup checksum and age |
| `make database-backup-prune DATABASE_BACKUP_DIR=...` | Shows a safe retention dry run; applying deletion requires an explicit script flag |
| `make database-restore-drill BACKUP_SET=...` | Restores into an isolated tmpfs database and runs integrity/application checks |
| `make database-restore-drill-status` | Checks the newest local drill evidence and warns when it is stale |
| `make database-recovery-test` | Runs the complete isolated backup/restore integration test on Linux Docker |
| `make desktop-build` | Tests and builds the Windows development executable |
| `make desktop-dev-setup VM_SSH=user@vm` | Copies/trusts the VM development CA and builds the Windows client |
| `make desktop-dev-tools` | Shows the exact SSH and SCP programs the CA setup will use |
| `make desktop-dev-ca VM_SSH=user@vm` | Copies and verifies only the VM's public development CA on Windows |
| `make desktop-dev-ca-trust VM_SSH=user@vm` | Copies the development CA and trusts it for the current Windows user |
| `make desktop-dev-ca-untrust` | Removes that development CA from the current user's Trusted Root store |
| `make desktop-release SERVER_URL=https://domain VERSION=x.y.z SIGNING_CERT_THUMBPRINT=...` | Builds, signs, and hashes the production Windows executable and installer |
| `make desktop-release-unsigned SERVER_URL=https://domain VERSION=x.y.z` | Builds an explicitly unpublished, unsigned installation-test release |

The desktop CA-copy and build targets run on Windows. The production target
requires Inno Setup 6, Windows SDK SignTool, a code-signing certificate, and a
publicly trusted HTTPS domain. It never copies or packages the server's TLS
private key. See
[`doc/desktop_build_and_release.md`](doc/desktop_build_and_release.md) for the
exact development, production CD, and cleanup procedures.

---

## 📄 License

This project is open source and available under the [MIT License](LICENSE).
