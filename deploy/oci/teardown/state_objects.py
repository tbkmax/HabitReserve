#!/usr/bin/env python3
"""Purge only this workflow's state and lock-object versions after teardown."""
import os

import oci


NAMESPACE = 'axqexnzoiwqp'
BUCKET = 'terraform-state-bucket'
KEYS = (
    'habitreserve/bootstrap/terraform.tfstate',
    'habitreserve/bootstrap-iam/terraform.tfstate',
)


def config():
    return {key: os.environ['OCI_' + source] for key, source in {
        'tenancy': 'tenancy_ocid', 'user': 'user_ocid', 'fingerprint': 'fingerprint',
        'key_file': 'private_key_path', 'region': 'region',
    }.items()}


def exists(client, key):
    try:
        client.head_object(NAMESPACE, BUCKET, key)
        return True
    except oci.exceptions.ServiceError as error:
        if error.status == 404:
            return False
        raise


def versions(client, key):
    page = None
    result = []
    while True:
        response = client.list_object_versions(NAMESPACE, BUCKET, prefix=key, page=page)
        result.extend(item for item in response.data.items if item.name == key)
        page = response.headers.get('opc-next-page')
        if not page:
            return result


def purge(client):
    # A live lock can mean another Terraform process is using this backend.
    for key in KEYS:
        if exists(client, key + '.lock'):
            raise ValueError(f'State lock still exists for {key}; refusing to purge')
    for key in KEYS:
        for target in (key, key + '.lock'):
            found = versions(client, target)
            for item in found:
                if item.version_id:
                    client.delete_object(NAMESPACE, BUCKET, target, version_id=item.version_id)
                else:
                    client.delete_object(NAMESPACE, BUCKET, target)
            if not found and exists(client, target):
                client.delete_object(NAMESPACE, BUCKET, target)
            if versions(client, target) or exists(client, target):
                raise ValueError(f'State object or versions remain for {target}')
    print('Bootstrap and IAM state objects, versions, and prior lock versions deleted.')


if __name__ == '__main__':
    purge(oci.object_storage.ObjectStorageClient(config()))
