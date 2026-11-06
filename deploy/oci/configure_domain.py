#!/usr/bin/env python3
"""Run as root on the existing bootstrap VM; configure its public HTTPS origin."""
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import signal
import socket
import subprocess
import sys
import tempfile

ROOT = Path('/opt/habitreserve')
LE = Path('/etc/letsencrypt')
HOOK_NAMES = ('pre', 'deploy', 'post')


def run(*args, capture=False, check=True):
    return subprocess.run(args, check=check, text=True, timeout=600,
                          stdout=subprocess.PIPE if capture else None)


def compose(*args, **kwargs):
    return run('habitreserve-compose', *args, **kwargs)


def replace_env(text, host):
    values = {'PUBLIC_HOST': host, 'WEBAUTHN_RP_ID': host, 'WEBAUTHN_ORIGIN': 'https://' + host}
    lines = []
    seen = set()
    for line in text.splitlines():
        key = line.split('=', 1)[0]
        if key in values:
            if key in seen:
                raise ValueError('Duplicate hostname setting in .env')
            seen.add(key)
            line = key + '=' + values[key]
        lines.append(line)
    lines.extend(key + '=' + value for key, value in values.items() if key not in seen)
    return '\n'.join(lines) + '\n'


def atomic_write(path, content, mode=0o600):
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, temporary = tempfile.mkstemp(dir=path.parent)
    try:
        os.chmod(temporary, mode)
        with os.fdopen(fd, 'w') as stream:
            stream.write(content)
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def managed_paths():
    return [ROOT / '.env', ROOT / 'bootstrap.json', ROOT / 'public-tls', ROOT / 'activation.complete',
            LE / 'live/habitreserve', LE / 'archive/habitreserve', LE / 'renewal/habitreserve.conf',
            *(LE / ('renewal-hooks/' + name + '/habitreserve') for name in HOOK_NAMES)]


def copy_path(source, destination):
    if source.is_dir() and not source.is_symlink():
        shutil.copytree(source, destination, symlinks=True)
    else:
        destination.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, destination, follow_symlinks=False)


def restore(backup):
    manifest = json.loads((backup / 'manifest.json').read_text())
    for index, target in enumerate(managed_paths()):
        if target.is_dir() and not target.is_symlink():
            shutil.rmtree(target)
        elif target.exists() or target.is_symlink():
            target.unlink()
        if manifest['exists'][index]:
            copy_path(backup / str(index), target)
    if (ROOT / 'public-tls/tls.crt').exists():
        compose('run', '--rm', '--no-deps', 'tls-init')
    compose('up', '-d', '--no-build', '--no-deps', '--force-recreate', '--wait', '--wait-timeout', '180', 'app')
    if manifest['proxy_running']:
        compose('up', '-d', '--no-build', '--no-deps', '--force-recreate', '--wait', '--wait-timeout', '180', 'proxy')
    else:
        compose('stop', 'proxy')
    restore_timer(manifest)


def restore_timer(manifest):
    run('systemctl', 'enable' if manifest['timer_enabled'] else 'disable', 'certbot.timer')
    run('systemctl', 'start' if manifest['timer_active'] else 'stop', 'certbot.timer')


def check_health(host):
    response = run('curl', '--fail', '--silent', '--show-error', '--max-time', '30',
                   '--resolve', host + ':443:127.0.0.1', 'https://' + host + '/health', capture=True)
    if response.stdout.strip() != 'OK':
        raise ValueError('Public HTTPS health response was not OK')
    run('curl', '--fail', '--silent', '--show-error', '--max-time', '30',
        '--cacert', str(ROOT / 'admin-tls/tls.crt'), 'https://localhost:8444/health')
    redirect = run('curl', '--silent', '--show-error', '--max-time', '30', '--output', '/dev/null',
                   '--write-out', '%{http_code} %{redirect_url}', '--resolve', host + ':80:127.0.0.1',
                   'http://' + host + '/health', capture=True).stdout
    if redirect != '308 https://' + host + '/health':
        raise ValueError('HTTP must redirect to the configured HTTPS hostname')


def install_hooks():
    contents = {
        'pre': 'habitreserve-compose stop proxy\n',
        'deploy': '''[[ "$RENEWED_LINEAGE" == /etc/letsencrypt/live/habitreserve ]] || exit 0
install -m 0600 "$RENEWED_LINEAGE/privkey.pem" /opt/habitreserve/public-tls/tls.key
install -m 0644 "$RENEWED_LINEAGE/fullchain.pem" /opt/habitreserve/public-tls/tls.crt
habitreserve-compose run --rm --no-deps tls-init
''',
        'post': 'habitreserve-compose up -d --no-build --no-deps proxy\n',
    }
    for name, body in contents.items():
        atomic_write(LE / ('renewal-hooks/' + name + '/habitreserve'),
                     '#!/usr/bin/env bash\nset -Eeuo pipefail\n' + body, 0o700)


