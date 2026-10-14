# `internal/config` backlog

## How to use this backlog

Each unchecked item is a separate, proposed change based on current code. Check
the implementation and operator documentation before changing a setting's
behavior. Remove or move completed work to the package changelog.

## Reliability

- [ ] **Validate listener and timeout overrides at startup**
  - **Problem or opportunity:** [`getEnvDuration`](../config.go) silently uses a
    default for malformed values but accepts zero or negative HTTP timeouts.
    `PORT` is copied without format or range checks. An operator typo can
    therefore go unnoticed or change listener behavior.
  - **Desired outcome:** Both loaders reject invalid explicit address and HTTP
    timeout overrides with errors naming the setting, while documented defaults
    remain unchanged.
  - **Scope:** [`config.go`](../config.go), [`config_test.go`](../config_test.go),
    [`.env.example`](../../../.env.example), and
    [`doc/production_configuration.md`](../../../doc/production_configuration.md).
  - **Acceptance criteria:** Test unset defaults, valid host/port and durations,
    malformed values, zero/negative durations, and port bounds for both service
    loaders. Startup must fail before either listener opens. Decide whether a
    zero timeout is an intentional supported override before enforcing positive
    values; document any compatibility change.
  - **Dependencies and risks:** Existing deployments may rely on silent fallback
    or a zero timeout. Inventory their environment before rollout; this changes
    startup compatibility but needs no database migration or data recovery.
  - **Verification:** `go test ./internal/config ./internal/server ./cmd/server ./cmd/admin`
    and `go vet ./internal/config`.
  - **Priority:** Medium: catches deployment mistakes early, with limited code
    scope, but the compatibility decision needs operator input.
