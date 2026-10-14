# Changelog

Meaningful changes to the documentation in
[`internal/requestinfo/doc`](.) are recorded here. This package has no
database migrations or client-facing API version changes associated with this
documentation.

### Added

#### 2026-10-13 - Add request metadata package documentation
- Added package-local architecture documentation covering trusted proxy
  configuration, normalized request metadata, security boundaries, data
  ownership, and operational behavior.
- Added Mermaid class and sequence diagrams for package structure, startup,
  middleware ordering, and forwarded-request resolution.
- Added links to the implementation, tests, service composition, Nginx
  contract, and reverse-proxy runbook.
- No operator action is required; this change does not alter runtime behavior,
  configuration, headers, or compatibility.

### Migration and upgrade notes

No migration or upgrade action is required. The existing
`TRUSTED_PROXY_CIDRS` configuration and reverse-proxy deployment contract
remain unchanged.
