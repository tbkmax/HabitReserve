# `web/pages` changelog

### Changed

#### 2026-10-14 - Updated account entry pages

- Registration now presents passkey enrollment as the required path. Login offers password and passkey buttons with an account username. Removed the rollout and existing-email controls from these pages.

#### Migration and upgrade notes

No database migration is required. Users need their account username and an enrolled passkey to choose passkey login.
