# Scripts changelog

## Added

### 2026-10-15 - Added host backup monitoring output

- Added a local backup-status wrapper that writes an atomic Node Exporter textfile metric and returns the original check result.
- Added an off-host backup attestation writer for an uploader to call only after it verifies the remote copy and checksums.
- The environment generator now creates a separate Grafana admin password, including when updating an older `.env` that lacks one.
- The container scan now pulls and scans the monitoring images included in the default Compose stack.

## Migration and upgrade notes

- Run `python3 scripts/generate_env.py --update` for an existing `.env` before starting the expanded Compose stack. Schedule the backup-status wrapper and connect the off-host attestation to the production uploader.
