#!/usr/bin/env bash
# One-time HTTPS activation after DNS is set; also installs certificate renewal.
set -Eeuo pipefail
umask 077
cd /opt/habitreserve
exec 9>/opt/habitreserve/activate.lock
flock -n 9 || exit 1
test -f bootstrap.complete || { echo 'Wait for cloud-init; inspect sudo cloud-init status --long.' >&2; exit 1; }
if [[ -f activation.complete ]]; then
  echo 'Already activated. This script is not an update/deployment command.'
  exit 0
fi
host=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["public_host"])')
email=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["admin_email"])')

if [[ "$host" == localhost ]]; then
  install -m 0600 admin-tls/tls.key public-tls/tls.key
  install -m 0644 admin-tls/tls.crt public-tls/tls.crt
  habitreserve-compose run --rm --no-deps tls-init
  habitreserve-compose up -d --no-build --wait --wait-timeout 180 proxy admin-proxy
  curl --fail --silent --show-error --cacert admin-tls/tls.crt https://localhost/health
  touch activation.complete
  echo 'Tunnel-only HTTPS ready; trust admin-tls/tls.crt on your computer.'
  exit 0
fi

# Verify DNS before requesting a certificate to avoid failed ACME attempts.
public_ip=${1:?Pass the VM public IPv4 address from Terraform output or the OCI Console}
python3 - "$host" "$public_ip" <<'PY'
import ipaddress, socket, sys
host, expected = sys.argv[1:]
ipaddress.IPv4Address(expected)
addresses = {entry[4][0] for entry in socket.getaddrinfo(host, 80, type=socket.SOCK_STREAM)}
if addresses != {expected}:
    raise SystemExit(f'DNS for {host} must resolve only to {expected}; found {sorted(addresses)}')
PY
certbot certonly --standalone --non-interactive --agree-tos --email "$email" \
  --cert-name habitreserve --domains "$host" --keep-until-expiring

cat > /etc/letsencrypt/renewal-hooks/deploy/habitreserve <<'SH'
#!/usr/bin/env bash
set -Eeuo pipefail
[[ "$RENEWED_LINEAGE" == /etc/letsencrypt/live/habitreserve ]] || exit 0
install -m 0600 "$RENEWED_LINEAGE/privkey.pem" /opt/habitreserve/public-tls/tls.key
install -m 0644 "$RENEWED_LINEAGE/fullchain.pem" /opt/habitreserve/public-tls/tls.crt
habitreserve-compose run --rm --no-deps tls-init
# The public proxy is stopped by the renewal pre-hook; post-hook restarts it.
SH
cat > /etc/letsencrypt/renewal-hooks/pre/habitreserve <<'SH'
#!/usr/bin/env bash
set -Eeuo pipefail
habitreserve-compose stop proxy
SH
cat > /etc/letsencrypt/renewal-hooks/post/habitreserve <<'SH'
#!/usr/bin/env bash
set -Eeuo pipefail
habitreserve-compose up -d --no-build --no-deps proxy
SH
chmod 0700 /etc/letsencrypt/renewal-hooks/{deploy,pre,post}/habitreserve
RENEWED_LINEAGE=/etc/letsencrypt/live/habitreserve /etc/letsencrypt/renewal-hooks/deploy/habitreserve
habitreserve-compose up -d --no-build --wait --wait-timeout 180 proxy admin-proxy
systemctl enable --now certbot.timer
curl --fail --silent --show-error --resolve "$host:443:127.0.0.1" "https://$host/health"
touch activation.complete
printf '\nHTTPS activated: https://%s\n' "$host"