def configure(host, public_ip):
    ipaddress.IPv4Address(public_ip)
    if (len(host) > 253 or any(len(label) > 63 for label in host.split('.')) or
            not re.fullmatch(r'([a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,63}', host)):
        raise ValueError('Supply a lowercase public hostname')
    addresses = {entry[4][0] for entry in socket.getaddrinfo(host, 80, type=socket.SOCK_STREAM)}
    if addresses != {public_ip}:
        raise ValueError('DNS must resolve only to the confirmed VM public IPv4')
    if not (ROOT / 'bootstrap.complete').exists():
        raise ValueError('Bootstrap must complete before domain configuration')
    timer_state = {'timer_active': run('systemctl', 'is-active', '--quiet', 'certbot.timer', check=False).returncode == 0,
                   'timer_enabled': run('systemctl', 'is-enabled', '--quiet', 'certbot.timer', check=False).returncode == 0}
    run('systemctl', 'stop', 'certbot.timer')
    if run('systemctl', 'is-active', '--quiet', 'certbot.service', check=False).returncode == 0:
        restore_timer(timer_state)
        raise ValueError('Certificate renewal is running; retry after it finishes')
    pending = ROOT / 'domain.pending'
    # Recover an interrupted attempt before accepting another change.
    try:
        if pending.exists():
            prior = Path(pending.read_text().strip())
            if prior.is_symlink() or prior.resolve().parent != (ROOT / 'domain-backups').resolve():
                raise ValueError('Invalid recovery backup path')
            restore(prior)
            pending.unlink()
            timer_state = json.loads((prior / 'manifest.json').read_text())
            run('systemctl', 'stop', 'certbot.timer')
        settings = json.loads(compose('config', '--format', 'json', capture=True).stdout)
        # Retain the OCI override that gives admin its own localhost certificate.
        mounts = settings['services']['admin-proxy']['volumes']
        if not any(m.get('target') == '/etc/nginx/tls' and m.get('source') == str(ROOT / 'admin-tls') for m in mounts):
            raise ValueError('Admin must use the separate OCI localhost certificate mount')
        env = (ROOT / '.env').read_text()
        if 'TLS_CERTS_DIR=/opt/habitreserve/public-tls' not in env.splitlines():
            raise ValueError('Expected the OCI public TLS directory in .env')
        config = json.loads((ROOT / 'bootstrap.json').read_text())
        updated_env = replace_env(env, host)
        backup_root = ROOT / 'domain-backups'
        backup_root.mkdir(mode=0o700, exist_ok=True)
        backup = Path(tempfile.mkdtemp(prefix='domain-', dir=backup_root))
        paths = managed_paths()
        manifest = {**timer_state, 'exists': [p.exists() or p.is_symlink() for p in paths],
                    'proxy_running': bool(compose('ps', '--status', 'running', '-q', 'proxy', capture=True).stdout.strip())}
        for index, path in enumerate(paths):
            if manifest['exists'][index]:
                copy_path(path, backup / str(index))
        atomic_write(backup / 'manifest.json', json.dumps(manifest))
        atomic_write(pending, str(backup))
    except BaseException:
        restore_timer(timer_state)
        raise
    try:
        print('Configuration backup: ' + str(backup), flush=True)
        # Keep the local firewall configured by bootstrap; no blanket firewall reset.
        run('/usr/local/sbin/habitreserve-firewall')
        compose('stop', 'proxy')
        for name in HOOK_NAMES:
            (LE / ('renewal-hooks/' + name + '/habitreserve')).unlink(missing_ok=True)
        run('certbot', 'certonly', '--standalone', '--non-interactive', '--agree-tos',
            '--email', config['admin_email'], '--cert-name', 'habitreserve', '--domains', host,
            '--renew-with-new-domains', '--keep-until-expiring')
        atomic_write(ROOT / '.env', updated_env)
        config['public_host'] = host
        atomic_write(ROOT / 'bootstrap.json', json.dumps(config))
        (ROOT / 'public-tls').mkdir(mode=0o700, exist_ok=True)
        run('install', '-m', '0600', str(LE / 'live/habitreserve/privkey.pem'), str(ROOT / 'public-tls/tls.key'))
        run('install', '-m', '0644', str(LE / 'live/habitreserve/fullchain.pem'), str(ROOT / 'public-tls/tls.crt'))
        compose('config', '--quiet')
        compose('run', '--rm', '--no-deps', 'tls-init')
        for service in ('app', 'proxy'):
            compose('up', '-d', '--no-build', '--no-deps', '--force-recreate', '--wait', '--wait-timeout', '180', service)
        install_hooks()
        run('certbot', 'renew', '--cert-name', 'habitreserve', '--dry-run')
        check_health(host)
        run('systemctl', 'enable', '--now', 'certbot.timer')
        (ROOT / 'activation.complete').touch(mode=0o600)
        pending.unlink()
        print('Domain configured and renewal verified: https://' + host, flush=True)
    except BaseException:
        print('Activation failed; restoring the previous configuration.', file=sys.stderr, flush=True)
        restore(backup)
        pending.unlink()
        raise


def main():
    import fcntl
    if os.geteuid() != 0 or len(sys.argv) != 3:
        raise SystemExit('Run as root with HOSTNAME VM_PUBLIC_IP')
    os.umask(0o077)
    os.chdir(ROOT)
    def interrupted(signum, frame):
        raise RuntimeError('Domain configuration interrupted; restoring configuration')
    for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        signal.signal(sig, interrupted)
    # CD and bootstrap use bootstrap.lock; activate.sh uses activate.lock.
    with (ROOT / 'bootstrap.lock').open('a') as deployment, (ROOT / 'activate.lock').open('a') as activation:
        for lock in (deployment, activation):
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        configure(sys.argv[1], sys.argv[2])


if __name__ == '__main__':
    main()
