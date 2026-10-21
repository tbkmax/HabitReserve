#!/usr/bin/env python3
"""Fetch the GHCR token from OCI Vault and pass it to Docker on stdin only.

On the VM, use --instance for instance principal authentication. On the Actions
runner, use the existing OCI_* environment credentials. DOCKER_CONFIG must be
an isolated temporary directory which the caller deletes after image pulls.
"""
import argparse
import base64
import os
import subprocess


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--instance', action='store_true')
    parser.add_argument('--secret-ocid', required=True)
    parser.add_argument('--username', required=True)
    args = parser.parse_args()
    if not os.environ.get('DOCKER_CONFIG'):
        parser.error('DOCKER_CONFIG must point to a temporary directory')
    import oci
    if args.instance:
        signer = oci.auth.signers.InstancePrincipalsSecurityTokenSigner()
        client = oci.secrets.SecretsClient({}, signer=signer, retry_strategy=oci.retry.DEFAULT_RETRY_STRATEGY)
    else:
        config = {key: os.environ['OCI_' + source] for key, source in {
            'tenancy': 'tenancy_ocid', 'user': 'user_ocid', 'fingerprint': 'fingerprint',
            'key_file': 'private_key_path', 'region': 'region',
        }.items()}
        client = oci.secrets.SecretsClient(config, retry_strategy=oci.retry.DEFAULT_RETRY_STRATEGY)
    bundle = client.get_secret_bundle(args.secret_ocid, stage='CURRENT').data.secret_bundle_content
    token = base64.b64decode(bundle.content).decode().strip()
    if not token or '\n' in token or '\r' in token:
        raise ValueError('Vault secret must contain only the GHCR token')
    if os.environ.get('GITHUB_ACTIONS') == 'true':
        print('::add-mask::' + token, flush=True)
    subprocess.run(['docker', 'login', 'ghcr.io', '--username', args.username, '--password-stdin'],
                   input=token, text=True, check=True, stdout=subprocess.DEVNULL)
    print('GHCR authentication ready for the initial image pull.')


if __name__ == '__main__':
    main()
