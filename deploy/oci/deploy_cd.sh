#!/usr/bin/env bash
# Run from the systemd timer on the already bootstrapped Oracle VM.
set -Eeuo pipefail
umask 077
cd /opt/habitreserve
exec 9>/opt/habitreserve/bootstrap.lock
flock -n 9 || { echo 'Bootstrap or deployment is already running.' >&2; exit 1; }
test -f bootstrap.complete && test -f activation.complete || {
  echo 'Bootstrap and HTTPS activation must finish first.' >&2; exit 1;
}
repo=$(cat /etc/habitreserve-cd-repo)
[[ "$repo" =~ ^[a-z0-9_.-]+/[a-z0-9_.-]+$ ]] || exit 1
secret_ocid=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["ghcr_secret_ocid"])')
registry_user=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["ghcr_username"])')
[[ -n "$secret_ocid" && -n "$registry_user" ]] || {
  echo 'Vault-backed GHCR credentials are required for CD.' >&2; exit 1;
}
export DOCKER_CONFIG
DOCKER_CONFIG=$(mktemp -d /run/habitreserve-cd.XXXXXX)
candidate_env=''
cleanup() {
  if [[ -n "$candidate_env" ]]; then rm -f -- "$candidate_env"; fi
  rm -rf -- "$DOCKER_CONFIG"
}
trap cleanup EXIT
/opt/habitreserve/oci-sdk/bin/python registry_login.py --instance \
  --secret-ocid "$secret_ocid" --username "$registry_user"
pointer="ghcr.io/${repo}-admin:production"
docker pull "$pointer"
revision=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$pointer")
[[ "$revision" =~ ^[a-f0-9]{40}$ ]] || {
  echo 'Production image has no valid commit revision.' >&2; exit 1;
}
if [[ -f cd-applied.sha && $(cat cd-applied.sha) == "$revision" ]]; then
  echo "Already running $revision"
  exit 0
fi
if [[ -f cd-failed.sha && $(cat cd-failed.sha) == "$revision" ]]; then
  echo "Skipping previously failed deployment $revision; promote another commit or remove cd-failed.sha after repair." >&2
  exit 1
fi
refs=()
for component in public admin; do
  image="ghcr.io/${repo}-${component}:sha-${revision}"
  docker pull "$image"
  label=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$image")
  [[ "$label" == "$revision" ]] || { echo "Revision mismatch for $component" >&2; exit 1; }
  digest_ref=$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$image" |
    awk -v prefix="ghcr.io/${repo}-${component}@sha256:" 'index($0, prefix) == 1 { print; exit }')
  [[ -n "$digest_ref" ]] || { echo "Missing digest for $component" >&2; exit 1; }
  refs+=("$digest_ref")
done
grep -q '^HABITRESERVE_PUBLIC_IMAGE=' images.env
grep -q '^HABITRESERVE_ADMIN_IMAGE=' images.env
candidate_env=$(mktemp /opt/habitreserve/images.env.XXXXXX)
awk -v public="${refs[0]}" -v admin="${refs[1]}" '
  /^HABITRESERVE_PUBLIC_IMAGE=/ { print "HABITRESERVE_PUBLIC_IMAGE=" public; next }
  /^HABITRESERVE_ADMIN_IMAGE=/ { print "HABITRESERVE_ADMIN_IMAGE=" admin; next }
  { print }
' images.env > "$candidate_env"
chmod 0600 "$candidate_env"
cp -p images.env cd-previous-images.env
mv -f "$candidate_env" images.env
candidate_env=''
if habitreserve-compose config --quiet &&
   habitreserve-compose up -d --no-build --no-deps --wait --wait-timeout 240 app &&
   habitreserve-compose up -d --no-build --no-deps --wait --wait-timeout 240 admin &&
   curl --fail --silent --show-error --cacert admin-tls/tls.crt https://localhost:8444/health >/dev/null &&
   curl --fail --silent --show-error --cacert admin-tls/tls.crt https://localhost:8444/admin-static/js/alpine-admin.js >/dev/null &&
   { public_host=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["public_host"])');
     if [[ "$public_host" == localhost ]]; then
       curl --fail --silent --show-error --cacert admin-tls/tls.crt https://localhost/health >/dev/null;
     else
       curl --fail --silent --show-error --resolve "$public_host:443:127.0.0.1" "https://$public_host/health" >/dev/null;
     fi; }; then
  printf '%s\n' "$revision" > cd-applied.sha
  rm -f cd-failed.sha
  echo "Deployed $revision"
else
  echo "Deployment failed; restoring previous application images." >&2
  printf '%s\n' "$revision" > cd-failed.sha
  cp -p cd-previous-images.env images.env
  habitreserve-compose up -d --no-build --no-deps --wait --wait-timeout 240 app admin || true
  exit 1
fi
