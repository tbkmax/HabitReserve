# OCI teardown changelog

## Added

### 2026-11-03 - Checked deletion of bootstrap resources

- Added a state-only Terraform configuration for the dedicated manual teardown
  workflow. The JSON guard accepts deletion of the six bootstrap addresses only
  and checks the typed instance OCID against state.
- Added capture and cleanup of the instance's boot volume, which the bootstrap
  configuration otherwise preserves on termination.
- Purge only the two workflow state keys and their old lock versions after both
  Terraform states are empty, while retaining the pre-existing bucket.
