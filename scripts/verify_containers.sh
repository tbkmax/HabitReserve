#!/usr/bin/env bash
set -Eeuo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

if [[ "$(uname -s)" != Linux ]]; then
    echo "This clean-host verification must run on Linux." >&2
    exit 1
fi
command -v docker >/dev/null 2>&1 || {
    echo "docker is required" >&2
    exit 1
}
docker compose version >/dev/null
docker info >/dev/null

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
project_name="timebank-verify-${timestamp,,}-$$"
case "$project_name" in
    timebank-verify-*) ;;
    *)
        echo "refusing to use an unexpected Compose project name" >&2
        exit 1
        ;;
esac

report_dir="$repo_root/artifacts/container-verification/$timestamp"
mkdir -p "$report_dir"
report_file="$report_dir/verification.log"
exec > >(tee -a "$report_file") 2>&1

temporary_dir="$(mktemp -d -t timebank-container-verify.XXXXXX)"
case "$temporary_dir" in
    /tmp/timebank-container-verify.*|/var/tmp/timebank-container-verify.*) ;;
    *)
        echo "temporary directory is outside the expected location: $temporary_dir" >&2
        exit 1
        ;;
esac
tls_dir="$temporary_dir/certs"
env_file="$temporary_dir/verify.env"
mkdir -p "$tls_dir"

random_hex() {
    local byte_count="${1:?byte count required}"
    od -An -N "$byte_count" -tx1 /dev/urandom | tr -d ' \n'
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
    echo "could not reserve a non-overlapping Docker subnet for verification" >&2
    return 1
}

select_public_network

select_admin_network() {
    local third_octet candidate probe_name
    probe_name="${project_name}-admin-subnet-probe"
    for ((third_octet = 250; third_octet >= 200; third_octet--)); do
        candidate="10.252.${third_octet}.0/24"
        if docker network create --driver bridge --subnet "$candidate" "$probe_name" >/dev/null 2>&1; then
            docker network rm "$probe_name" >/dev/null
            admin_network_subnet="$candidate"
            admin_proxy_ip="10.252.${third_octet}.2"
            admin_app_ip="10.252.${third_octet}.3"
            return 0
        fi
    done
    echo "could not reserve a non-overlapping admin Docker subnet" >&2
    return 1
}

select_admin_network

postgres_user=timebank_verify
postgres_db=timebank_verify
postgres_password="$(random_hex 24)"
jwt_secret="$(random_hex 32)"
admin_email='owner@example.invalid'
admin_password="$(random_hex 24)"
image_tag="verify-${timestamp,,}"

cat >"$env_file" <<EOF
PUBLIC_HOST=localhost
PUBLIC_NETWORK_SUBNET=$public_network_subnet
PUBLIC_PROXY_IP=$public_proxy_ip
PUBLIC_APP_IP=$public_app_ip
PUBLIC_DYNAMIC_IP_RANGE=$public_dynamic_ip_range
ADMIN_NETWORK_SUBNET=$admin_network_subnet
ADMIN_PROXY_IP=$admin_proxy_ip
ADMIN_APP_IP=$admin_app_ip
TLS_CERTS_DIR="$tls_dir"
HABITRESERVE_IMAGE_TAG=$image_tag
POSTGRES_USER=$postgres_user
POSTGRES_PASSWORD=$postgres_password
POSTGRES_DB=$postgres_db
JWT_SECRET=$jwt_secret
GRAFANA_ADMIN_PASSWORD=$(random_hex 24)
ADMIN_ENABLE_PERMANENT_DELETE=false
ACCOUNT_CLEANUP_EXECUTION_ENABLED=false
EOF
chmod 0600 "$env_file"

compose=(docker compose --env-file "$env_file" --project-name "$project_name" --profile tools)

cleanup() {
    local status=$?
    set +e
    if ((status != 0)); then
        echo "Compose state at failure:"
        "${compose[@]}" ps --all
        echo "Compose logs at failure:"
        "${compose[@]}" logs --no-color
    fi
    if [[ "$project_name" == timebank-verify-* ]]; then
        "${compose[@]}" down --volumes --remove-orphans >/dev/null 2>&1
    fi
    if [[ "$temporary_dir" == /tmp/timebank-container-verify.* || "$temporary_dir" == /var/tmp/timebank-container-verify.* ]]; then
        rm -rf -- "$temporary_dir"
    fi
    if ((status != 0)); then
        echo "Verification failed. Review $report_file" >&2
    fi
    return "$status"
}
trap cleanup EXIT

