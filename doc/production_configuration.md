# Production-safe configuration

The public and admin services now stop before opening a network listener when
required security settings are missing. There is no automatic "production
mode": required credentials have no fallback in any environment, so a missing
environment label cannot accidentally enable development secrets.

The Go programs read operating-system environment variables. They do not load
`.env` files. Docker Compose reads the repository `.env` file and passes only
the values declared for each service.

## Required values

Both Go services require `DATABASE_URL`. The public service also requires
`JWT_SECRET`, which must contain at least 32 characters and must not be one of
the documented placeholder values. Use a password manager or secret manager
to generate a random value; `openssl rand -base64 32` is one suitable method.
Keep the JWT secret stable between releases and identical across public-service
replicas, because changing it invalidates public sessions and their CSRF tokens.

Compose constructs the container `DATABASE_URL` from these required values:

- `POSTGRES_USER`
- `POSTGRES_PASSWORD`
- `POSTGRES_DB`

Use a URL-safe value such as random hexadecimal text for `POSTGRES_PASSWORD`,
because the local Compose file places it in a PostgreSQL connection URL.

`TLS_CERTS_DIR` selects the host directory containing `tls.crt` and `tls.key`.
It defaults to the ignored `deploy/nginx/certs` directory. Compose copies only
those two files into a permission-restricted proxy volume through a short-lived
network-disabled helper; the long-running Nginx process remains non-root.
`HABITRESERVE_IMAGE_TAG` labels repository-built images locally and defaults to
`local`; release systems should use an immutable release identifier.
Compose also accepts the former `TIME_BANK_IMAGE_TAG` as a fallback so an
existing deployment can roll forward without an abrupt `.env` migration. New
configuration should use `HABITRESERVE_IMAGE_TAG`.

The checked-in `.env.example` deliberately leaves passwords and signing
secrets blank. Run `python3 scripts/generate_env.py` to create the ignored
`.env` file. Choose local (`1`) or cloud (`2`), then enter the initial owner
email and password. The generator supplies random database and JWT secrets,
creates `.env` with mode `0600`. For an existing `.env`, run
`python3 scripts/generate_env.py --update`; this preserves the database
password and JWT secret while adding or changing owner initialization values.
Keep it private: it contains the initial owner password for future resets.
Direct `go run` commands need an explicit
`DATABASE_URL`; Compose does not use the host-oriented example URL.

## First administrator

Compose starts a short-lived `admin-init` container after the public service is
healthy. On an empty database, it creates one owner and an audit record from
the credentials in `.env`; the long-running admin service does not receive
those credentials. On subsequent starts, existing owners and passwords are
left unchanged. Start the full stack with:

```text
docker compose up -d --build
```

The admin dashboard is then available through
the loopback-only HTTPS gateway at `https://localhost:8444/login`. It uses the
same certificate as the public local site. When Docker runs on another host,
forward local port 8444 through an SSH tunnel to that host's
`127.0.0.1:8444`.

Later recovery uses the separate command:

```text
docker compose run --rm -e ADMIN_BOOTSTRAP_EMAIL -e ADMIN_BOOTSTRAP_PASSWORD admin reset-password
```

For an intentional later password reset, set `ADMIN_BOOTSTRAP_EMAIL` and
`ADMIN_BOOTSTRAP_PASSWORD` in the shell before running the recovery command;
Compose does not automatically reset an existing account. Password reset
revokes the selected administrator's existing sessions and writes an audit
record. Direct admin-service startup still refuses to serve an empty database.

## Destructive-operation interlocks

Two deployment settings default to `false` and accept only the exact values
`true` or `false`. A misspelling stops startup instead of changing behavior
silently.

- `ADMIN_ENABLE_PERMANENT_DELETE` controls owner-initiated, seven-day queued
  deletion and the private admin process's hourly due-deletion worker. The
  owner permission, preview, reason, typed username, password re-authentication,
  CSRF check, and audit write are still required. See the
  [TODO 8.2 dashboard guide](admin_dashboard_scope.md) for the account flow.
- `ACCOUNT_CLEANUP_EXECUTION_ENABLED` controls whether the public process
  starts the hourly deletion runner. The database-managed inactivity policy
  must also be enabled before any account is deleted.

Keep both settings false until backups and restore have been tested. An owner
may edit and preview the stored inactivity policy while execution is locked;
the Policies page reports the deployment lock separately. User-requested
self-deletion is not controlled by these operator switches.

The required local tooling, off-host storage boundary, retention rules,
running-timer settlement, forward-only migration choices, and manual
production recovery checklist are documented in
[`database_backup_and_recovery.md`](database_backup_and_recovery.md). A local
backup command alone is not enough to enable either switch.

## What remains deployment-specific

Repository checks can prove missing values fail closed, but they cannot prove
how a real host protects or rotates secrets. TODO 21 contains the acceptance
checks for provider secret injection, database TLS, bootstrap cleanup, secret
rotation, destructive settings, and future least-privilege database roles.
