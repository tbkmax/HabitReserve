# Admin and operations structure

This document describes the production structure for admin controls. The first
dashboard slice is implemented: a separate service, administrator sessions,
role-aware navigation, user lookup and details, deletion impact preview, and
guarded permanent account deletion. Overview, announcements, policies, a
read-only jobs view, and the audit-log viewer are connected. Suspension and a
seven-day admin deletion grace period are implemented. Job retry controls and
integrity reports remain planned. See the
[short TODO 8.2 summary](admin_dashboard_scope.md) for implemented dashboard
behavior and [`admin_dashboard_read_only.md`](admin_dashboard_read_only.md) for
read API and metric definitions.

## For Testing

use 
```bash
ssh -N -L 8444:127.0.0.1:8444 username@serverIp
```

## Simple deployment

A small deployment does not need a second machine. One VPS can run several
Docker containers:

```text
Internet -> reverse proxy -> public HabitReserve app

Administrator -> SSH tunnel -> loopback HTTPS admin proxy -> private admin service

Public app ---------+
                     +-> PostgreSQL on the private Docker network
Admin service ------+
```

The public app is the only service exposed to normal internet traffic. The
admin service is a separate process/container, but it may run on the same VPS.
PostgreSQL must not publish a port to the public internet.

The admin service can be moved to a second machine later if the application
needs stronger isolation. That is an upgrade path, not a requirement for the
first deployment.

## Why the admin service is separate

The admin service may reuse the Go data types and database code, but it should
have its own entry point, routes, login policy, and database permissions. This
reduces the chance that a public routing mistake exposes an admin operation.

A hidden `/admin` URL is not security. The initial, locally testable access
path uses an SSH tunnel to the loopback-only HTTPS admin gateway on port 8444.
A managed VPN can be evaluated later as an optional production integration.
Neither admin port should be published directly to the internet.

The admin browser origin uses HTTPS through a separate Nginx container at
`https://localhost:8444/login`. It reuses the public proxy's local certificate
and TLS volume but joins only the admin access network. The Go service trusts
forwarded HTTPS metadata only from that proxy's fixed address. It rejects
non-HTTPS requests before sign-in and sets `Secure`, HTTP-only, SameSite Strict
session cookies. The legacy direct `http://localhost:8081` path requires the
explicit `ADMIN_ALLOW_INSECURE_LOCAL_HTTP=true` exception. That exception
accepts only a loopback browser host (`localhost`, `127.0.0.1`, or `[::1]`), and
its cookie cannot have `Secure`. Leave the exception false for normal local
HTTPS access. `/health` remains usable over HTTP for private container health
checks.
Plain HTTP sent to port 8444 redirects to the HTTPS URL; use
`https://localhost:8444/login` directly for sign-in.

`ADMIN_SESSION_TTL` defaults to 30 minutes and must be between 5 and 60
minutes. Invalid values stop admin startup rather than silently reverting to
the default.

## Capability matrix

The route wrapper, `/api/session` permission map, and dashboard navigation use
the capability names below. The server checks capabilities on every protected
route; the browser uses them only to present available controls. Unknown roles
and capabilities are denied.

| Capability | Protected routes | Support | Moderator | Owner |
| --- | --- | :---: | :---: | :---: |
| `session.read`, `session.logout` | GET, DELETE `/api/session` | ✓ | ✓ | ✓ |
| `overview.read` | `/overview`, GET `/api/overview` | ✓ | ✓ | ✓ |
| `users.read`, `users.detail.read` | `/users`, GET `/api/users`, GET `/api/users/{id}` | ✓ | ✓ | ✓ |
| `users.deletion_preview.read`, `users.delete` | GET `/api/users/{id}/deletion-preview`, DELETE `/api/users/{id}` |  |  | ✓ |
| `users.suspend`, `users.restore` | POST `/api/users/{id}/suspend`, POST `/api/users/{id}/restore` |  | ✓ | ✓ |
| `announcements.read` | `/announcements`, GET `/api/announcements` | ✓ | ✓ | ✓ |
| `announcements.manage` | POST `/api/announcements`, POST `/api/announcements/{id}/publish`, DELETE `/api/announcements/{id}` |  | ✓ | ✓ |
| `policy.read`, `cleanup.preview.read` | `/policies`, GET `/api/account-cleanup/policy`, GET `/api/account-cleanup/preview` | ✓ | ✓ | ✓ |
| `policy.manage` | PUT `/api/account-cleanup/policy` |  |  | ✓ |
| `whitelist.read` | GET `/api/account-cleanup/whitelist` | ✓ | ✓ | ✓ |
| `whitelist.manage` | POST `/api/account-cleanup/whitelist`, DELETE `/api/account-cleanup/whitelist/{id}` |  |  | ✓ |
| `jobs.read`, `audit.read` | `/jobs`, `/audit`, GET `/api/jobs`, GET `/api/audit` | ✓ | ✓ | ✓ |

