# Future improvements and deployment readiness review

Review date: 2026-09-18

Update on 2026-09-25: the P0 application-level rate limiting item was
completed for the current single-public-server architecture. See
`doc/rate_limiting.md`.

Update on 2026-09-26: the repository reverse-proxy work is implemented. The
single Compose topology publishes only Nginx on ports 80/443, keeps the public
Go port private, terminates TLS, supports SSE, and accepts forwarded metadata
only from the fixed trusted Nginx address. See `doc/reverse_proxy.md`. The
real-host acceptance and cookie/PKCE smoke tests remain intentionally open in
TODO 21.

This review evaluates the repository as a portfolio demonstration and as a
small internet deployment. The project is a strong, working full-stack demo,
but it should not currently be described as production-ready SaaS. The
public Go service, PostgreSQL persistence, server-authoritative timers, SSE,
separate admin service, Docker topology, and Windows client are substantial
strengths. The remaining work is mostly production hardening, operations, and
breadth rather than a missing core feature.

## Current verification

The following checks passed during this review:

- `go test ./...`
- `go vet ./...`
- `node --test web/static/js/direct-messages.test.js`
- Desktop Python tests: 5 passed
- `git diff --check`

Docker could not be executed in the review environment because the Docker CLI
was not installed. Run `docker compose config` and a clean `docker compose up
--build` on a machine with Docker before presenting a deployment screenshot or
claiming the container path is verified.

## Requirements before a real deployment

### Runtime and infrastructure

- Go 1.26 for the current build, or pin and test the intended supported Go
  version consistently in `README.md`, Docker, and CI.
- PostgreSQL 16 or a compatible managed PostgreSQL service.
- A domain, HTTPS termination, DNS, and a reverse proxy or load balancer.
- Persistent database storage, automated backups, and a tested restore.
- A secret store or protected deployment environment for `DATABASE_URL`,
  `JWT_SECRET`, admin bootstrap values, and future provider credentials.
- A process supervisor or container platform with restart policy and health
  checks.
- A private path to the admin service, such as an SSH tunnel or VPN. Never
  publish port 8081 or PostgreSQL directly to the internet.

At minimum, set a unique long random `JWT_SECRET`, use the one-shot admin
bootstrap command, configure a production database URL with TLS where
supported, and choose production-safe host/port values. The application now
rejects missing critical values and documented secret placeholders.

## Priority roadmap

### P0 — complete before public internet exposure

1. **Completed 2026-09-25:** application-level rate limiting now covers
   registration, login, desktop authorization/token use, friend search, and
   direct-message operations with progressive login cooldowns.
2. **Completed 2026-09-25:** cookie-authenticated public state changes use a
   signed, session-bound CSRF cookie/header pair, while Bearer-token desktop
   and API requests remain separate. Login and registration require a
   same-origin browser marker. See `csrf.md`.
3. **Implemented 2026-09-26:** the Compose topology uses Nginx as the only
   public entry point, and application code validates the direct peer before
   trusting client IP, scheme, or host forwarding metadata. Real-domain
   acceptance remains TODO 21.
4. **Completed 2026-09-26:** database and JWT fallbacks were removed, owner
   bootstrap became a one-shot audited command, and admin deletion plus
   automatic cleanup use strict fail-closed deployment interlocks.
5. Verify Docker images and Compose with a clean host, pin important image
   versions, run a vulnerability scan, and add a non-root/read-only runtime
   posture where compatible.
6. Establish backups, retention, restore drills, migration rollback/recovery
   procedures, and a documented incident response path before enabling account
   deletion or automatic cleanup.
7. Add CI on every pull request: formatting, tests, vet, JavaScript tests,
   desktop tests, Docker build/config validation, dependency checks, and
   secret scanning.

### P1 — important for a credible production beta

1. Add structured request IDs, JSON logs for APIs, log redaction rules, and
   useful operational metrics: request latency/status, database pool health,
   SSE connections, timer actions, authentication failures, cleanup jobs, and
   announcement publication failures.
2. Add readiness and liveness endpoints separately. `/health` should remain
   cheap; readiness should verify the dependencies needed to serve traffic.
3. Add integration tests against PostgreSQL, including migrations, concurrent
   timer actions, shutdown settlement, account deletion, SSE cleanup, and
   transaction rollback behavior. Unit tests currently provide good coverage
   but cannot prove PostgreSQL behavior or Compose wiring.
4. Finish the admin operational slice: suspension/restore, paginated overview
   and users, jobs with retry state, policy dry runs, deletion grace periods,
   and the read-only audit viewer. The current admin document correctly notes
   that immediate deletion is intentionally limited and disabled by default.
