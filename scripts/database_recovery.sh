#!/usr/bin/env bash
set -Eeuo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
readonly repo_root
umask 077

die() {
    echo "database recovery: $*" >&2
    exit 1
}

usage() {
    cat <<'EOF'
Usage:
  scripts/database_recovery.sh backup --backup-dir DIR [Compose options]
  scripts/database_recovery.sh status --backup-dir DIR [--max-age-hours HOURS]
  scripts/database_recovery.sh prune --backup-dir DIR [retention options] [--apply]
  scripts/database_recovery.sh restore-drill --backup-set DIR [--report-dir DIR] [Compose options]
  scripts/database_recovery.sh drill-status [--report-root DIR] [--max-age-hours HOURS]

Compose options:
  --env-file FILE       Compose environment file (optional; defaults to .env behavior)
  --project-name NAME   Existing Compose project name (optional)

Retention options:
  --recent-hours N      Keep every backup this recent (default: 48)
  --daily-days N        Then keep the newest backup per UTC day (default: 14)
  --weekly-weeks N      Then keep the newest backup per ISO week (default: 8)
  --monthly-months N    Then keep the newest backup per UTC month (default: 12)
  --apply               Delete expired sets; omission is a dry run

The restore drill never targets the live db service. It restores into the
non-published, tmpfs-backed db-restore-drill service and removes it afterward.
EOF
}

need_command() {
    command -v "$1" >/dev/null 2>&1 || die "$1 is required"
}

absolute_directory() {
    local requested="${1:?directory required}"
    mkdir -p -- "$requested"
    (cd -- "$requested" && pwd -P)
}

safe_backup_root() {
    local requested="${1:?backup directory required}"
    local resolved
    resolved="$(absolute_directory "$requested")"
    case "$resolved" in
        /|"$repo_root"|"$repo_root/.git"|"$repo_root/.git/"*)
            die "refusing unsafe backup directory: $resolved"
            ;;
    esac
    printf '%s\n' "$resolved"
}

manifest_value() {
    local manifest="${1:?manifest required}"
    local key="${2:?key required}"
    awk -v prefix="$key=" 'index($0, prefix) == 1 { print substr($0, length(prefix) + 1); exit }' "$manifest"
}

validate_uint() {
    local label="${1:?label required}"
    local value="${2:?value required}"
    [[ "$value" =~ ^[0-9]+$ ]] || die "$label must be a non-negative integer"
}

validate_backup_set() {
    local requested="${1:?backup set required}"
    [[ -d "$requested" ]] || die "backup set does not exist: $requested"
    local resolved base checksum_path listed_file expected_file checksum_count=0
    local -A checksum_seen=()
    resolved="$(cd -- "$requested" && pwd -P)"
    base="$(basename "$resolved")"
    [[ "$base" =~ ^timebank-[0-9]{8}T[0-9]{6}Z$ ]] || die "unexpected backup-set name: $base"
    for listed_file in database.dump database_roles.tsv migrations.tsv restore.list manifest.txt SHA256SUMS; do
        [[ -f "$resolved/$listed_file" ]] || die "backup set is missing $listed_file"
    done
    while read -r _ listed_file; do
        listed_file="${listed_file#\*}"
        case "$listed_file" in
            database.dump|database_roles.tsv|migrations.tsv|restore.list|manifest.txt) ;;
            *) die "checksum file contains an unsafe or unexpected path: $listed_file" ;;
        esac
        [[ -z "${checksum_seen[$listed_file]:-}" ]] || die "checksum file lists $listed_file more than once"
        checksum_seen[$listed_file]=1
        checksum_count=$((checksum_count + 1))
    done <"$resolved/SHA256SUMS"
    [[ "$checksum_count" == 5 ]] || die "checksum file must list exactly five backup files"
    for expected_file in database.dump database_roles.tsv migrations.tsv restore.list manifest.txt; do
        [[ -n "${checksum_seen[$expected_file]:-}" ]] || die "checksum file does not cover $expected_file"
    done
    checksum_path="$resolved/SHA256SUMS"
    (cd "$resolved" && sha256sum --check --strict --status "$(basename "$checksum_path")") || die "backup checksum verification failed: $resolved"
    [[ "$(manifest_value "$resolved/manifest.txt" format_version)" == 1 ]] || die "unsupported backup manifest version"
    [[ "$(manifest_value "$resolved/manifest.txt" backup_id)" == "$base" ]] || die "backup manifest ID does not match its directory"
    [[ "$(manifest_value "$resolved/manifest.txt" complete)" == true ]] || die "backup manifest is not marked complete"
    printf '%s\n' "$resolved"
}

