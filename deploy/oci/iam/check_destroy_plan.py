#!/usr/bin/env python3
"""Permit deletion of only the two Terraform-managed bootstrap IAM resources."""
import json
import sys

from check_plan import EXPECTED


def check(plan):
    prior = plan.get('prior_state', {}).get('values', {}).get('root_module', {}).get('resources', [])
    addresses = set()
    for item in prior:
        if item.get('mode') == 'data':
            continue
        address = item.get('address')
        if address not in EXPECTED or item.get('type') != EXPECTED[address] or address in addresses:
            raise ValueError(f'Unexpected IAM state resource: {address}')
        addresses.add(address)
    if not addresses:
        raise ValueError('IAM state is empty; nothing to delete')
    changes = set()
    for item in plan.get('resource_changes', []):
        if item.get('mode') == 'data':
            continue
        address = item.get('address')
        if (address not in addresses or address in changes or
                item.get('type') != EXPECTED[address] or
                item.get('change', {}).get('actions') != ['delete']):
            raise ValueError(f'Unexpected IAM teardown action: {address}')
        changes.add(address)
    if changes != addresses:
        raise ValueError(f'IAM teardown omitted resources: {addresses - changes}')


if __name__ == '__main__':
    with open(sys.argv[1], encoding='utf-8') as stream:
        check(json.load(stream))
    print('IAM teardown plan guard passed: delete-only managed bootstrap IAM.')
