# `internal/config` changelog

### Added

#### 2026-10-15 - Added a private metrics address

- Both services now load `METRICS_ADDR`, defaulting to loopback ports 9090 (public) and 9091 (admin) for direct Go runs.
- Compose sets the address on the container's private bridge for Prometheus scrapes. No public or admin browser route exposes metrics.

#### Migration and upgrade notes

Existing direct Go runs keep a loopback-only metrics listener. Compose deployments must keep port 9090 unpublished.

### Added

#### 2026-10-14 - Added a localhost rate-limit override

- Public configuration accepts `LOCAL_DEV_DISABLE_RATE_LIMITS=true` only for the localhost passkey RP ID and HTTPS origin; it defaults to false. Admin configuration is unchanged.

#### Migration and upgrade notes

No database migration is required. Restart the public service to apply the setting.

### Changed

#### 2026-10-14 - Made passkey enrollment the default

- `PASSKEY_SIGNUP_REQUIRED` now defaults to `true`, matching the Compose and example environment defaults. Existing explicit overrides still apply.

#### Migration and upgrade notes

Remove any `PASSKEY_SIGNUP_REQUIRED=false` override to require passkeys for new accounts. No database migration is required.

### Added

#### 2026-10-14 - Added package configuration documentation

- Added `internal/config/doc` with architecture, workflow diagrams, and an
  implementation-ready backlog, using the format in [`templates/doc`](../../../templates/doc).
- Documented the current public and admin loading paths, defaults, validation,
  deployment boundaries, and configuration consumers. No runtime behavior changed.

#### Migration and upgrade notes

No operator action or database migration is required for this documentation-only
change.

### Fixed

#### 2026-10-14 - Corrected startup sequence diagram syntax

- Replaced a semicolon in a Mermaid message label that caused the following
  branch terminator to fail parsing.
