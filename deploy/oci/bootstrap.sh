#!/usr/bin/env bash
# Runs once as root through cloud-init. No API credentials are embedded here.
set -Eeuo pipefail
umask 077
cd /opt/habitreserve
exec 9>/opt/habitreserve/bootstrap.lock
flock -n 9 || { echo 'Bootstrap is already running; wait for the other run to finish.' >&2; exit 1; }
if [[ -f bootstrap.complete ]]; then
  echo 'Bootstrap already completed; refusing to replace the installation.'
  exit 0
fi
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y ca-certificates curl python3 openssl certbot iptables-persistent

# Keep OCI's metadata/iSCSI protection and existing rules. Reinsert just our
# host rules at boot; never save Docker's dynamic chains into persistent rules.
cat > /usr/local/sbin/habitreserve-firewall <<'SH'
#!/usr/bin/env bash
set -Eeuo pipefail
for port in 80 443; do
  iptables -C INPUT -p tcp --dport "$port" -j ACCEPT 2>/dev/null || iptables -I INPUT 1 -p tcp --dport "$port" -j ACCEPT
done
SH
chmod 0700 /usr/local/sbin/habitreserve-firewall
cat > /etc/systemd/system/habitreserve-firewall.service <<'UNIT'
[Unit]
Description=HabitReserve host HTTP firewall rules
After=netfilter-persistent.service
Before=docker.service
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/habitreserve-firewall
RemainAfterExit=yes
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now habitreserve-firewall.service
if [[ ! -f /swapfile ]]; then
  fallocate -l 2G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  printf '/swapfile none swap sw 0 0\n' >> /etc/fstab
fi
mkdir -p /etc/docker
if [[ ! -f /etc/docker/daemon.json ]]; then
  printf '%s\n' '{"log-driver":"local","log-opts":{"max-size":"10m","max-file":"3"}}' > /etc/docker/daemon.json
fi
apt-get install -y docker.io docker-compose-v2
systemctl enable --now docker

python3 - <<'PY'
import base64, io, json, os, pathlib, secrets, tarfile
root = pathlib.Path('/opt/habitreserve')
config = json.loads((root / 'bootstrap.json').read_text())
release = config['release']
# The runner verifies the release checksum, then embeds only Compose and nginx
# configuration. Private GitHub release credentials never reach this VM/state.
data = base64.b64decode(release['config_archive'], validate=True)
destination = root / 'release'
if not (root / 'release.extracted').exists():
    destination.mkdir(exist_ok=True)
    with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as archive:
        # Only configuration/assets, never an executable download hook.
        for member in archive.getmembers():
            if member.issym() or member.islnk() or not (member.isfile() or member.isdir()):
                raise SystemExit('Unsupported release archive member')
        archive.extractall(destination, filter='data')
    (root / 'release.extracted').touch()
def create_once(path, text):
    try:
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    except FileExistsError:
        return
    with os.fdopen(fd, 'w') as stream:
        stream.write(text)
host = config['public_host']
values = {
    'POSTGRES_USER': 'habitreserve', 'POSTGRES_DB': 'habitreserve',
    'POSTGRES_PASSWORD': secrets.token_hex(32), 'JWT_SECRET': secrets.token_hex(32),
    'GRAFANA_ADMIN_PASSWORD': secrets.token_hex(24),
    'PUBLIC_HOST': host, 'WEBAUTHN_RP_ID': host, 'WEBAUTHN_ORIGIN': 'https://' + host,
    'TLS_CERTS_DIR': '/opt/habitreserve/public-tls',
    'ADMIN_AUTO_BOOTSTRAP': 'false', 'ADMIN_ENABLE_PERMANENT_DELETE': 'false',
    'ACCOUNT_CLEANUP_EXECUTION_ENABLED': 'false',
}
create_once(root / '.env', ''.join(f'{k}={v}\n' for k, v in values.items()))
create_once(root / 'owner.env', 'ADMIN_BOOTSTRAP_EMAIL=' + config['admin_email'] +
            '\nADMIN_BOOTSTRAP_PASSWORD=' + secrets.token_hex(24) + '\n')
create_once(root / 'images.env', ''.join(
    'HABITRESERVE_' + key.upper().replace('-', '_') + '_IMAGE=' + ref + '\n'
    for key, ref in release['images'].items()))
PY

# The original release configurations are public-to-the-container files.
# Keep host credentials outside this subtree with their restrictive modes.
find release/deploy/nginx -type d -exec chmod 0755 {} +
find release/deploy/nginx -type f -exec chmod 0644 {} +

cat > /usr/local/bin/habitreserve-compose <<'SH'
#!/usr/bin/env bash
set -Eeuo pipefail
exec docker compose --project-name habitreserve \
  --env-file /opt/habitreserve/.env --env-file /opt/habitreserve/images.env \
  -f /opt/habitreserve/release/docker-compose.yml \
  -f /opt/habitreserve/compose.oci.yml "$@"
SH
chmod 0755 /usr/local/bin/habitreserve-compose
mkdir -p public-tls admin-tls
if [[ ! -f admin-tls/tls.key ]]; then
  openssl req -x509 -newkey rsa:3072 -nodes -days 365 \
    -subj '/CN=localhost' -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1' \
    -keyout admin-tls/tls.key -out admin-tls/tls.crt
fi
chown -R 101:101 admin-tls
chmod 0750 admin-tls
chmod 0400 admin-tls/tls.key
chmod 0444 admin-tls/tls.crt

habitreserve-compose config --quiet
# Registry credentials exist only for these initial pulls. They are never
# placed in .env, Terraform state, metadata, or long-running containers.
export DOCKER_CONFIG
DOCKER_CONFIG=$(mktemp -d /run/habitreserve-registry.XXXXXX)
trap 'rm -rf -- "$DOCKER_CONFIG"' EXIT
secret_ocid=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["ghcr_secret_ocid"])')
if [[ -n "$secret_ocid" ]]; then
  apt-get install -y python3-venv
  python3 -m venv /opt/habitreserve/oci-sdk
  /opt/habitreserve/oci-sdk/bin/pip install --disable-pip-version-check 'oci==2.186.0'
  registry_user=$(python3 -c 'import json; print(json.load(open("bootstrap.json"))["ghcr_username"])')
  /opt/habitreserve/oci-sdk/bin/python registry_login.py --instance --secret-ocid "$secret_ocid" --username "$registry_user"
fi
habitreserve-compose pull db app admin proxy tls-init admin-proxy
rm -rf -- "$DOCKER_CONFIG"
trap - EXIT
unset DOCKER_CONFIG
habitreserve-compose up -d --no-build --wait --wait-timeout 240 db app
if [[ ! -f owner.created ]]; then
  set -a
  source owner.env
  set +a
  habitreserve-compose run --rm --no-deps -e ADMIN_BOOTSTRAP_EMAIL -e ADMIN_BOOTSTRAP_PASSWORD admin bootstrap-owner
  unset ADMIN_BOOTSTRAP_EMAIL ADMIN_BOOTSTRAP_PASSWORD
  touch owner.created
fi
habitreserve-compose up -d --no-build --wait --wait-timeout 180 admin
touch bootstrap.complete
if [[ $(python3 -c 'import json; print(json.load(open("bootstrap.json"))["public_host"])') == localhost ]]; then
  /opt/habitreserve/activate.sh
else
  echo 'Core services ready. Point DNS to this VM, then run sudo /opt/habitreserve/activate.sh VM_PUBLIC_IP.'
fi
echo 'The initial owner credentials are in /opt/habitreserve/owner.env (root-only).'
