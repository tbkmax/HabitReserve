#!/usr/bin/env bash
# Call only after a complete off-host upload and remote checksum verification.
# The timestamp comes from the validated backup manifest, not the upload time.
set -euo pipefail

backup_set="${1:?Usage: record_verified_offhost_backup.sh BACKUP_SET}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
textfile_dir="${MONITORING_TEXTFILE_DIR:-$repo_root/deploy/monitoring/textfile}"
[[ -d "$backup_set" && -f "$backup_set/manifest.txt" && -f "$backup_set/SHA256SUMS" ]] || {
    echo "Backup set is incomplete" >&2
    exit 1
}
(cd "$backup_set" && sha256sum --check --strict --status SHA256SUMS)
epoch="$(sed -n 's/^created_epoch=//p' "$backup_set/manifest.txt")"
[[ "$epoch" =~ ^[0-9]+$ ]] || { echo "Backup manifest has no valid creation epoch" >&2; exit 1; }
now="$(date -u +%s)"
((epoch <= now)) || { echo "Backup timestamp is in the future" >&2; exit 1; }
mkdir -p -- "$textfile_dir"
temporary="$textfile_dir/backup_offhost.prom.$$"
trap 'rm -f -- "$temporary"' EXIT
printf '# HELP habitreserve_backup_last_offhost_verified_timestamp_seconds Creation time of the last remotely verified backup.\n' >"$temporary"
printf '# TYPE habitreserve_backup_last_offhost_verified_timestamp_seconds gauge\n' >>"$temporary"
printf 'habitreserve_backup_last_offhost_verified_timestamp_seconds %s\n' "$epoch" >>"$temporary"
chmod 0644 "$temporary"
mv -f -- "$temporary" "$textfile_dir/backup_offhost.prom"
trap - EXIT
