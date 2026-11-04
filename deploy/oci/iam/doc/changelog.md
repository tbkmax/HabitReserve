# OCI IAM changelog

## Added

### 2026-11-03 - Managed bootstrap VM Vault access

- Added a separate locked Terraform state for the bootstrap VM dynamic group and
  a policy limited to the configured GHCR secret. The IAM operation can repair
  an already-created VM without planning or changing its compute/network state.
- Added a create-or-no-op plan guard; changes and destruction require separate
  reviewed procedures.
