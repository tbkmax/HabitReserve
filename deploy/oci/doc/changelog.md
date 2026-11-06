# OCI bootstrap changelog

## Fixed

### 2026-11-03 - Added outbound application deployment on the Oracle VM

- Added a one-time installer for a systemd timer and a root-only deployment
  script. It reads the GHCR token from OCI Vault, resolves commit images to
  digests, updates only public/admin containers, checks HTTPS, and restores the
  previous images on failed health checks.
- Existing bootstrapped VMs require the explicit one-time install over SSH.

### 2026-11-03 - Report concurrent bootstrap attempts

- The bootstrap script now explains when another process holds its lock,
  instead of exiting silently. Existing VMs retain their original cloud-init
  copy of the script.

### 2026-11-03 - Include the SSH identity in the bootstrap output

- The `next_step` output now names the operator's SSH private key for the
  PowerShell tunnel command. The guide also gives the PowerShell form and
  explains that changing `OCI_SSH_PUBLIC_KEY` after VM creation does not
  change the VM's authorized key.

### 2026-11-03 - Separated bootstrap IAM and teardown states

- The VM's Vault dynamic group and one-secret policy are now provisioned in a
  separate state before VM bootstrap, and can be added after a failed initial
  cloud-init run. The create-only VM guard remains unchanged.
- A dedicated state-only teardown configuration removes only the six original
  VM/network resources after a checked manual dispatch. The boot volume is
  explicitly deleted afterward because normal bootstrap preserves it.


### 2026-10-21 - Provider authentication and pasted SSH public keys

- Clarified the provider's credential environment names, which differ from the
  state backend on Linux. The workflow now supplies `TF_VAR_*` for the provider
  alongside the backend's lowercase `OCI_*` names.
- Accept surrounding whitespace in an operator public key and remove it before
  setting instance metadata. Continue to reject multiple key lines, paths, and
  private keys; added mock plan regression coverage.
- Push these changes and start a new manual plan. Existing GitHub secret names
  stay unchanged; no local apply is needed.

### 2026-10-21 - Provider checksums for GitHub Actions

- Added verified Linux AMD64 and Windows AMD64 package checksums for the
  existing OCI 7.32.0 provider, preserving Windows 386 support. This allows
  read-only initialization and subsequent validation on the Linux runner.
- Documented the multi-platform lock refresh command. Push the updated
  lockfile and start a new manual workflow run; no infrastructure migration
  or local apply is required.

## Added

### 2026-11-05 - Domain configuration after bootstrap

- Added existing-VM identity/DNS checks, scoped OCI ingress updates with ETags,
  and a VM maintenance script for hostname settings, certificates, renewal, and
  HTTPS checks. CD metadata is updated under its deployment lock.
- Failed activation restores saved configuration and certificates; interrupted
  attempts retain a recovery marker. The private admin certificate is preserved.
- Configure SSH environment secrets and DNS as described in the
  [domain runbook](../../../doc/Detail/oracle_configure_domain.md). Existing VMs
  can migrate without teardown; backups remain root-only on the VM.

### 2026-10-20 - Initial Oracle Always Free deployment

- Added this package and its local documentation folder. Terraform provisions
  one AMD64 Micro VM, a 50 GB boot volume, and isolated networking in the home
  region, using the existing Object Storage bucket for locked remote state.
- Bootstrap consumes the verified release configuration and pinned GHCR image
  digests. Private images use a pre-existing Vault secret and instance identity;
  API keys, registry tokens, and generated application secrets stay out of state.
- The default test setup exposes only operator SSH and serves public/admin
  HTTPS through tunnels. Optional public-domain mode supports ACME renewal.
- Added plan-only mock tests, release verification and create-only plan guards.

## Migration and upgrade notes

- This is initial provisioning only; existing VM updates and replacements are
  rejected. Configure the Console IAM/Vault prerequisites and GitHub variables
  in [the bootstrap runbook](../../../doc/oracle_bootstrap.md) before running it.
- The existing AMD64 release is not compatible with Arm A1. No application,
  database migration, or existing release behavior changes.
