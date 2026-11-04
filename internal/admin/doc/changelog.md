# `internal/admin` changelog

### Changed

#### 2026-11-03 - Serve the private Alpine assets

- Added the login and dashboard Alpine CSS and JavaScript files to the exact
  admin static-file allowlist. Missing scripts had left the login form without
  its POST handler.

#### Migration and upgrade notes

Rebuild and redeploy the admin container to make the fix available on a running
server. No database migration is required.

### Changed

#### 2026-10-26 - Refreshed private frontend asset version

- The private service now serves the updated Alpine dashboard and stylesheet under a new cache version.

#### Migration and upgrade notes

No operator action or database migration is required.