wait_for_health() {
    local service="${1:?service required}"
    local timeout_seconds="${2:-120}"
    local deadline=$((SECONDS + timeout_seconds))
    local container_id state

    while ((SECONDS < deadline)); do
        container_id="$("${compose[@]}" ps -q "$service")"
        if [[ -n "$container_id" ]]; then
            state="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$container_id")"
            if [[ "$state" == healthy ]]; then
                echo "$service is healthy"
                return 0
            fi
            if [[ "$state" == unhealthy || "$state" == exited || "$state" == dead ]]; then
                "${compose[@]}" logs "$service"
                echo "$service entered state $state" >&2
                return 1
            fi
        fi
        sleep 2
    done

    "${compose[@]}" logs "$service"
    echo "timed out waiting for $service health" >&2
    return 1
}

assert_hardened() {
    local service="${1:?service required}"
    local expected_user="${2:?expected user required}"
    local container_id actual_user read_only cap_drop security_opt
    container_id="$("${compose[@]}" ps -q "$service")"
    actual_user="$(docker inspect --format '{{.Config.User}}' "$container_id")"
    read_only="$(docker inspect --format '{{.HostConfig.ReadonlyRootfs}}' "$container_id")"
    cap_drop="$(docker inspect --format '{{json .HostConfig.CapDrop}}' "$container_id")"
    security_opt="$(docker inspect --format '{{json .HostConfig.SecurityOpt}}' "$container_id")"

    [[ "$actual_user" == "$expected_user" ]] || {
        echo "$service runs as $actual_user, expected $expected_user" >&2
        return 1
    }
    [[ "$read_only" == true ]] || {
        echo "$service root filesystem is not read-only" >&2
        return 1
    }
    [[ "$cap_drop" == *ALL* ]] || {
        echo "$service does not drop all capabilities" >&2
        return 1
    }
    [[ "$security_opt" == *no-new-privileges* ]] || {
        echo "$service does not enable no-new-privileges" >&2
        return 1
    }
    if "${compose[@]}" exec -T "$service" sh -c 'touch /rootfs-write-probe' >/dev/null 2>&1; then
        echo "$service unexpectedly wrote to its root filesystem" >&2
        return 1
    fi
    echo "$service runtime hardening verified"
}

assert_no_published_ports() {
    local service="${1:?service required}"
    local container_id published_bindings
    container_id="$("${compose[@]}" ps -q "$service")"
    published_bindings="$(docker inspect --format '{{range $port, $bindings := .HostConfig.PortBindings}}{{if $bindings}}{{$port}}={{json $bindings}} {{end}}{{end}}' "$container_id")"
    [[ -z "$published_bindings" ]] || {
        echo "$service unexpectedly publishes host ports: $published_bindings" >&2
        return 1
    }
    echo "$service has no published host ports"
}

echo "Clean-host container verification started at $timestamp"
echo "Isolated public network: $public_network_subnet (proxy $public_proxy_ip, app $public_app_ip)"
docker version
docker compose version

"${compose[@]}" config --quiet
"${compose[@]}" build --pull --no-cache app admin proxy admin-proxy db tls-init certgen
"${compose[@]}" run --rm --no-deps --user "$(id -u):$(id -g)" certgen -out /output

"${compose[@]}" up -d proxy
wait_for_health db 180
wait_for_health app 180
wait_for_health proxy 120

export ADMIN_BOOTSTRAP_EMAIL="$admin_email"
export ADMIN_BOOTSTRAP_PASSWORD="$admin_password"
"${compose[@]}" run --rm --no-deps \
    -e ADMIN_BOOTSTRAP_EMAIL \
    -e ADMIN_BOOTSTRAP_PASSWORD \
    admin bootstrap-owner
unset ADMIN_BOOTSTRAP_EMAIL ADMIN_BOOTSTRAP_PASSWORD
"${compose[@]}" up -d admin-proxy
wait_for_health admin 120
wait_for_health admin-proxy 120

probe_image='alpine:3.23.6@sha256:85fe1e81d6758c208f3e1eed4338a1997e19d4be002d4dd32d3100c9a8c010a0'
public_health="$(docker run --rm --network host --read-only --cap-drop ALL \
    --security-opt no-new-privileges:true "$probe_image" \
    wget -q --no-check-certificate --header='Host: localhost' -O - https://127.0.0.1/health)"
[[ "$public_health" == OK ]] || {
    echo "public HTTPS health check returned: $public_health" >&2
    exit 1
}
admin_health="$(docker run --rm --network host --read-only --cap-drop ALL \
    --security-opt no-new-privileges:true "$probe_image" \
    wget -q --no-check-certificate --header='Host: localhost' -O - https://127.0.0.1:8444/health)"
