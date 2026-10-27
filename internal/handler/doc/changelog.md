# `internal/handler` changelog

### Fixed

#### 2026-10-26 - Reported demo messaging availability

- The Friends API reports whether the current account can send messages. Demo conversation history remains readable while its composer and typing start are denied. Handler tests cover these paths.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-26 - Refreshed home timer assets

- Public navigation and home page requests use the updated timer asset version so browsers receive the Alpine digit animation.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-26 - Checked Alpine public assets in page tests

- Page-serving tests now require the pinned Alpine CSP bundle and shared Alpine controller on public pages. Navigation links request the refreshed frontend assets.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-14 - Updated frontend motion asset checks

- Page-serving tests now verify the current motion helper and friends stylesheet cache versions. Public/admin route boundaries and existing modal layout checks remain covered.

#### Migration and upgrade notes

No operator action or database migration is required.

### Changed

#### 2026-10-14 - Allowed repeated localhost signup tests

- Registration begin passes the validated local development override to the pending-signup store, so repeated abandoned ceremonies do not hit its three-row cap while the override is enabled.

#### Migration and upgrade notes

No database migration is required.

### Fixed

#### 2026-10-14 - Logged passkey assertion failure stages

- Passkey login, password recovery, and settings security checks now log which server-side stage failed. WebAuthn verification logs its protocol error type and fixed reason; challenge IDs, passkey responses, and recovery codes are never logged.
- Browser responses remain generic so an invalid assertion does not reveal account or credential details.

#### Migration and upgrade notes

No database migration is required. Inspect the public service logs for `passkey assertion failed` after a new failed attempt.

#### 2026-10-14 - Restored the Register tab icon

- Pages rendered with dynamic replacements now receive the same favicon, touch icon, and manifest links as other public pages.

#### Migration and upgrade notes

No operator action or database migration is required. Browser tabs will load the existing icon asset after the updated server is deployed.

#### 2026-10-14 - Marked the current inactivity period for display

- The registration notice wraps its trusted numeric day count in markup so the page can highlight the current admin setting.

#### Migration and upgrade notes

No database migration is required.

#### 2026-10-14 - Reflected current cleanup policy on registration

- The registration notice now uses the current database inactivity threshold on every page request and reflects a disabled policy. It no longer presents the old 30-day default after an admin change.

#### Migration and upgrade notes

No database migration is required. The policy remains global for all accounts.

### Added

#### 2026-10-14 - Added passkey login

- Added account-bound passkey login begin and finish routes. A verified assertion issues the same browser session, CSRF cookie, and API token as password login. Challenges are single use, and unknown usernames receive a generic begin response.
- Existing-email password login is rejected while passkey signup is required, matching the closed legacy signup route.

#### Migration and upgrade notes

No database migration is required. Passkey login requires the configured HTTPS WebAuthn origin; existing passkeys can be used without reenrollment.