Restoring a deletion-pending account requires owner permission even though
moderators can restore an ordinary suspension. Future `jobs.retry`,
`jobs.cancel`, `integrity.read`, and `integrity.run` are named but grant no
access until their feature contracts and routes are implemented.

## Audit policy

Audit sign-in success and failure, rate-limited sign-in attempts, logout,
permission and CSRF denials, user-list and detail reads, deletion previews,
audit-log reads, deletion re-authentication, failed deletion attempts, and all
successful admin mutations. Ordinary dashboard overview, job, policy,
whitelist, and announcement reads do not create audit records. A successful
sign-in and its session insert share a transaction; an audit failure prevents
the session from being issued. Logout and session revocation also share a
transaction. Sensitive reads fail closed if their audit write fails. Each
successful mutation and its audit event commit together in the store. Failed
sign-in and denied-attempt audit writes are best effort; their failures are
logged without granting access. Audit rows contain IDs, labels, results,
reasons, and request IDs, never passwords, session/CSRF tokens, or message
bodies.

## What belongs in the dashboard

The dashboard manages application data and policies:

- View aggregate user and completed HabitReserve statistics.
- Search for a user and inspect their account status.
- Grant or revoke an individual user's self-deletion option, with an audited reason.
- Suspend and restore accounts.
- Request account deletion with a grace period.
- Create, preview, schedule, publish, expire, or cancel system announcements.
- Configure safe product policies, such as the inactive-account warning and
  deletion periods.
- View admin action history and failed background jobs.

Large lists must be paginated, and totals should be calculated with database
aggregate queries. Running timer intervals are not included in completed-time
totals until they are settled, matching the existing ranking rules.

## What stays outside the dashboard

Infrastructure and secrets remain in deployment configuration:

- JWT or session secrets
- Database addresses and passwords
- TLS certificates and public domain routing
- Admin network exposure
- Cloud credentials
- Backup storage and retention
- Docker resources and network configuration

These values belong in environment variables and reviewed deployment
configuration. A cloud secret manager may be added later, but is not required
for local development or the initial implementation. Secrets must not be
stored in a general application-settings table.

## Minimum security requirements

Admin accounts are separate privileged identities. They must be created or
promoted through an out-of-band operator command, never through public account
registration or ordinary user settings.

Before production use, the admin service should have:

- Explicit roles and permissions, denied by default.
- Password-based sign-in, short-lived admin sessions, and password
  re-authentication for dangerous actions.
- Secure HTTP-only cookies, CSRF protection, and login rate limits.
- Re-authentication for destructive or site-wide actions.
- An append-only audit record containing the administrator, action, target,
  time, result, request ID, and reason.

Audit records must not contain passwords, session tokens, or unnecessary
private message contents.

## Safe deletion and policy changes

Suspension should normally be used before permanent deletion. A deletion
request should show what will be affected, require a reason and typed
confirmation, and use a grace period. Final cleanup should run as an
idempotent background job so it can safely retry and keep related database rows
and uploaded files consistent.

Inactive-account deletion also runs as a background job. Users should receive
a warning before deletion. The dashboard must show how many accounts a policy
change would affect and provide a dry-run report before activation. Admin
accounts, legal holds, and recently active sessions must be protected.

Backups and restore procedures must be tested before permanent deletion or
the automatic-deletion execution interlock is enabled.
The concrete backup, retention, isolated-restore drill, migration recovery,
and production incident checklist are in
[`database_backup_and_recovery.md`](database_backup_and_recovery.md). A whole
database restore is disaster recovery, not a safe per-user undelete.

