# `internal/database` changelog

### Fixed

#### 2026-10-26 - Blocked messages addressed to demo accounts

- Direct-message permission checks reject demo recipients, and the message insert checks the same flag in SQL so direct API calls cannot bypass the restriction. Account reads include the demo flag.

#### Migration and upgrade notes

No database migration is required.

### Changed

#### 2026-10-14 - Allowed repeated localhost pending signups

- `CreatePendingSignup` skips the three-live-row cap when the public handler passes the validated local development option. Expired rows are still pruned.

#### Migration and upgrade notes

No database migration is required.
