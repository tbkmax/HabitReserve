#!/usr/bin/env bash
set -Eeuo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

env_file=""
project_name=""
output_dir="${CONTAINER_SCAN_DIR:-$repo_root/artifacts/container-scan/$(date -u +%Y%m%dT%H%M%SZ)}"
prepare_images=1
gate_repository_images_only=0
temporary_env_file=""

while (($#)); do
    case "$1" in
        --env-file)
            env_file="${2:?missing value for --env-file}"
            shift 2
            ;;
        --project-name)
            project_name="${2:?missing value for --project-name}"
            shift 2
            ;;
        --output-dir)
            output_dir="${2:?missing value for --output-dir}"
            shift 2
            ;;
        --skip-prepare)
            prepare_images=0
            shift
            ;;
        --gate-repository-images-only)
            gate_repository_images_only=1
            shift
            ;;
        *)
            echo "unknown argument: $1" >&2
            exit 2
            ;;
    esac
done

command -v docker >/dev/null 2>&1 || {
    echo "docker is required" >&2
    exit 1
}
docker compose version >/dev/null

if [[ -z "$env_file" ]]; then
    temporary_env_file="$(mktemp -t timebank-container-scan.XXXXXX)"
    cat >"$temporary_env_file" <<EOF
POSTGRES_USER=scan_only
POSTGRES_PASSWORD=scan_only_not_used
POSTGRES_DB=scan_only
JWT_SECRET=scan-only-secret-not-used-0000000000000000
GRAFANA_ADMIN_PASSWORD=scan-only-grafana-password-000000000000 # gitleaks:allow
TLS_CERTS_DIR="$repo_root/deploy/nginx/certs"
HABITRESERVE_IMAGE_TAG=scan
EOF
    chmod 0600 "$temporary_env_file"
    env_file="$temporary_env_file"
fi

cleanup() {
    if [[ -n "$temporary_env_file" && -f "$temporary_env_file" ]]; then
        rm -f -- "$temporary_env_file"
    fi
}
trap cleanup EXIT

compose=(docker compose)
compose+=(--env-file "$env_file")
if [[ -n "$project_name" ]]; then
    compose+=(--project-name "$project_name")
fi
compose+=(--profile tools)

mkdir -p "$output_dir"
output_dir="$(cd "$output_dir" && pwd)"
scan_cache_dir="${TRIVY_CACHE_DIR:-$repo_root/artifacts/trivy-cache}"
mkdir -p "$scan_cache_dir/tmp"
scan_cache_dir="$(cd "$scan_cache_dir" && pwd)"

if ((prepare_images)); then
    "${compose[@]}" build --pull app admin proxy admin-proxy db tls-init certgen
    "${compose[@]}" pull prometheus alertmanager grafana blackbox-exporter node-exporter postgres-exporter mailpit
fi

mapfile -t image_refs < <("${compose[@]}" config --images | sort -u)
if ((${#image_refs[@]} == 0)); then
    echo "Compose did not report any images to scan." >&2
    exit 1
fi

trivy_image='aquasec/trivy:0.74.0@sha256:62b1e65e8869bc4b4c6aa4fa2b21595256c7c2f6018a9d9ad61caf87187c1969'
host_uid="$(id -u)"
host_gid="$(id -g)"
gate_failed=0
repository_images_scanned=0
index=0

for image_ref in "${image_refs[@]}"; do
    index=$((index + 1))
    safe_name="$(printf '%s' "$image_ref" | tr -c 'A-Za-z0-9_.-' '_')"
    safe_name="${safe_name:0:100}"
    archive="$output_dir/${index}-${safe_name}.tar"
    report="$output_dir/${index}-${safe_name}.json"

    echo "Saving $image_ref for scanner isolation..."
    docker image save --output "$archive" "$image_ref"

    echo "Writing complete vulnerability report for $image_ref..."
    docker run --rm \
        --user "$host_uid:$host_gid" \
        --read-only \
        --cap-drop ALL \
        --security-opt no-new-privileges:true \
        --tmpfs /tmp:rw,noexec,nosuid,nodev,size=64m \
        --env TMPDIR=/cache/tmp \
        --volume "$scan_cache_dir:/cache" \
        --volume "$output_dir:/work" \
        "$trivy_image" image \
        --cache-dir /cache \
        --scanners vuln \
        --format json \
        --output "/work/$(basename "$report")" \
        --input "/work/$(basename "$archive")"

    echo "Applying the fixable HIGH/CRITICAL and end-of-life gate to $image_ref..."
    exit_code=1
    exit_on_eol=1
    if ((gate_repository_images_only)); then
        case "$image_ref" in
            habitreserve-public:*|habitreserve-admin:*|habitreserve-proxy:*|habitreserve-db:*|habitreserve-tls-init:*|habitreserve-certgen:*)
                repository_images_scanned=$((repository_images_scanned + 1))
                ;;
            *)
                exit_code=0
                exit_on_eol=0
                echo "::warning::Third-party image $image_ref is scanned but does not block this repository's release. Review $report."
                ;;
        esac
    fi
    if ! docker run --rm \
        --user "$host_uid:$host_gid" \
        --read-only \
        --cap-drop ALL \
        --security-opt no-new-privileges:true \
        --tmpfs /tmp:rw,noexec,nosuid,nodev,size=64m \
        --env TMPDIR=/cache/tmp \
        --volume "$scan_cache_dir:/cache" \
        --volume "$output_dir:/work:ro" \
        "$trivy_image" image \
        --cache-dir /cache \
        --scanners vuln \
        --severity HIGH,CRITICAL \
        --ignore-unfixed \
        --exit-on-eol "$exit_on_eol" \
        --exit-code "$exit_code" \
        --input "/work/$(basename "$archive")"; then
        gate_failed=1
    fi

    rm -f -- "$archive"
done

echo "Vulnerability reports: $output_dir"
if ((gate_repository_images_only && repository_images_scanned != 6)); then
    echo "Expected to scan all six repository-built images; scanned $repository_images_scanned." >&2
    exit 1
fi
if ((gate_failed)); then
    echo "One or more images failed the vulnerability gate." >&2
    exit 1
fi

if ((gate_repository_images_only)); then
    echo "All repository-built images passed the vulnerability gate. Third-party reports require review."
else
    echo "All images passed the vulnerability gate."
fi
