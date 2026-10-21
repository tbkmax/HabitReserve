#!/usr/bin/env python3
"""Verify an AMD64 release and generate non-secret Terraform inputs.

Uses Python's standard library, without GitHub or OCI CLIs. --check-images also
uses Docker (available on GitHub's runner) to check GHCR access/architecture and
the released Compose configuration with the OCI overlay.
"""
import argparse
import base64
import gzip
import hashlib
import io
import json
import os
import pathlib
import re
import subprocess
import tarfile
import tempfile
import urllib.request
import urllib.parse

COMPONENTS = ('public', 'admin', 'proxy', 'db', 'tls-init')


class SafeRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, fp, code, msg, headers, newurl):
        redirected = super().redirect_request(request, fp, code, msg, headers, newurl)
        if redirected and urllib.parse.urlsplit(request.full_url).netloc != urllib.parse.urlsplit(newurl).netloc:
            redirected.remove_header('Authorization')
        return redirected


def download(url, *, token=None, accept='application/octet-stream'):
    headers = {'User-Agent': 'HabitReserve-bootstrap', 'Accept': accept}
    if token:
        if urllib.parse.urlsplit(url).netloc != 'api.github.com':
            raise ValueError('GitHub credentials may only be sent to api.github.com')
        headers['Authorization'] = 'Bearer ' + token
    request = urllib.request.Request(url, headers=headers)
    with urllib.request.build_opener(SafeRedirect()).open(request, timeout=120) as response:
        data = response.read(32 * 1024 * 1024 + 1)
    if len(data) > 32 * 1024 * 1024:
        raise ValueError('Release asset exceeds 32 MiB')
    return data


def checksum(checksums, name):
    checksums = checksums.replace('\r\n', '\n')
    matches = re.findall(r'^([a-f0-9]{64}) [ *]' + re.escape(name) + r'$', checksums, re.M)
    if len(matches) != 1:
        raise ValueError(f'Missing or ambiguous checksum for {name}')
    return matches[0]


def parse_images(manifest, repository):
    if 'Platform: linux/amd64' not in manifest.splitlines():
        raise ValueError('This bootstrap requires the existing linux/amd64 release format')
    images = {}
    for component in COMPONENTS:
        pattern = re.escape(f'ghcr.io/{repository.lower()}-{component}@sha256:') + '[a-f0-9]{64}'
        matches = re.findall('^' + pattern + '$', manifest, re.M)
        if len(matches) != 1:
            raise ValueError(f'Missing or ambiguous digest for {component}')
        images[component] = matches[0]
    return images


def check_platform(ref):
    result = subprocess.run(['docker', 'manifest', 'inspect', '--verbose', ref],
                            check=True, text=True, capture_output=True)
    manifests = json.loads(result.stdout)
    if isinstance(manifests, dict):
        manifests = [manifests]
    platforms = [item.get('Descriptor', {}).get('platform', {}) for item in manifests]
    if not any(p.get('os') == 'linux' and p.get('architecture') == 'amd64' for p in platforms):
        raise ValueError(f'{ref} does not advertise linux/amd64')


