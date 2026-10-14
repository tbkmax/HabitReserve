# `internal/database` changelog

### Changed

#### 2026-10-14 - Allowed repeated localhost pending signups

- `CreatePendingSignup` skips the three-live-row cap when the public handler passes the validated local development option. Expired rows are still pruned.

#### Migration and upgrade notes

No database migration is required.
