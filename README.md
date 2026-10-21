<p align="center">
  <img src="doc/assets/habitreserve-banner.png" alt="HabitReserve — turn focused work into reserved free time" width="100%">
</p>

<p align="center">
  <strong>Turn focused work into time you can spend guilt-free.</strong>
</p>

<p align="center">
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.26"></a>
  <a href="https://www.postgresql.org/"><img src="https://img.shields.io/badge/PostgreSQL-16+-4169E1?style=flat-square&logo=postgresql&logoColor=white" alt="PostgreSQL"></a>
  <img src="https://img.shields.io/badge/desktop-Windows-0078D4?style=flat-square&logo=windows11&logoColor=white" alt="Windows desktop client">
</p>

HabitReserve is a work/play timer that lets focused sessions earn leisure time. The browser app and Windows client share one server-authoritative balance, while guests can start immediately with local-only data.

The public site's `/download` page links directly to the [HabitReserve Clients GitHub Releases](https://github.com/tbkmax/HabitReserve_Clients/releases) for Windows installers. Installer files and desktop update checks do not pass through the Go server.

## Highlights

- **Earn and spend time** with an atomic, server-authoritative timer.
- **Use it anywhere** through the responsive web app or Windows desktop client.
- **Stay in sync** with live timer, presence, ranking, and messaging events.
- **See your progress** through charts, streaks, rankings, and session history.
- **Run it safely** with PostgreSQL migrations, a private admin service, TLS proxying, rate limits, CSRF protection, backups, and graceful shutdown.
- **Reuse the foundation** as a production-oriented Go server template.

## Preview

### Web app

<p align="center">
  <img src="doc/assets/web1.png" alt="HabitReserve web timer dashboard" width="49%">
  <img src="doc/assets/web2.png" alt="HabitReserve web balance history and analytics" width="49%">
</p>

### Windows desktop client

<p align="center">
  <img src="doc/assets/desktop1.png" alt="HabitReserve Windows desktop client with the optional always-on-top timer" width="100%">
</p>

## Quick start

For a one-time Oracle Always Free deployment from an existing server release,
see the [Oracle bootstrap guide](doc/oracle_bootstrap.md). It includes manual
GitHub Actions, Terraform validation/planning, private GHCR access through OCI
Vault, and a tunnel-only first deployment without a public domain.

### Docker Compose

