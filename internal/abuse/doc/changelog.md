# `internal/abuse` changelog

### Changed

#### 2026-10-14 - Bypassed public throttles for localhost testing

- `Config.Disabled` makes request buckets and login cooldowns allow calls without storing throttling state. Public configuration controls this flag through a default-off localhost-only setting.

#### Migration and upgrade notes

No database migration is required.
