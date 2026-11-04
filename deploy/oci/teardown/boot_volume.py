#!/usr/bin/env python3
"""Identify the VM's attached boot volume before destroy; delete it afterward."""
import argparse
import json
import os
from pathlib import Path
import time

import oci


def clients():
    config = {key: os.environ['OCI_' + source] for key, source in {
        'tenancy': 'tenancy_ocid', 'user': 'user_ocid', 'fingerprint': 'fingerprint',
        'key_file': 'private_key_path', 'region': 'region',
    }.items()}
    return oci.core.ComputeClient(config), oci.core.BlockstorageClient(config)


def capture(path, instance_id, compartment_id, compute):
    instance = compute.get_instance(instance_id).data
    if (instance.compartment_id != compartment_id or
            instance.display_name != 'habitreserve-bootstrap' or
            instance.shape != 'VM.Standard.E2.1.Micro'):
        raise ValueError('Instance identity, compartment, or shape does not match bootstrap')
    attachments = compute.list_boot_volume_attachments(
        instance.availability_domain, compartment_id, instance_id=instance_id).data
    active = [item for item in attachments if item.lifecycle_state == 'ATTACHED']
    if len(active) != 1:
        raise ValueError(f'Expected one attached bootstrap boot volume; found {len(active)}')
    payload = {'instance_id': instance_id, 'compartment_id': compartment_id,
               'boot_volume_id': active[0].boot_volume_id}
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'w', encoding='utf-8') as stream:
        json.dump(payload, stream)
    print('Captured the bootstrap VM boot volume for cleanup.')


def delete(path, instance_id, compartment_id, storage):
    payload = json.loads(Path(path).read_text(encoding='utf-8'))
    if payload['instance_id'] != instance_id or payload['compartment_id'] != compartment_id:
        raise ValueError('Boot volume record does not match the confirmed VM')
    volume_id = payload['boot_volume_id']
    deadline = time.monotonic() + 900
    issued = False
    while time.monotonic() < deadline:
        try:
            volume = storage.get_boot_volume(volume_id).data
        except oci.exceptions.ServiceError as error:
            if error.status == 404:
                print('Bootstrap boot volume is deleted.')
                return
            raise
        if volume.compartment_id != compartment_id:
            raise ValueError('Boot volume moved outside the confirmed compartment')
        if volume.lifecycle_state == 'TERMINATED':
            print('Bootstrap boot volume is deleted.')
            return
        if volume.lifecycle_state == 'AVAILABLE' and not issued:
            storage.delete_boot_volume(volume_id)
            issued = True
        elif volume.lifecycle_state not in ('AVAILABLE', 'TERMINATING'):
            raise ValueError(f'Boot volume cannot be deleted in state {volume.lifecycle_state}')
        time.sleep(10)
    raise TimeoutError('Timed out waiting for boot volume deletion')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation', choices=('capture', 'delete'))
    parser.add_argument('--record', required=True)
    parser.add_argument('--instance', required=True)
    parser.add_argument('--compartment', required=True)
    args = parser.parse_args()
    compute, storage = clients()
    if args.operation == 'capture':
        capture(args.record, args.instance, args.compartment, compute)
    else:
        delete(args.record, args.instance, args.compartment, storage)


if __name__ == '__main__':
    main()
