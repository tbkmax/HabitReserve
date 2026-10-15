#!/usr/bin/env bash
# Run from a host scheduler after the local backup job. This reports only local
# structure/checksum/freshness status; remote upload has a separate metric.
set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
textfile_dir="${MONITORING_TEXTFILE_DIR:-$repo_root/deploy/monitoring/textfile}"
backup_dir="${DATABASE_BACKUP_DIR:?Set DATABASE_BACKUP_DIR to the backup staging directory}"
mkdir -p -- "$textfile_dir"

status=0
if make -C "$repo_root" database-backup-status DATABASE_BACKUP_DIR="$backup_dir" >/dev/null; then
    status=1
fi

now="$(date -u +%s)"
temporary="$textfile_dir/backup_local.prom.$$"
trap 'rm -f -- "$temporary"' EXIT
printf '# HELP habitreserve_backup_local_status Local backup status check succeeded (1) or failed (0).\n' >"$temporary"
printf '# TYPE habitreserve_backup_local_status gauge\n' >>"$temporary"
printf 'habitreserve_backup_local_status %s\n' "$status" >>"$temporary"
printf '# HELP habitreserve_backup_local_check_timestamp_seconds Time of the latest local backup status check.\n' >>"$temporary"
printf '# TYPE habitreserve_backup_local_check_timestamp_seconds gauge\n' >>"$temporary"
printf 'habitreserve_backup_local_check_timestamp_seconds %s\n' "$now" >>"$temporary"
chmod 0644 "$temporary"
mv -f -- "$temporary" "$textfile_dir/backup_local.prom"
trap - EXIT
((status == 1))
