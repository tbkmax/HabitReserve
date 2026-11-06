# Workflow changelog

## Changed

### 2026-11-05 - Reviewed OCI IAM secret-scan false positives

- Added exact Gitleaks history fingerprints for the Terraform secret-OCID
  validation prefix and a synthetic IAM test fixture. New findings still fail
  the pull request and server release scans.

### 2026-11-03 - Added application delivery to the existing Oracle VM

- Application source merges to `main` test and publish public/admin GHCR images
  tagged by commit; documentation-only merges skip the build.
- A manual `oracle-production` promotion selects a verified commit for the VM's
  outbound deployment timer. It never re-runs Terraform or changes the VM.

### 2026-11-03 - Added IAM setup and dedicated Oracle teardown

- The bootstrap workflow now offers `iam-plan` and `iam-apply` for a separately
  locked dynamic-group and one-secret policy state. It can repair a VM whose
  cloud-init failed before the first image pull without replanning the VM.
- Added a separate, manual teardown workflow requiring the original instance
  OCID and typed confirmation. It guards the delete plan, removes the preserved
  boot volume and workflow-managed IAM, verifies empty states, and purges only
  the workflow's state-object versions.


### 2026-11-03 - Fixed release bundle guide path

- Archive the tracked `doc/Detail/server_release.md` guide and link to that
  location in generated release notes. The guide moved under `doc/Detail`, so
  the old path stopped the workflow after image pushes.
- Assemble the tracked-file portion of the bundle before pushing images, so a
  missing archive path fails before publication.

### 2026-10-21 - Fixed OCI provider credentials on Linux

- Export `TF_VAR_*` provider environment names alongside the lowercase
  backend/helper names, using the same existing GitHub secrets and temporary
  private-key file. This fixes provider initialization after successful Vault
  authentication and state access. Push and start a new manual plan run.

### 2026-10-21 - Clarified OCI API key format failures

- Bootstrap normalizes PEM line endings, a leading UTF-8 BOM and single-line
  escaped newlines before validating the unencrypted RSA API signing key.
- Incorrect SSH keys, encrypted keys and incomplete/non-PEM secret values now
  fail with corrective instructions without printing key material. Replace
  `TF_VAR_PRIVATE_KEY` with the complete matching OCI API private key when needed.

### 2026-10-21 - Accepted bootstrap settings stored as repository secrets

- SSH, owner email, registry identifiers and optional infrastructure settings
  now accept repository variables or secrets, with variables taking precedence.
- Vault authentication uses the resolved secret OCID, so it also runs when the
  OCID is stored as a secret. Existing secrets do not need to be moved; push the
  updated workflow and start a new manual run. OCI API credentials remain secrets.

### 2026-10-20 - Kept upstream image findings visible during release

- The release blocks on vulnerabilities in repository-built images. It records
  third-party monitoring findings as warnings and publishes all JSON scan
  reports as a workflow artifact and release asset for review.
- Pull request CI checks both image gate modes and scanner failure handling.

## Added

### 2026-11-05 - Configure a domain on the existing Oracle VM

- Added a manually dispatched `oracle-domain` environment workflow that validates
  VM identity and DNS, temporarily permits runner-only SSH, and configures HTTPS
  with pinned host-key verification. Public ingress stays open for renewal;
  cleanup removes the temporary SSH rule.
- Requires dedicated SSH secrets and a DNS-only A record before dispatch; see
  `doc/Detail/oracle_configure_domain.md`. Bootstrap and application CD remain
  separate. PR CI now runs the OCI maintenance regression tests.

### 2026-10-20 - Added a manual Oracle Always Free bootstrap

- Added a plan-first workflow that verifies an existing AMD64 release, checks
  private GHCR access through OCI Vault, and applies only a create-only initial
  deployment when explicitly selected. Existing VM updates/replacements fail.
- Uses the existing OCI API secrets and native locked Object Storage state;
  neither OCI CLI nor GitHub CLI is required. Configure the environment,
  repository variables and IAM/Vault setup in `doc/oracle_bootstrap.md` first.

### 2026-10-20 - Published versioned server container releases

- Version tags now trigger tests, Compose validation, image builds, vulnerability
  scans, GHCR publication, and a GitHub Release with checksummed transfer assets.
- The archive includes every image used by the default Compose stack for
  `linux/amd64` transfer.

## Migration and upgrade notes

- Push a new `vMAJOR.MINOR.PATCH` tag to publish. Check backups and migration
  compatibility before deploying; the workflow does not update a live server.
