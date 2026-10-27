## Changed

### 2026-10-26 - Exposed demo status on account records

- `User.IsDemo` carries the stored demo flag on account reads. The social Friend projection retains the demo flag used to hide message actions on demo account cards.

### Migration and upgrade notes

No database migration is required.

## Changed

### 2026-10-14 - Added pending-signup limit control

- `PendingSignup.SkipPendingLimit` carries the validated local development override from registration to persistence without changing the stored signup schema.

### Migration and upgrade notes

No database migration is required.

## Added

### 2026-10-13 - Documented the `internal/user` contract

- Added architecture documentation for the public user-domain values,
  capability interfaces, aggregate `Store` contract, ownership boundaries,
  sentinel errors, security invariants, and compatibility rules.
- Added workflow diagrams covering adapter composition, V2 timer actions,
  security challenge consumption, and account-update session invalidation.
- Added the `internal/user/doc` documentation folder as part of the package
  documentation surface.

### Migration and upgrade notes

No operator action or database migration is required. These changes document
the existing contracts and do not alter runtime behavior.

## Changed

### 2026-10-13 - Clarified contract ownership

- Clarified that PostgreSQL adapters own durable state and transactions,
  handlers own request validation and authentication orchestration, and
  `internal/user` owns shared domain types, capability interfaces, and sentinel
  errors.
- Recorded that the legacy seconds-based time-bank contract remains supported
  while the millisecond-based V2 contract is canonical for current clients.