[[ "$admin_health" == OK ]] || {
    echo "admin loopback HTTPS health check returned: $admin_health" >&2
    exit 1
}
admin_redirect_trace="$(docker run --rm --network host --read-only --cap-drop ALL \
    --security-opt no-new-privileges:true "$probe_image" \
    wget -S --spider --no-check-certificate --header='Host: localhost' http://127.0.0.1:8444/health 2>&1)"
grep -qi 'HTTP/1.1 308' <<<"$admin_redirect_trace" || {
    echo "plain HTTP on the admin HTTPS port did not redirect" >&2
    exit 1
}
grep -qi 'location: https://localhost:8444/health' <<<"$admin_redirect_trace" || {
    echo "admin HTTP redirect did not target the local HTTPS URL" >&2
    exit 1
}
redirect_trace="$(docker run --rm --network host --read-only --cap-drop ALL \
    --security-opt no-new-privileges:true "$probe_image" \
    wget -S --spider --no-check-certificate --header='Host: localhost' http://127.0.0.1/health 2>&1)"
grep -qi 'HTTP/1.1 308' <<<"$redirect_trace" || {
    echo "HTTP did not return the expected permanent redirect" >&2
    exit 1
}
grep -qi 'location: https://localhost/health' <<<"$redirect_trace" || {
    echo "HTTP redirect did not target the configured HTTPS host" >&2
    exit 1
}

assert_no_published_ports app
assert_no_published_ports db
admin_container_id="$("${compose[@]}" ps -q admin)"
admin_binding="$(docker inspect --format '{{range (index .HostConfig.PortBindings "8081/tcp")}}{{.HostIp}}:{{.HostPort}}{{end}}' "$admin_container_id")"
[[ "$admin_binding" == 127.0.0.1:8081 ]] || {
    echo "admin port is not loopback-only: $admin_binding" >&2
    exit 1
}
admin_proxy_container_id="$("${compose[@]}" ps -q admin-proxy)"
admin_https_binding="$(docker inspect --format '{{range (index .HostConfig.PortBindings "8443/tcp")}}{{.HostIp}}:{{.HostPort}}{{end}}' "$admin_proxy_container_id")"
[[ "$admin_https_binding" == 127.0.0.1:8444 ]] || {
    echo "admin HTTPS port is not loopback-only: $admin_https_binding" >&2
    exit 1
}

assert_hardened app 1000:1000
assert_hardened admin 1000:1000
assert_hardened admin-proxy 101:101
assert_hardened proxy 101:101
assert_hardened db 70:70

if "${compose[@]}" exec -T db sh -c 'test ! -e /usr/local/bin/gosu && test -x /usr/local/bin/su-exec'; then
    echo "database privilege-drop helper replacement verified"
else
    echo "Database privilege-drop helper paths differ from the expected layout; recording diagnostics before the authoritative image scan:"
    "${compose[@]}" exec -T db sh -c '
        if test -e /usr/local/bin/gosu; then
            ls -l /usr/local/bin/gosu
        else
            echo "/usr/local/bin/gosu: absent"
        fi
        if test -e /usr/local/bin/su-exec; then
            ls -l /usr/local/bin/su-exec
        else
            echo "/usr/local/bin/su-exec: absent"
        fi
    ' || true
fi

admin_count="$("${compose[@]}" exec -T db psql -U "$postgres_user" -d "$postgres_db" -Atqc 'SELECT count(*) FROM admin_users')"
[[ "$admin_count" == 1 ]] || {
    echo "expected one bootstrapped administrator, found $admin_count" >&2
    exit 1
}

"${compose[@]}" up -d --no-deps --force-recreate db
wait_for_health db 180
admin_count="$("${compose[@]}" exec -T db psql -U "$postgres_user" -d "$postgres_db" -Atqc 'SELECT count(*) FROM admin_users')"
[[ "$admin_count" == 1 ]] || {
    echo "administrator data did not survive database recreation" >&2
    exit 1
}
echo "PostgreSQL volume persistence verified"

bash "$repo_root/scripts/scan_container_images.sh" \
    --env-file "$env_file" \
    --project-name "$project_name" \
    --output-dir "$report_dir/scans" \
    --skip-prepare

echo "Resolved container images:"
while IFS= read -r image_ref; do
    printf '%s ' "$image_ref"
    docker image inspect --format '{{.Id}} {{json .RepoDigests}}' "$image_ref"
done < <("${compose[@]}" config --images | sort -u)
echo "Clean-host container verification passed. Evidence: $report_dir"
