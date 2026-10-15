#!/usr/bin/env bash
set -Eeuo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$repo_root"

if [[ "$(uname -s)" != Linux ]]; then
    echo "The database recovery integration test must run on Linux." >&2
    exit 1
fi
command -v docker >/dev/null 2>&1 || { echo "docker is required" >&2; exit 1; }
docker compose version >/dev/null
docker info >/dev/null

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
project_name="timebank-recovery-test-${timestamp,,}-$$"
temporary_dir="$(mktemp -d -t timebank-recovery-test.XXXXXX)"
case "$temporary_dir" in
    /tmp/timebank-recovery-test.*|/var/tmp/timebank-recovery-test.*) ;;
    *) echo "unexpected temporary directory: $temporary_dir" >&2; exit 1 ;;
esac
env_file="$temporary_dir/test.env"
backup_dir="$temporary_dir/backups"
report_root="$temporary_dir/reports"
report_dir="$report_root/$timestamp"
mkdir -p "$backup_dir" "$report_dir"

random_hex() {
    od -An -N "${1:?byte count required}" -tx1 /dev/urandom | tr -d ' \n'
}

select_public_network() {
    local third_octet candidate probe_name
    probe_name="${project_name}-subnet-probe"
    for ((third_octet = 250; third_octet >= 200; third_octet--)); do
        candidate="10.253.${third_octet}.0/24"
        if docker network create --driver bridge --subnet "$candidate" "$probe_name" >/dev/null 2>&1; then
            docker network rm "$probe_name" >/dev/null
            public_network_subnet="$candidate"
            public_proxy_ip="10.253.${third_octet}.2"
            public_app_ip="10.253.${third_octet}.3"
            public_dynamic_ip_range="10.253.${third_octet}.128/25"
            return 0
        fi
    done
    echo "could not find a non-overlapping Docker subnet for the recovery test" >&2
    return 1
}

select_public_network

cat >"$env_file" <<EOF
PUBLIC_NETWORK_SUBNET=$public_network_subnet
PUBLIC_PROXY_IP=$public_proxy_ip
PUBLIC_APP_IP=$public_app_ip
PUBLIC_DYNAMIC_IP_RANGE=$public_dynamic_ip_range
POSTGRES_USER=recovery_test
POSTGRES_PASSWORD=$(random_hex 24)
POSTGRES_DB=recovery_test
JWT_SECRET=$(random_hex 32)
GRAFANA_ADMIN_PASSWORD=$(random_hex 24)
HABITRESERVE_IMAGE_TAG=recovery-test-${timestamp,,}
ADMIN_ENABLE_PERMANENT_DELETE=false
ACCOUNT_CLEANUP_EXECUTION_ENABLED=false
RESTORE_DRILL_TMPFS_SIZE=512m
EOF
chmod 0600 "$env_file"

compose=(docker compose --env-file "$env_file" --project-name "$project_name")

cleanup() {
    local status=$?
    set +e
    if ((status != 0)); then
        "${compose[@]}" --profile recovery ps --all >&2 || true
        "${compose[@]}" --profile recovery logs --no-color >&2 || true
    fi
    if [[ "$project_name" == timebank-recovery-test-* ]]; then
        "${compose[@]}" --profile recovery down --volumes --remove-orphans >/dev/null 2>&1 || true
    fi
    if [[ "$temporary_dir" == /tmp/timebank-recovery-test.* || "$temporary_dir" == /var/tmp/timebank-recovery-test.* ]]; then
        rm -rf -- "$temporary_dir"
    fi
    return "$status"
}
trap cleanup EXIT

wait_for_health() {
    local service="${1:?service required}"
    local deadline=$((SECONDS + 180)) container_id state
    while ((SECONDS < deadline)); do
        container_id="$("${compose[@]}" ps -q "$service")"
        if [[ -n "$container_id" ]]; then
            state="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$container_id")"
            [[ "$state" == healthy ]] && return 0
            [[ "$state" == unhealthy || "$state" == exited || "$state" == dead ]] && break
        fi
        sleep 2
    done
    "${compose[@]}" logs --no-color "$service" >&2 || true
    echo "$service did not become healthy" >&2
    return 1
}

