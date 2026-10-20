# Scripts changelog

## Changed

### 2026-10-20 - Scoped the release image gate

- The release can gate repository-built images while retaining full scans of
  third-party monitoring images. The default local scan remains strict for all
  images, and scanner execution errors still fail either mode.
- A mock-Docker regression check covers both gate modes and scanner failures.

## Fixed

### 2026-10-15 - Kept temporary test networks inside their allocation range

- Container verification and recovery tests now set a matching dynamic IP
  range when they choose a temporary public subnet.

## Changed

### 2026-10-15 - Generated the local owner password automatically

- The environment generator now prompts only for local or cloud mode and, in
  local mode, the initial owner email. It generates and displays a random
  Compose-safe owner password instead of prompting for one.
- `--update` preserves an existing local owner password and cloud hostname.
  New cloud environments must set their public HTTPS hostname before launch.

## Migration and upgrade notes

- Save the generated local owner password when shown. Updating `.env` does not
  change an administrator password already stored in PostgreSQL.

## Added

### 2026-10-15 - Added host backup monitoring output

- Added a local backup-status wrapper that writes an atomic Node Exporter textfile metric and returns the original check result.
- Added an off-host backup attestation writer for an uploader to call only after it verifies the remote copy and checksums.
- The environment generator now creates a separate Grafana admin password, including when updating an older `.env` that lacks one.
- The container scan now pulls and scans the monitoring images included in the default Compose stack.

## Migration and upgrade notes

- Run `python3 scripts/generate_env.py --update` for an existing `.env` before starting the expanded Compose stack. Schedule the backup-status wrapper and connect the off-host attestation to the production uploader.
