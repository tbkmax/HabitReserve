#!/usr/bin/env python3
"""Reject deletion of anything outside the six bootstrap-owned resources."""
import json
import sys


EXPECTED = {
    'oci_core_instance.app': 'oci_core_instance',
    'oci_core_vcn.main': 'oci_core_vcn',
    'oci_core_internet_gateway.main': 'oci_core_internet_gateway',
    'oci_core_route_table.public': 'oci_core_route_table',
    'oci_core_security_list.public': 'oci_core_security_list',
    'oci_core_subnet.public': 'oci_core_subnet',
}


def resources(module):
    yield from module.get('resources', [])
    for child in module.get('child_modules', []):
        yield from resources(child)


def check(plan, instance_ocid):
    prior = [item for item in resources(plan.get('prior_state', {}).get('values', {}).get('root_module', {}))
             if item.get('mode') == 'managed']
    if not prior:
        raise ValueError('Bootstrap state is empty; nothing to delete')
    addresses = set()
    for item in prior:
        address = item.get('address')
        if (address not in EXPECTED or item.get('type') != EXPECTED[address]
                or address in addresses):
            raise ValueError(f'Unexpected resource in bootstrap state: {address}')
        addresses.add(address)
        if address == 'oci_core_instance.app' and item.get('values', {}).get('id') != instance_ocid:
            raise ValueError('The typed instance OCID does not match Terraform state')
    changed = set()
    for item in plan.get('resource_changes', []):
        if item.get('mode') == 'data':
            continue
        address = item.get('address')
        actions = item.get('change', {}).get('actions')
        if (address not in addresses or address in changed or actions != ['delete']
                or item.get('type') != EXPECTED[address]):
            raise ValueError(f'Unexpected teardown action: {address}: {actions}')
        changed.add(address)
    if changed != addresses:
        raise ValueError(f'Teardown plan did not delete all state resources: {addresses - changed}')


if __name__ == '__main__':
    with open(sys.argv[1], encoding='utf-8') as stream:
        check(json.load(stream), sys.argv[2])
    print('Teardown plan guard passed: bootstrap-owned resources only, delete-only.')