echo "Building an isolated source database..."
"${compose[@]}" build app admin db
"${compose[@]}" up -d db app
wait_for_health db
wait_for_health app

db_user=recovery_test
db_name=recovery_test
"${compose[@]}" exec -T db psql -X -v ON_ERROR_STOP=1 -U "$db_user" -d "$db_name" <<'SQL'
WITH inserted_user AS (
    INSERT INTO users (email, password_hash, last_seen_at)
    VALUES ('recovery-user@example.invalid', '$2a$dummy-recovery-hash', CURRENT_TIMESTAMP)
    RETURNING id
), settings AS (
    INSERT INTO user_settings (user_id, display_name, bio, country_code)
    SELECT id, 'Recovery User', 'restore drill', 'US' FROM inserted_user
    RETURNING user_id
), state AS (
    INSERT INTO time_bank_states
        (user_id, balance_seconds, balance_milliseconds, mode, activity_mode,
         activity_elapsed_seconds, activity_elapsed_milliseconds, anchor_at, activity_started_at)
    SELECT user_id, 1800, 1800000, 'working', 'working', 1800, 1800000,
           CURRENT_TIMESTAMP - interval '5 minutes', CURRENT_TIMESTAMP - interval '35 minutes'
    FROM settings
    RETURNING user_id
), session AS (
    INSERT INTO time_bank_sessions
        (user_id, mode, started_at, ended_at, duration_seconds, duration_milliseconds)
    SELECT user_id, 'working', CURRENT_TIMESTAMP - interval '35 minutes',
           CURRENT_TIMESTAMP - interval '5 minutes', 1800, 1800000 FROM state
    RETURNING user_id
), ranking AS (
    INSERT INTO leaderboard_stats
        (user_id, work_seconds, play_seconds, work_milliseconds, play_milliseconds)
    SELECT user_id, 1800, 0, 1800000, 0 FROM session
    RETURNING user_id
), presence AS (
    INSERT INTO user_presence_sessions (user_id, client_id)
    SELECT user_id, 'recovery-client' FROM ranking
    RETURNING user_id
), desktop AS (
    INSERT INTO desktop_sessions (token_hash, user_id, expires_at)
    SELECT decode(repeat('ab', 32), 'hex'), user_id, CURRENT_TIMESTAMP + interval '1 day' FROM presence
    RETURNING user_id
), friendship AS (
    INSERT INTO friendships (user_id, friend_id, requested_by, status)
    SELECT LEAST(desktop.user_id, demo.id), GREATEST(desktop.user_id, demo.id), desktop.user_id, 'accepted'
    FROM desktop CROSS JOIN (SELECT id FROM users WHERE is_demo) demo
    ON CONFLICT (user_id, friend_id) DO UPDATE SET status = 'accepted'
    RETURNING user_id, friend_id
), message AS (
    INSERT INTO direct_messages (sender_id, recipient_id, body, read_at)
    SELECT user_id, friend_id, 'recovery message', CURRENT_TIMESTAMP FROM friendship
    RETURNING id
)
INSERT INTO account_auto_delete_whitelist (user_id, reason)
SELECT inserted_user.id, 'Recovery drill coverage'
FROM inserted_user CROSS JOIN message;

WITH administrator AS (
    INSERT INTO admin_users (email, password_hash, role)
    VALUES ('recovery-owner@example.invalid', '$2a$dummy-admin-hash', 'owner')
    RETURNING id
), admin_session AS (
    INSERT INTO admin_sessions (token_hash, admin_id, csrf_token, expires_at)
    SELECT repeat('a', 64), id, repeat('b', 64), CURRENT_TIMESTAMP + interval '30 minutes'
    FROM administrator
    RETURNING admin_id
), audit AS (
    INSERT INTO admin_audit_events
        (actor_admin_id, actor_label, action, target_type, target_label, result, reason, request_id)
    SELECT admin_id, 'recovery owner', 'recovery.seed', 'database', 'restore drill',
           'success', 'integration coverage', 'recovery-test-request'
    FROM admin_session
    RETURNING actor_admin_id
), announcement AS (
    INSERT INTO system_announcements
        (body, status, publish_at, published_at, created_by)
    SELECT 'Recovery announcement', 'published', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, actor_admin_id
    FROM audit
    RETURNING id
)
INSERT INTO system_announcement_reads (user_id, announcement_id)
SELECT u.id, announcement.id
FROM users u CROSS JOIN announcement
WHERE u.email = 'recovery-user@example.invalid';
SQL