You need [Docker](https://docs.docker.com/get-docker/) with Compose, Python 3 for the configuration generator, and [Go 1.26+](https://go.dev/dl/) for the one-time local TLS certificate.

```bash
git clone https://github.com/tbkmax/go_server_template.git
cd go_server_template
python3 scripts/generate_env.py
```

Choose `1` for local or `2` for cloud. Local mode asks only for the initial admin email, generates and displays an admin password, and enables automatic owner creation. Cloud mode disables automatic owner creation and leaves bootstrap credentials blank; set the public hostname and WebAuthn origin in `.env` before deployment. The script also generates the database password, JWT secret, and Grafana admin password. If you already have a `.env`, use `python3 scripts/generate_env.py --update` instead; it preserves existing secrets, including the local admin password.

For local development, run:

```bash
go run ./scripts/generate_dev_tls.go
docker compose up --build -d
```

For a tagged server release, GitHub Actions publishes the six project images
to GHCR and a checksummed archive of the complete Compose image set for Linux
transfer. See the [server release and transfer guide](doc/server_release.md).

Open **https://localhost** and **https://localhost:8444/login**. In local mode, Compose initializes the admin owner on a fresh database before starting the admin service. The generated certificate is development-only, so your browser may ask you to trust it. For cloud deployment, provide a real TLS certificate and key in `TLS_CERTS_DIR` and run `bootstrap-owner` once before starting the admin service; see [production configuration](doc/production_configuration.md) and [reverse proxy setup](doc/reverse_proxy.md). The admin gateway remains bound to host loopback.

The same Compose command also starts monitoring. Open **http://localhost:3000** for the Grafana operations dashboard and **http://localhost:8025** for the local alert inbox. Both bind to the Docker host's loopback interface by default. If Docker runs inside a VirtualBox NAT guest, follow the [VirtualBox access steps](doc/monitoring.md#virtualbox-nat-access). The inbox is for testing only; configure a real external alert receiver before deployment. See [monitoring setup and alerts](doc/monitoring.md).

For repeated registration or login tests on an isolated `https://localhost` deployment, set `LOCAL_DEV_DISABLE_RATE_LIMITS=true` in `.env` and recreate the public service with `docker compose up -d --no-deps app`. This also removes the three-live-pending-registration cap while enabled. The setting defaults to false and is rejected for a non-local passkey origin. Compose binds the public proxy to all host interfaces by default, so restrict access to the development host before enabling this override.

For a development reset, run `bash scripts/resetDb.sh` and confirm with `RESET`, then run `docker compose up -d --build`. This clears the configured Compose database, including public users and admin accounts; the next start recreates the schema and initial owner from `.env`.

### Local Go development

Start PostgreSQL, export `DATABASE_URL` and `JWT_SECRET` in your shell, then:

```bash
go run ./cmd/server
```

The public service listens on **http://localhost:8080** by default. The Go application reads environment variables directly; it does not load `.env` itself.
Passkey setup and recovery require the HTTPS proxy at `https://localhost` (or the configured production origin).

New account creation requires a username, password, passkey, and saved one-time recovery codes. Browser sign-in offers password or passkey using the account username; the Windows client continues to use browser/PKCE sign-in. `PASSKEY_SIGNUP_REQUIRED` defaults to `true`, closing the old direct email signup and email login paths. An explicit `false` override restores those paths for rollback. Passkeys require the configured HTTPS origin. See [account recovery](doc/account_recovery.md) and [reverse proxy setup](doc/reverse_proxy.md).

## Project layout

```text
cmd/server     Public Go service and web app
cmd/admin      Private admin service
internal       Domain, HTTP, auth, database, and lifecycle packages
web            Framework-free HTML, CSS, and JavaScript
doc            Architecture, feature contracts, and runbooks
```

Explore the interactive [architecture map](doc/project_architecture.html) for the full request flow and package boundaries.

## Development

```bash
make test       # Go and browser tests
make build      # Build public and admin binaries
go vet ./...    # Go static checks
```

For the Windows client, use the separate
[HabitReserve Clients repository](https://github.com/tbkmax/HabitReserve_Clients):

```powershell
cd ../../HabitReserve_Clients
python -m pytest
```

Signed-in browser and desktop timers use `GET/POST /api/time-bank/v2` and
`GET /api/time-bank/v2/events`. The V2 API returns one stored millisecond
boundary for reads, actions, and live events; older `/api/time-bank` clients
remain supported during migration.

## Documentation

| Topic | Guide |
| --- | --- |
| Architecture and backend boundaries | [Architecture map](doc/project_architecture.html) · [Backend guide](doc/backend.md) |
| HabitReserve timer and synchronization | [Timer contract](doc/habitreserve_sync.md) |
| Windows desktop app | [Desktop behavior](doc/habitreserve_desktop.md) · [Build and release](doc/desktop_build_and_release.md) |
| Configuration and deployment | [Production configuration](doc/production_configuration.md) · [Reverse proxy and TLS](doc/reverse_proxy.md) · [Server releases](doc/server_release.md) |
| Security | [CSRF](doc/csrf.md) · [Rate limiting](doc/rate_limiting.md) · [Admin operations](doc/admin_operations.md) |
| Data safety | [Backup and recovery](doc/database_backup_and_recovery.md) · [Account deletion](doc/account_deletion.md) |
| Reusing the Go foundation | [Server template guide](doc/reuse_as_server_template.md) |

Feature-specific contracts and operational runbooks live in [`doc/`](doc/). Treat this repository's code, `go.mod`, and `.env.example` as the server source of truth. The Windows client lives in the separate [HabitReserve Clients repository](https://github.com/tbkmax/HabitReserve_Clients), whose `pyproject.toml` and source code are authoritative for desktop releases.
