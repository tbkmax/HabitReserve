# `internal/handler` changelog

### Added

#### 2026-10-14 - Added passkey login

- Added account-bound passkey login begin and finish routes. A verified assertion issues the same browser session, CSRF cookie, and API token as password login. Challenges are single use, and unknown usernames receive a generic begin response.
- Existing-email password login is rejected while passkey signup is required, matching the closed legacy signup route.

#### Migration and upgrade notes

No database migration is required. Passkey login requires the configured HTTPS WebAuthn origin; existing passkeys can be used without reenrollment.