Admin deletion is disabled unless `ADMIN_ENABLE_PERMANENT_DELETE=true`. An
owner must load the current impact preview, supply a reason, type the exact
username, re-enter the administrator password, and submit a valid CSRF token.
The request immediately suspends access and sets a seven-day due date in the
same transaction as its audit event. The private admin service runs the due
deletion job at startup and hourly while the deployment flag is on. Restore
cancels a pending request. Due database deletion and its audit event are
atomic. Accounts with avatar or banner object keys remain queued and create a
failed job until object-storage cleanup is implemented; the worker does not
orphan external objects. Demo accounts are protected.

## Local access

After generating the local TLS certificate described in
[`reverse_proxy.md`](reverse_proxy.md), `docker compose up --build proxy` exposes
the public app through Nginx on ports 80 and 443. The admin service binds to
host loopback on port 8081 for health and explicit direct access, while the
separate admin HTTPS proxy binds only to `127.0.0.1:8444`. The public Go port
8080 and PostgreSQL remain inside their Compose networks. The admin container
joins the private database network and a separate admin access bridge; the
admin proxy joins only the latter. Run `python3 scripts/generate_env.py` before
the first start to enter an initial owner email and password. `docker compose up -d --build`
starts a short-lived `admin-init` container that creates the owner
only when the database has no administrators. Those credentials are not passed
to the long-running admin container. An operator can deliberately apply a new
password with `docker compose run --rm -e ADMIN_BOOTSTRAP_EMAIL -e ADMIN_BOOTSTRAP_PASSWORD admin reset-password`; this
revokes that administrator's existing sessions and appends an audit event.
Open `https://localhost:8444/login`. Trust the local development CA or accept the
browser's certificate warning as described in the reverse proxy guide.
If submitting the form produces a `/login?email=...&password=...` URL, the
login JavaScript did not load. Rotate that administrator password with the
one-shot `reset-password` command below, then redeploy an admin image that
serves its Alpine assets. Do not retry the exposed password or share the URL.

Immediate administrator deletion additionally requires the deployment flag
`ADMIN_ENABLE_PERMANENT_DELETE=true`. Automatic inactivity deletion has a
separate deployment interlock, `ACCOUNT_CLEANUP_EXECUTION_ENABLED=true`, in
addition to the stored dashboard policy. Both flags default to false and use
strict boolean parsing.

For a remote single-host deployment, do not open ports 8081 or 8444 in the
firewall. Reach the HTTPS gateway through an SSH tunnel, forwarding local
port 8444 to `127.0.0.1:8444` on the host. TLS termination, secrets, backups, and database
credentials remain deployment concerns outside the dashboard.

## System announcements

Announcements are durable PostgreSQL records, not SSE-only messages. Each
announcement has a lifecycle such as draft, scheduled, published, expired, or
cancelled. The dashboard shows the audience and a rendered preview before a
site-wide publish.

The Announcements workspace is connected to this store. Moderators and owners
may save and later publish drafts, schedule delivery, publish immediately after typing
`PUBLISH TO ALL`, set an optional expiry, and cancel a record. Support users
have read-only access. Every create, schedule, publish, and cancel operation is
CSRF-protected and written to the admin audit table.

The public application presents announcements in a dedicated Updates archive,
not as a friend or direct-message conversation. SSE may later tell connected
browsers that an announcement changed, but browsers must then reload the
authoritative record from the server. Announcement content
must be safely escaped when displayed.

## Failure and incident expectations

Account-cleanup runs now have durable status records visible in the Jobs view.
Failures also appear in server logs; retry and cancellation controls are not
implemented. Repeated admin login failures are audited and can be filtered in
the Audit view, but are not yet summarized on Overview. External alert delivery
may be added later as an optional production integration. If an admin account
may be compromised, operators
should be able to disable it, revoke its sessions, review the audit trail, and
rotate affected secrets from outside the dashboard.

## Optional external services

The initial admin system must work and be testable with only the local Docker
environment. Hosted MFA or SSO, a managed VPN, a cloud secret manager, and
external alert delivery are optional production-hardening integrations. They
are grouped into one deferred task in `TODO.md` and do not block the local
implementation.