build_compose() {
    need_command docker
    docker compose version >/dev/null
    compose=(docker compose)
    if [[ -n "$env_file" ]]; then
        [[ -f "$env_file" ]] || die "Compose environment file does not exist: $env_file"
        compose+=(--env-file "$env_file")
    fi
    if [[ -n "$project_name" ]]; then
        [[ "$project_name" =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]*$ ]] || die "invalid Compose project name"
        compose+=(--project-name "$project_name")
    fi
}

wait_for_health() {
    local service="${1:?service required}"
    local timeout_seconds="${2:-120}"
    local deadline=$((SECONDS + timeout_seconds))
    local container_id state
    while ((SECONDS < deadline)); do
        container_id="$("${active_compose[@]}" ps -q "$service")"
        if [[ -n "$container_id" ]]; then
            state="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$container_id")"
            if [[ "$state" == healthy ]]; then
                return 0
            fi
            if [[ "$state" == unhealthy || "$state" == exited || "$state" == dead ]]; then
                "${active_compose[@]}" logs --no-color "$service" >&2 || true
                die "$service entered state $state"
            fi
        fi
        sleep 2
    done
    "${active_compose[@]}" logs --no-color "$service" >&2 || true
    die "timed out waiting for $service"
}

running_image_id() {
    local service="${1:?service required}"
    local container_id
    container_id="$("${compose[@]}" ps -q "$service" 2>/dev/null || true)"
    if [[ -n "$container_id" ]]; then
        docker inspect --format '{{.Image}}' "$container_id"
    else
        printf '%s\n' unavailable
    fi
}

source_database_exec() {
    "${compose[@]}" exec -T db "$@"
}

