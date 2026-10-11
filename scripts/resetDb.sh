#!/usr/bin/env bash
set -euo pipefail

# Development-only reset of the configured Compose database. Keep the proxy
# TLS volume and the PostgreSQL volume; clear only the application schema.
cd "$(dirname "${BASH_SOURCE[0]}")/.."

if [[ ${1:-} != "--yes" ]]; then
    printf 'This deletes ALL HabitReserve data in the configured Compose database. Type RESET to continue: ' >&2
    read -r confirmation
    [[ "$confirmation" == RESET ]] || { echo 'Cancelled.' >&2; exit 1; }
fi

if docker info >/dev/null 2>&1; then
    compose=(docker compose)
elif command -v sudo >/dev/null 2>&1; then
    compose=(sudo docker compose)
else
    echo 'Docker access is required. Run with a Docker-enabled user or sudo.' >&2
    exit 1
fi

"${compose[@]}" config --quiet
owner_email=${ADMIN_BOOTSTRAP_EMAIL:-}
owner_password=${ADMIN_BOOTSTRAP_PASSWORD:-}
if [[ -f .env ]]; then
    [[ -n "$owner_email" ]] || owner_email=$(sed -n 's/^ADMIN_BOOTSTRAP_EMAIL=//p' .env | tail -n 1)
    [[ -n "$owner_password" ]] || owner_password=$(sed -n 's/^ADMIN_BOOTSTRAP_PASSWORD=//p' .env | tail -n 1)
fi
if [[ "$owner_email" != *@* || ${#owner_password} -lt 16 ]]; then
    echo 'Initial admin credentials are missing. Run python3 scripts/generate_env.py --update before resetting.' >&2
    exit 1
fi
"${compose[@]}" stop proxy admin-proxy admin admin-init app
"${compose[@]}" rm -f admin-init
"${compose[@]}" up -d --wait db
"${compose[@]}" exec -T db sh -eu -c 'exec psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' <<'SQL'
DROP SCHEMA IF EXISTS public CASCADE;
CREATE SCHEMA public AUTHORIZATION CURRENT_USER;
GRANT USAGE ON SCHEMA public TO PUBLIC;
SQL
"${compose[@]}" stop db
echo 'Database cleared. Run docker compose up -d --build to apply migrations and initialize the owner again.'