echo "Creating and validating a backup set..."
bash ./scripts/database_recovery.sh backup --backup-dir "$backup_dir" --env-file "$env_file" --project-name "$project_name"
backup_set="$(find "$backup_dir" -mindepth 1 -maxdepth 1 -type d -name 'timebank-*' | head -n 1)"
[[ -n "$backup_set" ]] || { echo "backup set was not created" >&2; exit 1; }
manifest_created_at="$(sed -n 's/^created_at_utc=//p' "$backup_set/manifest.txt")"
manifest_created_epoch="$(sed -n 's/^created_epoch=//p' "$backup_set/manifest.txt")"
[[ -n "$manifest_created_at" && -n "$manifest_created_epoch" ]] || {
    echo "backup manifest is missing its creation timestamp" >&2
    exit 1
}
[[ "$(date -u -d "$manifest_created_at" +%s)" == "$manifest_created_epoch" ]] || {
    echo "backup manifest UTC timestamp and epoch disagree" >&2
    exit 1
}
bash ./scripts/database_recovery.sh status --backup-dir "$backup_dir" --max-age-hours 1

"${compose[@]}" exec -T db psql -X -v ON_ERROR_STOP=1 -U "$db_user" -d "$db_name" \
    -c "DELETE FROM users WHERE email = 'recovery-user@example.invalid'" >/dev/null

echo "Restoring and smoke-testing the isolated copy..."
bash ./scripts/database_recovery.sh restore-drill --backup-set "$backup_set" --report-dir "$report_dir" \
    --env-file "$env_file" --project-name "$project_name"
grep -q '^database_invariants=passed$' "$report_dir/drill-summary.txt"
grep -q '^public_safe_write=passed$' "$report_dir/drill-summary.txt"
grep -q '^admin_health=passed$' "$report_dir/drill-summary.txt"
grep -Eq '^running_time_banks_at_restore=[1-9][0-9]*$' "$report_dir/drill-summary.txt"
bash ./scripts/database_recovery.sh drill-status --report-root "$report_root" --max-age-hours 1

echo "Checking that corrupted backup sets fail closed..."
corrupt_root="$temporary_dir/corrupt"
mkdir -p "$corrupt_root"
corrupt_set="$corrupt_root/timebank-20990101T000000Z"
cp -a -- "$backup_set" "$corrupt_set"
printf 'corrupt' >>"$corrupt_set/database.dump"
if bash ./scripts/database_recovery.sh status --backup-dir "$corrupt_root" --max-age-hours 999999 >/dev/null 2>&1; then
    echo "corrupted backup unexpectedly passed validation" >&2
    exit 1
fi

echo "Checking retention defaults to a dry run..."
bash ./scripts/database_recovery.sh prune --backup-dir "$backup_dir" | grep -q '^KEEP'
[[ -d "$backup_set" ]] || { echo "dry-run pruning removed a backup" >&2; exit 1; }

echo "Checking that missing Compose credentials fail closed..."
missing_env="$temporary_dir/missing.env"
printf 'HABITRESERVE_IMAGE_TAG=recovery-missing-credentials\n' >"$missing_env"
if bash ./scripts/database_recovery.sh backup --backup-dir "$temporary_dir/missing-backup" \
    --env-file "$missing_env" --project-name "${project_name}-missing" >/dev/null 2>&1; then
    echo "backup unexpectedly accepted missing database credentials" >&2
    exit 1
fi

echo "Database recovery integration test passed."