backup_database() {
    [[ -n "$backup_dir" ]] || die "backup requires --backup-dir"
    need_command sha256sum
    need_command git
    build_compose
    active_compose=("${compose[@]}")

    local db_container db_owner backup_user db_name timestamp backup_id root partial final
    local started_at started_epoch finished_at finished_epoch server_version git_revision clock_query
    local app_image_id admin_image_id dump_bytes
    db_container="$("${compose[@]}" ps -q db)"
    [[ -n "$db_container" ]] || die "the Compose db service is not running"
    [[ "$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$db_container")" == healthy ]] || die "the Compose db service is not healthy"

    db_owner="$("${compose[@]}" exec -T db sh -c 'printf %s "$POSTGRES_USER"')"
    db_name="$("${compose[@]}" exec -T db sh -c 'printf %s "$POSTGRES_DB"')"
    backup_user="${DATABASE_BACKUP_USER:-$db_owner}"
    [[ -n "$db_owner" && -n "$backup_user" && -n "$db_name" ]] || die "could not determine the source database identity"

    root="$(safe_backup_root "$backup_dir")"
    timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
    backup_id="timebank-$timestamp"
    partial="$root/.$backup_id.partial.$$"
    final="$root/$backup_id"
    [[ ! -e "$final" ]] || die "backup set already exists: $final"
    mkdir -m 0700 -- "$partial"
    partial_backup_dir="$partial"
    trap 'if [[ -n "${partial_backup_dir:-}" && -d "$partial_backup_dir" ]]; then rm -rf -- "$partial_backup_dir"; fi' EXIT

    clock_query="WITH sample AS MATERIALIZED (SELECT clock_timestamp() AS sampled_at)
        SELECT to_char(sampled_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"'),
               floor(extract(epoch from sampled_at))::bigint FROM sample"
    started_at="$(source_database_exec psql -X -U "$backup_user" -d "$db_name" -Atqc "$clock_query")"
    started_epoch="${started_at#*|}"
    started_at="${started_at%%|*}"
    echo "Creating consistent PostgreSQL backup $backup_id..."
    source_database_exec pg_dump -U "$backup_user" -d "$db_name" \
        --format=custom --compress=6 --no-owner --no-acl >"$partial/database.dump"
    source_database_exec psql -X -U "$backup_user" -d "$db_name" -At -F $'\t' \
        -c "SELECT rolname, rolsuper, rolinherit, rolcreaterole, rolcreatedb, rolcanlogin, rolreplication FROM pg_roles ORDER BY rolname" \
        >"$partial/database_roles.tsv"
    source_database_exec psql -X -U "$backup_user" -d "$db_name" -At -F $'\t' \
        -c "SELECT name, to_char(applied_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"') FROM schema_migrations ORDER BY name" \
        >"$partial/migrations.tsv"
    "${compose[@]}" exec -T db pg_restore --list <"$partial/database.dump" >"$partial/restore.list"

    finished_at="$(source_database_exec psql -X -U "$backup_user" -d "$db_name" -Atqc "$clock_query")"
    finished_epoch="${finished_at#*|}"
    finished_at="${finished_at%%|*}"
    server_version="$(source_database_exec psql -X -U "$backup_user" -d "$db_name" -Atqc 'SHOW server_version')"
    git_revision="$(git -C "$repo_root" rev-parse --verify HEAD 2>/dev/null || printf unavailable)"
    app_image_id="$(running_image_id app)"
    admin_image_id="$(running_image_id admin)"
    dump_bytes="$(stat -c %s "$partial/database.dump")"
    cat >"$partial/manifest.txt" <<EOF
format_version=1
backup_id=$backup_id
created_at_utc=$finished_at
created_epoch=$finished_epoch
snapshot_window_started_at_utc=$started_at
snapshot_window_started_epoch=$started_epoch
backup_duration_seconds=$((finished_epoch - started_epoch))
database_name=$db_name
database_owner=$db_owner
backup_role=$backup_user
postgres_version=$server_version
git_revision=$git_revision
public_image_id=$app_image_id
admin_image_id=$admin_image_id
dump_bytes=$dump_bytes
migration_count=$(wc -l <"$partial/migrations.tsv" | tr -d ' ')
complete=true
EOF
    chmod 0600 "$partial"/*
    (cd "$partial" && sha256sum database.dump database_roles.tsv migrations.tsv restore.list manifest.txt >SHA256SUMS)
    (cd "$partial" && sha256sum --check --strict --status SHA256SUMS) || die "new backup failed checksum validation"
    mv -- "$partial" "$final"
    partial_backup_dir=""
    trap - EXIT

    echo "Backup complete: $final"
    echo "Copy this set to encrypted off-host storage; the local set alone is not production-ready."
}

status_backups() {
    [[ -n "$backup_dir" ]] || die "status requires --backup-dir"
    max_age_hours="${max_age_hours:-${DATABASE_BACKUP_MAX_AGE_HOURS:-26}}"
    validate_uint max-age-hours "$max_age_hours"
    need_command sha256sum
    local root newest resolved created_epoch age_seconds max_age_seconds
    root="$(safe_backup_root "$backup_dir")"
    newest="$(find "$root" -mindepth 1 -maxdepth 1 -type d -name 'timebank-????????T??????Z' -printf '%f\n' | sort -r | head -n 1)"
    [[ -n "$newest" ]] || die "no complete backup sets found in $root"
    resolved="$(validate_backup_set "$root/$newest")"
    created_epoch="$(manifest_value "$resolved/manifest.txt" created_epoch)"
    validate_uint created_epoch "$created_epoch"
    age_seconds=$(($(date -u +%s) - created_epoch))
    ((age_seconds >= 0)) || die "newest backup is dated in the future"
    max_age_seconds=$((max_age_hours * 3600))
    echo "Latest backup: $resolved"
    echo "Age: $((age_seconds / 3600)) hour(s); checksum: valid"
    ((age_seconds <= max_age_seconds)) || die "latest backup is older than $max_age_hours hours"
}

status_drills() {
    max_age_hours="${max_age_hours:-${DATABASE_RESTORE_DRILL_MAX_AGE_HOURS:-2160}}"
    validate_uint max-age-hours "$max_age_hours"
    local root newest summary completed_epoch age_seconds max_age_seconds key
    if [[ -z "$report_root" ]]; then
        report_root="$repo_root/artifacts/database-recovery"
    fi
    root="$(absolute_directory "$report_root")"
    newest="$(find "$root" -mindepth 1 -maxdepth 1 -type d -name '????????T??????Z' -printf '%f\n' | sort -r | head -n 1)"
    [[ -n "$newest" ]] || die "no restore-drill evidence found in $root"
    summary="$root/$newest/drill-summary.txt"
    [[ -f "$summary" ]] || die "latest restore-drill evidence has no summary: $root/$newest"
    for key in checksum migration_match database_invariants public_health public_authentication public_safe_write destructive_execution_enabled; do
        case "$key" in
            destructive_execution_enabled)
                [[ "$(manifest_value "$summary" "$key")" == false ]] || die "latest drill did not keep destructive execution disabled"
                ;;
            *)
                [[ "$(manifest_value "$summary" "$key")" == passed ]] || die "latest drill summary does not report $key=passed"
                ;;
        esac
    done
    completed_epoch="$(manifest_value "$summary" drill_completed_epoch)"
    validate_uint drill_completed_epoch "$completed_epoch"
    age_seconds=$(($(date -u +%s) - completed_epoch))
    ((age_seconds >= 0)) || die "latest restore drill is dated in the future"
    max_age_seconds=$((max_age_hours * 3600))
    echo "Latest restore drill: $root/$newest"
    echo "Completed: $(manifest_value "$summary" drill_completed_at_utc); age: $((age_seconds / 3600)) hour(s)"
    echo "Backup: $(manifest_value "$summary" backup_set); duration: $(manifest_value "$summary" duration_seconds) second(s); result: passed"
    ((age_seconds <= max_age_seconds)) || die "latest restore drill is older than $max_age_hours hours"
}

prune_backups() {
    [[ -n "$backup_dir" ]] || die "prune requires --backup-dir"
    validate_uint recent-hours "$recent_hours"
    validate_uint daily-days "$daily_days"
    validate_uint weekly-weeks "$weekly_weeks"
    validate_uint monthly-months "$monthly_months"
    need_command sha256sum
    local root now newest_good="" entry base stamp epoch age_seconds age_days bucket action
    local -A kept_days=() kept_weeks=() kept_months=()
    local -a entries=()
    root="$(safe_backup_root "$backup_dir")"
    now="$(date -u +%s)"
    mapfile -t entries < <(find "$root" -mindepth 1 -maxdepth 1 -type d -name 'timebank-????????T??????Z' -printf '%f\n' | sort -r)
    ((${#entries[@]} > 0)) || die "no backup sets found in $root"

    for base in "${entries[@]}"; do
        if (validate_backup_set "$root/$base" >/dev/null 2>&1); then
            newest_good="$base"
            break
        fi
    done
    [[ -n "$newest_good" ]] || die "no checksum-valid backup exists; refusing to prune"

    for base in "${entries[@]}"; do
        entry="$root/$base"
        stamp="${base#timebank-}"
        epoch="$(date -u -d "${stamp:0:8} ${stamp:9:2}:${stamp:11:2}:${stamp:13:2}" +%s 2>/dev/null || true)"
        [[ -n "$epoch" ]] || { echo "Ignoring unparseable set $entry" >&2; continue; }
        age_seconds=$((now - epoch))
        ((age_seconds < 0)) && age_seconds=0
        age_days=$((age_seconds / 86400))
        action=delete

        if [[ "$base" == "$newest_good" ]] || ((age_seconds <= recent_hours * 3600)); then
            action=keep
        elif ((age_days <= daily_days)); then
            bucket="$(date -u -d "@$epoch" +%Y-%m-%d)"
            if [[ -z "${kept_days[$bucket]:-}" ]]; then kept_days[$bucket]=1; action=keep; fi
        elif ((age_days <= weekly_weeks * 7)); then
            bucket="$(date -u -d "@$epoch" +%G-W%V)"
            if [[ -z "${kept_weeks[$bucket]:-}" ]]; then kept_weeks[$bucket]=1; action=keep; fi
        elif ((age_days <= monthly_months * 31)); then
            bucket="$(date -u -d "@$epoch" +%Y-%m)"
            if [[ -z "${kept_months[$bucket]:-}" ]]; then kept_months[$bucket]=1; action=keep; fi
        fi

        if [[ "$action" == keep ]]; then
            echo "KEEP   $entry"
        elif ((apply_prune)); then
            [[ "$(dirname "$(cd "$(dirname "$entry")" && pwd -P)/$(basename "$entry")")" == "$root" ]] || die "prune target escaped backup root"
            [[ "$(basename "$entry")" =~ ^timebank-[0-9]{8}T[0-9]{6}Z$ ]] || die "unsafe prune target"
            echo "DELETE $entry"
            rm -rf -- "$entry"
        else
            echo "WOULD DELETE $entry"
        fi
    done
    ((apply_prune)) || echo "Dry run only. Re-run with --apply after reviewing every target."
}

restore_drill_cleanup() {
    local status=$?
    set +e
    if ((${#active_compose[@]} > 0)); then
        if ((status != 0)); then
            "${active_compose[@]}" logs --no-color db-restore-drill recovery-app recovery-admin >&2 || true
        fi
        "${active_compose[@]}" rm --stop --force --volumes recovery-app recovery-admin db-restore-drill >/dev/null 2>&1 || true
    fi
    return "$status"
}

restore_drill() {
    [[ -n "$backup_set" ]] || die "restore-drill requires --backup-set"
    need_command sha256sum
    build_compose
    local resolved report timestamp started_epoch finished_epoch duration source_db restore_user restore_db
    local expected_migrations restored_migrations admin_count running_count registration_email registration_response settlement_cutoff
    local expected_public_image expected_admin_image restored_public_image restored_admin_image public_image_match admin_image_match
    local backup_postgres_version restore_postgres_version dump_bytes available_kib required_kib
    local login_response public_token admin_email drill_admin_password admin_login_trace admin_cookie
    resolved="$(validate_backup_set "$backup_set")"
    timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
    if [[ -z "$report_dir" ]]; then
        report_dir="$repo_root/artifacts/database-recovery/$timestamp"
    fi
    report="$(absolute_directory "$report_dir")"
    started_epoch="$(date -u +%s)"

    export RESTORE_DRILL_POSTGRES_USER="${RESTORE_DRILL_POSTGRES_USER:-timebank_restore}"
    export RESTORE_DRILL_POSTGRES_DB="${RESTORE_DRILL_POSTGRES_DB:-timebank_restore_drill}"
    export RESTORE_DRILL_POSTGRES_PASSWORD="${RESTORE_DRILL_POSTGRES_PASSWORD:-$(od -An -N 24 -tx1 /dev/urandom | tr -d ' \n')}"
    export RESTORE_DRILL_JWT_SECRET="${RESTORE_DRILL_JWT_SECRET:-$(od -An -N 32 -tx1 /dev/urandom | tr -d ' \n')}"
    restore_user="$RESTORE_DRILL_POSTGRES_USER"
    restore_db="$RESTORE_DRILL_POSTGRES_DB"
    source_db="$(manifest_value "$resolved/manifest.txt" database_name)"

    active_compose=("${compose[@]}" --profile recovery)
    trap restore_drill_cleanup EXIT
    "${active_compose[@]}" rm --stop --force --volumes recovery-app recovery-admin db-restore-drill >/dev/null 2>&1 || true
    echo "Starting isolated restore target for backup $(basename "$resolved")..."
    "${active_compose[@]}" up -d db-restore-drill
    wait_for_health db-restore-drill 120

    backup_postgres_version="$(manifest_value "$resolved/manifest.txt" postgres_version)"
    restore_postgres_version="$("${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" -Atqc 'SHOW server_version')"
    [[ "${restore_postgres_version%%.*}" == "${backup_postgres_version%%.*}" ]] \
        || die "restore PostgreSQL major version $restore_postgres_version does not match backup version $backup_postgres_version"
    dump_bytes="$(manifest_value "$resolved/manifest.txt" dump_bytes)"
    validate_uint dump_bytes "$dump_bytes"
    available_kib="$("${active_compose[@]}" exec -T db-restore-drill df -Pk /var/lib/postgresql/data | awk 'NR == 2 {print $4}')"
    validate_uint restore-available-kib "$available_kib"
    required_kib=$(((dump_bytes + 1023) / 1024))
    ((available_kib > required_kib)) || die "restore target has less free space than the compressed dump size; increase RESTORE_DRILL_TMPFS_SIZE"

    "${active_compose[@]}" exec -T db-restore-drill pg_restore \
        -U "$restore_user" -d "$restore_db" --no-owner --no-acl --exit-on-error \
        <"$resolved/database.dump"

    cut -f1 "$resolved/migrations.tsv" >"$report/expected-migrations.txt"
    "${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" -Atqc \
        'SELECT name FROM schema_migrations ORDER BY name' >"$report/restored-migrations.txt"
    expected_migrations="$report/expected-migrations.txt"
    restored_migrations="$report/restored-migrations.txt"
    diff -u "$expected_migrations" "$restored_migrations" >"$report/migration-diff.txt" || die "restored migration list does not match the backup manifest"

    "${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" \
        <"$repo_root/scripts/validate_restored_database.sql" >"$report/database-validation.txt"
    running_count="$("${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" -Atqc "SELECT count(*) FROM time_bank_states WHERE mode IN ('working','playing')")"
    settlement_cutoff="$(manifest_value "$resolved/manifest.txt" snapshot_window_started_at_utc)"
    if ((running_count > 0)); then
        "${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" \
            -v recovery_cutoff="$settlement_cutoff" \
            <"$repo_root/scripts/settle_restored_time_banks.sql" >"$report/time-bank-settlement.txt"
        "${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" \
            <"$repo_root/scripts/validate_restored_database.sql" >"$report/database-validation-after-settlement.txt"
        [[ "$("${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" -Atqc "SELECT count(*) FROM time_bank_states WHERE mode IN ('working','playing')")" == 0 ]] \
            || die "restore-drill HabitReserve settlement left running timers"
    fi

    echo "Starting isolated public service against the restored database..."
    "${active_compose[@]}" up -d recovery-app
    wait_for_health recovery-app 120
    expected_public_image="$(manifest_value "$resolved/manifest.txt" public_image_id)"
    restored_public_image="$(docker inspect --format '{{.Image}}' "$("${active_compose[@]}" ps -q recovery-app)")"
    public_image_match=unavailable
    if [[ -n "$expected_public_image" && "$expected_public_image" != unavailable ]]; then
        [[ "$restored_public_image" == "$expected_public_image" ]] || die "recovery public image does not match the image recorded by the backup"
        public_image_match=passed
    fi
    [[ "$("${active_compose[@]}" exec -T recovery-app wget -q -O - http://127.0.0.1:8080/health)" == OK ]] || die "restored public-service health check failed"
    "${active_compose[@]}" exec -T recovery-app wget -q -O /dev/null http://127.0.0.1:8080/leaderboard || die "restored public read smoke test failed"
    registration_email="recovery-drill-$timestamp-$$@example.invalid"
    registration_response="$("${active_compose[@]}" exec -T recovery-app wget -q -O - \
        --header='Content-Type: application/json' --header='X-TimeBank-Browser: 1' \
        --post-data="{\"email\":\"$registration_email\",\"username\":\"Recovery Drill $timestamp\",\"password\":\"RecoveryDrill-Only-42!\",\"password_confirmation\":\"RecoveryDrill-Only-42!\"}" \
        http://127.0.0.1:8080/api/register)"
    [[ "$registration_response" == *'"user"'* ]] || die "restored public write smoke test failed"
    login_response="$("${active_compose[@]}" exec -T recovery-app wget -q -O - \
        --header='Content-Type: application/json' --header='X-TimeBank-Browser: 1' \
        --post-data="{\"email\":\"$registration_email\",\"password\":\"RecoveryDrill-Only-42!\"}" \
        http://127.0.0.1:8080/api/login)"
    public_token="$(printf '%s' "$login_response" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')"
    [[ -n "$public_token" ]] || die "restored public authentication smoke test failed"
    for endpoint in /api/me /api/time-bank /api/dms /api/announcements; do
        "${active_compose[@]}" exec -T recovery-app wget -q -O /dev/null \
            --header="Authorization: Bearer $public_token" "http://127.0.0.1:8080$endpoint" \
            || die "restored authenticated read smoke test failed for $endpoint"
    done

    admin_count="$("${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" -Atqc 'SELECT count(*) FROM admin_users')"
    admin_image_match=unavailable
    if ((admin_count > 0)); then
        echo "Starting isolated admin service against the restored database..."
        "${active_compose[@]}" up -d recovery-admin
        wait_for_health recovery-admin 120
        expected_admin_image="$(manifest_value "$resolved/manifest.txt" admin_image_id)"
        restored_admin_image="$(docker inspect --format '{{.Image}}' "$("${active_compose[@]}" ps -q recovery-admin)")"
        if [[ -n "$expected_admin_image" && "$expected_admin_image" != unavailable ]]; then
            [[ "$restored_admin_image" == "$expected_admin_image" ]] || die "recovery admin image does not match the image recorded by the backup"
            admin_image_match=passed
        fi
        [[ "$("${active_compose[@]}" exec -T recovery-admin wget -q -O - http://127.0.0.1:8081/health)" == OK ]] || die "restored admin-service health check failed"
        admin_email="$("${active_compose[@]}" exec -T db-restore-drill psql -X -U "$restore_user" -d "$restore_db" -Atqc 'SELECT email FROM admin_users WHERE disabled_at IS NULL ORDER BY id LIMIT 1')"
        [[ -n "$admin_email" ]] || die "restore contains administrators but none can be used for the authentication drill"
        drill_admin_password='RecoveryDrill-Admin-Only-42!'
        "${active_compose[@]}" run --rm --no-deps \
            -e "ADMIN_BOOTSTRAP_EMAIL=$admin_email" -e "ADMIN_BOOTSTRAP_PASSWORD=$drill_admin_password" \
            recovery-admin reset-password >/dev/null
        admin_login_trace="$("${active_compose[@]}" exec -T recovery-admin wget -S -O - \
            --header='Content-Type: application/json' \
            --post-data="{\"email\":\"$admin_email\",\"password\":\"$drill_admin_password\"}" \
            http://127.0.0.1:8081/api/session 2>&1)"
        [[ "$admin_login_trace" == *'"administrator"'* ]] || die "restored admin authentication smoke test failed"
        admin_cookie="$(printf '%s\n' "$admin_login_trace" | sed -n 's/.*[Ss]et-[Cc]ookie: timebank_admin_session=\([^;[:space:]]*\).*/\1/p' | head -n 1)"
        [[ -n "$admin_cookie" ]] || die "restored admin login did not set a session cookie"
        "${active_compose[@]}" exec -T recovery-admin wget -q -O /dev/null \
            --header="Cookie: timebank_admin_session=$admin_cookie" \
            http://127.0.0.1:8081/api/account-cleanup/preview \
            || die "restored cleanup-preview smoke test failed"
        admin_result=passed
    else
        admin_result="skipped-no-administrator-in-source"
    fi

    finished_epoch="$(date -u +%s)"
    duration=$((finished_epoch - started_epoch))
    cat >"$report/drill-summary.txt" <<EOF
drill_completed_at_utc=$(date -u +%Y-%m-%dT%H:%M:%SZ)
drill_completed_epoch=$finished_epoch
backup_set=$(basename "$resolved")
backup_checksums_sha256=$(sha256sum "$resolved/SHA256SUMS" | awk '{print $1}')
source_database=$source_db
restore_database=$restore_db
backup_postgres_version=$backup_postgres_version
restore_postgres_version=$restore_postgres_version
checksum=passed
migration_match=passed
database_invariants=passed
public_health=passed
public_image_match=$public_image_match
public_read=passed
public_safe_write=passed
public_authentication=passed
public_time_bank_read=passed
public_messages_read=passed
public_announcements_read=passed
admin_health=$admin_result
admin_image_match=$admin_image_match
admin_authentication=$admin_result
cleanup_preview=$admin_result
running_time_banks_at_restore=$running_count
drill_settlement_cutoff_utc=$settlement_cutoff
drill_time_bank_settlement=passed
duration_seconds=$duration
destructive_execution_enabled=false
reviewer=RECORD_MANUALLY
accepted_rpo=RECORD_MANUALLY
accepted_rto=RECORD_MANUALLY
next_drill_due_utc=RECORD_MANUALLY
EOF
    chmod 0600 "$report"/*
    echo "Restore drill passed in $duration second(s). Evidence: $report"
    if ((running_count > 0)); then
        echo "Warning: $running_count timer(s) were running at the backup boundary. A real recovery must choose and record a settlement cutoff before reopening writes."
    fi
    echo "The isolated restore containers are now being removed."
}

command_name="${1:-}"
[[ -n "$command_name" ]] || { usage; exit 2; }
if [[ "$command_name" == -h || "$command_name" == --help ]]; then
    usage
    exit 0
fi
shift

backup_dir=""
backup_set=""
report_dir=""
report_root=""
env_file=""
project_name=""
max_age_hours=""
recent_hours="${DATABASE_BACKUP_RECENT_HOURS:-48}"
daily_days="${DATABASE_BACKUP_DAILY_DAYS:-14}"
weekly_weeks="${DATABASE_BACKUP_WEEKLY_WEEKS:-8}"
monthly_months="${DATABASE_BACKUP_MONTHLY_MONTHS:-12}"
apply_prune=0
declare -a compose=()
declare -a active_compose=()
partial_backup_dir=""

while (($#)); do
    case "$1" in
        --backup-dir) backup_dir="${2:?missing value for --backup-dir}"; shift 2 ;;
        --backup-set) backup_set="${2:?missing value for --backup-set}"; shift 2 ;;
        --report-dir) report_dir="${2:?missing value for --report-dir}"; shift 2 ;;
        --report-root) report_root="${2:?missing value for --report-root}"; shift 2 ;;
        --env-file) env_file="${2:?missing value for --env-file}"; shift 2 ;;
        --project-name) project_name="${2:?missing value for --project-name}"; shift 2 ;;
        --max-age-hours) max_age_hours="${2:?missing value for --max-age-hours}"; shift 2 ;;
        --recent-hours) recent_hours="${2:?missing value for --recent-hours}"; shift 2 ;;
        --daily-days) daily_days="${2:?missing value for --daily-days}"; shift 2 ;;
        --weekly-weeks) weekly_weeks="${2:?missing value for --weekly-weeks}"; shift 2 ;;
        --monthly-months) monthly_months="${2:?missing value for --monthly-months}"; shift 2 ;;
        --apply) apply_prune=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) die "unknown argument: $1" ;;
    esac
done

case "$command_name" in
    backup) backup_database ;;
    status) status_backups ;;
    prune) prune_backups ;;
    restore-drill) restore_drill ;;
    drill-status) status_drills ;;
    *) usage; die "unknown command: $command_name" ;;
esac
