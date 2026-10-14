# `internal/server` changelog

## Added

### 2026-10-13 - Documented the package lifecycle contract

- Added architecture documentation for the `internal/server` package and its
  boundaries with configuration and application composition.
- Added workflow diagrams covering the `Server` wrapper, runtime setup, and
  graceful shutdown flow.
- Added the `internal/server/doc` folder as the package-level documentation
  surface for this component.

### Migration and upgrade notes

No operator action or database migration is required. This change documents the
current runtime lifecycle behavior without altering service execution.

## Changed

### 2026-10-13 - Clarified the server boundary

- Documented that `internal/server` owns HTTP lifecycle concerns only and does
  not define domain, persistence, or auth behavior.
- Recorded the host normalization behavior used to display a usable browser URL
  when the process listens on a wildcard bind address.
- Clarified that shutdown sequencing is orchestrated by the application caller,
  while the package itself only exposes the `Start` and `Stop` lifecycle methods.
