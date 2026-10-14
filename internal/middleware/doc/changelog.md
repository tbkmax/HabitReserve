# Changelog

This changelog records documentation changes for the package-local
`internal/middleware/doc` folder. It follows a Keep a Changelog-style
organization and uses the repository's current date for this initial entry.

## Added

### 2026-10-13 - Added middleware package documentation

- Added package-local architecture documentation describing `Chain`, `Logger`,
  `Recover`, `responseWriter`, service composition, security boundaries, and
  verification.
- Added Mermaid class and sequence diagrams for middleware structure, request
  handling, panic handling, and chain ordering.
- Added the `internal/middleware/doc` folder and this changelog.
- No operator action or migration is required; the runtime behavior is
  unchanged.

## Changed

### 2026-10-13 - Documented current behavior

- Documented the existing API-versus-browser `500` response contract and the
  trusted-proxy dependency used by request logging.
- Documented the existing test command for focused verification.

## Deprecated

No middleware behavior is deprecated.

## Removed

No middleware behavior was removed.

## Fixed

No runtime bug fix is included in this documentation-only change.

## Security

No security behavior changed. The documentation records that panic details are
logged server-side and are not returned to clients.

## Migration and upgrade notes

No migration, configuration change, dependency update, or deployment action is
required.