def check_compose(config_archive, images):
    """Validate the actual released Compose file with the bootstrap overlay."""
    with tempfile.TemporaryDirectory(prefix='habitreserve-compose-') as temporary:
        root = pathlib.Path(temporary)
        with tarfile.open(fileobj=io.BytesIO(base64.b64decode(config_archive)), mode='r:gz') as archive:
            archive.extractall(root, filter='data')
        values = {
            'POSTGRES_USER': 'validation', 'POSTGRES_DB': 'validation',
            'POSTGRES_PASSWORD': 'validation-only', 'JWT_SECRET': 'validation-only-' + 'a' * 32,
            'GRAFANA_ADMIN_PASSWORD': 'validation-only', 'PUBLIC_HOST': 'localhost',
            'ADMIN_AUTO_BOOTSTRAP': 'false', 'ADMIN_ENABLE_PERMANENT_DELETE': 'false',
            'ACCOUNT_CLEANUP_EXECUTION_ENABLED': 'false',
        }
        values.update({'HABITRESERVE_' + k.upper().replace('-', '_') + '_IMAGE': v for k, v in images.items()})
        env_file = root / 'validation.env'
        env_file.write_text(''.join(f'{k}={v}\n' for k, v in values.items()))
        result = subprocess.run([
            'docker', 'compose', '--project-name', 'habitreserve-validation',
            '--env-file', str(env_file), '-f', str(root / 'docker-compose.yml'),
            '-f', str(pathlib.Path(__file__).with_name('compose.oci.yml').resolve()),
            'config', '--format', 'json',
        ], check=True, capture_output=True, text=True)
        config = json.loads(result.stdout)
        services = config['services']
        if services['db'].get('ports') or services['app'].get('ports'):
            raise ValueError('Release unexpectedly publishes the database or app directly')
        for name in ('admin', 'admin-proxy'):
            if any(p.get('host_ip') != '127.0.0.1' for p in services[name].get('ports', [])):
                raise ValueError('Admin ports must remain loopback-only')
        for service, component in {'app': 'public', 'admin': 'admin', 'proxy': 'proxy', 'db': 'db', 'tls-init': 'tls-init'}.items():
            if services[service]['image'] != images[component]:
                raise ValueError('Release Compose did not use the pinned image overrides')
        if not config['networks']['private']['internal']:
            raise ValueError('The database network must remain internal')
        for service in ('app', 'admin'):
            if services[service]['environment']['ACCOUNT_CLEANUP_EXECUTION_ENABLED'] != 'false':
                raise ValueError('Account cleanup must remain disabled')
        if services['admin']['environment']['ADMIN_ENABLE_PERMANENT_DELETE'] != 'false':
            raise ValueError('Permanent deletion must remain disabled')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--repository', default='tbkmax/go_server_template')
    parser.add_argument('--tag', default='v0.0.1')
    parser.add_argument('--output', type=pathlib.Path, default=pathlib.Path(__file__).with_name('release.auto.tfvars.json'))
    parser.add_argument('--check-images', action='store_true')
    parser.add_argument('--assets-dir', type=pathlib.Path, help='Use three assets downloaded in your browser: SHA256SUMS, image-digests.txt, and the deployment tar.gz')
    args = parser.parse_args()
    if not re.fullmatch(r'[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+', args.repository):
        parser.error('Invalid repository')
    if not re.fullmatch(r'v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?', args.tag):
        parser.error('Invalid version tag')
    base = f'https://github.com/{args.repository}/releases/download/{args.tag}/'
    token = os.environ.get('GITHUB_TOKEN')
    assets = {}
    if token and not args.assets_dir:
        metadata = json.loads(download(f'https://api.github.com/repos/{args.repository}/releases/tags/{args.tag}',
                                       token=token, accept='application/vnd.github+json'))
        assets = {asset['name']: asset['url'] for asset in metadata['assets']}
    def asset(name):
        if args.assets_dir:
            return (args.assets_dir / name).read_bytes()
        return download(assets[name], token=token) if token else download(base + name)
    checksums = asset('SHA256SUMS').decode()
    name = f'habitreserve-deploy-{args.tag}.tar.gz'
    bundle = asset(name)
    digest_data = asset('image-digests.txt')
    for asset, data in ((name, bundle), ('image-digests.txt', digest_data)):
        if hashlib.sha256(data).hexdigest() != checksum(checksums, asset):
            raise ValueError(f'Checksum mismatch for {asset}')
    with tarfile.open(fileobj=io.BytesIO(bundle), mode='r:gz') as archive:
        names = set()
        for member in archive:
            path = pathlib.PurePosixPath(member.name)
            if path.is_absolute() or '..' in path.parts or member.issym() or member.islnk() or not (member.isfile() or member.isdir()):
                raise ValueError('Unsafe release archive member')
            names.add(str(path))
        required = {'docker-compose.yml', 'image-digests.txt', 'deploy/nginx/habitreserve-proxy.conf'}
        if not required <= names or not all(any(n.startswith(prefix) for n in names) for prefix in (
                'deploy/nginx/templates/', 'deploy/nginx/admin-templates/')):
            raise ValueError('Release bundle is missing core configuration')
        member = next(m for m in archive.getmembers() if str(pathlib.PurePosixPath(m.name)) == 'image-digests.txt')
        if archive.extractfile(member).read() != digest_data:
            raise ValueError('Bundle and release digest manifests differ')
        minimal = io.BytesIO()
        with tarfile.open(fileobj=minimal, mode='w') as target:
            for member in archive.getmembers():
                path = str(pathlib.PurePosixPath(member.name))
                if member.isfile() and (path in required or path.startswith((
                        'deploy/nginx/templates/', 'deploy/nginx/admin-templates/'))):
                    contents = archive.extractfile(member).read()
                    info = tarfile.TarInfo(path)
                    info.size, info.mode = len(contents), 0o644
                    target.addfile(info, io.BytesIO(contents))
        config_archive = base64.b64encode(gzip.compress(minimal.getvalue(), mtime=0)).decode()
    images = parse_images(digest_data.decode(), args.repository)
    if args.check_images:
        for ref in images.values():
            check_platform(ref)
        check_compose(config_archive, images)
    args.output.write_text(json.dumps({'release': {
        'tag': args.tag, 'bundle_url': base + name,
        'bundle_sha256': hashlib.sha256(bundle).hexdigest(), 'config_archive': config_archive, 'images': images,
    }}, indent=2) + '\n', encoding='utf-8')
    print(f'Verified {args.tag}; wrote {args.output}')


if __name__ == '__main__':
    main()
