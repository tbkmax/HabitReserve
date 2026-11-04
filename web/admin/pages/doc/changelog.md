# `web/admin/pages` changelog

### Changed

#### 2026-11-03 - Keep admin passwords out of fallback URLs

- The login form now defaults to POST at `/api/session`. If its JavaScript is
  unavailable, the browser cannot put the entered password in a GET query.

#### Migration and upgrade notes

Redeploy the admin container. Rotate any password previously submitted in a
login URL.

### Changed

#### 2026-10-26 - Loaded Alpine on the private dashboard and sign-in page

- The private pages now use the self-hosted Alpine CSP build for menu, dialog, and sign-in state while keeping the existing private-service asset boundary.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-14 - Refreshed the admin stylesheet for immediate navigation

- Added this package changelog and refreshed the stylesheet URL while retaining the server-provided admin frontend version.

#### Migration and upgrade notes

No operator action or database migration is required.