5. Add browser end-to-end tests for guest and signed-in flows, authorization,
   responsive layout, keyboard navigation, expired sessions, escaped content,
   SSE reconnects, and desktop browser-login handoff.
6. Add email or another verified recovery channel before advertising forgot
   password, account recovery, or security notifications.
7. Add a privacy/data-retention policy, export/delete behavior, terms/contact
   information, and an explicit explanation of what presence, messages, and
   activity data are retained.
8. Pin frontend cache versions consistently and add a release/version process
   shared by server, web assets, desktop executable, and installer.

### P2 — portfolio polish and scale preparation

1. Move the public/admin services to least-privilege database roles or
   separate schemas where practical.
2. Add object storage/CDN for profile images with the validation and cleanup
   design already listed in `TODO.md`.
3. Replace in-process SSE fan-out with PostgreSQL notifications or a shared
   broker before running multiple public replicas.
4. Add graceful draining and connection-aware deployment behavior for rolling
   releases.
5. Add a release pipeline that signs desktop binaries and installers, publishes
   checksums, and provides update metadata only after the update design is
   complete.
6. Complete the desktop TODO items for deployment-configured server URLs,
   explicit account selection, displayed user name, installer polish, and
   automatic updates.
7. Consider splitting the desktop client into its own repository only when it
   develops an independent release cadence; keeping it here is reasonable for
   the current portfolio scope.

## Specific findings from this review

- The architecture is clear: public and admin entry points are separated,
  migrations are forward-only and embedded, and the timer state is kept
  server-authoritative.
- The admin service has meaningful security controls already: separate
  sessions, CSRF checks, roles, audit records, re-authentication for deletion,
  private Compose binding, and a disabled-by-default permanent-delete switch.
- The Docker topology is thoughtfully started, but it is not operationally
  complete until backups, restore, TLS/reverse proxy, secret handling, and
  CI/build verification are demonstrated.
- Public authentication now has password/token tests, application-level rate
  limiting, CSRF enforcement, and fail-closed production secret validation;
  verified recovery procedures remain a deployment gap.
- The test suite is stronger than a typical demo, especially around handlers,
  timers, SSE, admin authorization, and direct messages. PostgreSQL integration
  and browser end-to-end coverage are the largest testing gaps.
- The README currently calls the server “production-ready” and says Go 1.24+,
  while the module and Dockerfile target Go 1.26. Update that wording/version
  before publishing the repository.
- **Completed 2026-09-26:** the desktop server URL is deployment-controlled,
  defaults to the local HTTPS proxy for source development, and uses normal
  certificate verification with an explicit private-CA override when needed.

## Portfolio grade

### Overall: 7.0 / 10 as a backend/cloud portfolio demo

This is a realistic grade for the current repository, not a production
certification.

| Area | Grade | Reason |
| --- | ---: | --- |
| Go backend design | 8.0/10 | Clear package boundaries, transactions, migrations, graceful shutdown, and useful domain behavior. |
| Authentication/security | 7.0/10 | Good token/session/admin, CSRF, rate-limit, and fail-closed configuration foundations; recovery and real-host verification remain. |
| Database and correctness | 7.5/10 | Strong timer invariants and migration structure; needs PostgreSQL integration/concurrency testing and operational backup proof. |
| Cloud/deployment readiness | 5.5/10 | Docker topology is promising, but no verified CI, TLS/reverse proxy, backup/restore, observability, or cloud deployment evidence yet. |
| Testing | 7.5/10 | Broad unit/handler coverage and desktop/JavaScript tests; browser, integration, and security automation are missing. |
| Frontend/product execution | 7.5/10 | Coherent vanilla UI, admin boundary, SSE features, and Windows companion app. |
| Documentation | 7.0/10 | Strong feature/security notes; deployment runbook, supported-version consistency, and operations evidence should improve. |

For a junior-to-mid backend candidate, this is a strong portfolio project and
should demonstrate more than a CRUD tutorial. For a cloud/SRE-focused role,
the grade is lower because the repository does not yet prove continuous
delivery, monitoring, backups, restore, incident handling, or a live hosted
deployment. Completing the P0 list and showing one reproducible cloud deploy
with dashboards and a restore drill would reasonably move the project toward
8.0–8.5/10.

## Recommended portfolio presentation

Present it as:

> A Go/PostgreSQL HabitReserve platform with server-authoritative timers, SSE
> live updates, separate private admin control plane, Docker deployment
> topology, and a Windows Qt companion client.

Include a short architecture diagram, a clean local Docker walkthrough, test
output, threat-model decisions, a backup/restore demonstration, and a link to
the CI pipeline. Be explicit that the remaining roadmap is production
hardening rather than implying that the current Compose setup is already a
fully operated public service.
