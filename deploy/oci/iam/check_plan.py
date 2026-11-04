#!/usr/bin/env python3
"""Allow only creation or no-op of the two bootstrap IAM resources."""
import json
import sys


EXPECTED = {
    'oci_identity_dynamic_group.bootstrap_vm': 'oci_identity_dynamic_group',
    'oci_identity_policy.bootstrap_vm_secret': 'oci_identity_policy',
}


def check(plan, compartment_ocid, secret_ocid):
    changes = plan.get('resource_changes', [])
    found = set()
    for item in changes:
        if item.get('mode') == 'data':
            continue
        address = item.get('address')
        actions = item.get('change', {}).get('actions')
        if (address not in EXPECTED or item.get('type') != EXPECTED[address]
                or address in found or actions not in (['create'], ['no-op'])):
            raise ValueError(f'Unexpected IAM plan change: {address}: {actions}')
        found.add(address)
        after = item['change'].get('after', {})
        if address == 'oci_identity_dynamic_group.bootstrap_vm':
            if (after.get('name') != 'habitreserve-bootstrap-instances' or
                    after.get('matching_rule') != f"instance.compartment.id = '{compartment_ocid}'"):
                raise ValueError('IAM group must match only the VM compartment')
        else:
            expected_statement = ("Allow dynamic-group habitreserve-bootstrap-instances "
                                  f"to read secret-bundles in compartment id {compartment_ocid} "
                                  f"where target.secret.id = '{secret_ocid}'")
            if (after.get('compartment_id') != compartment_ocid or
                    after.get('statements') != [expected_statement]):
                raise ValueError('IAM policy must read only the configured secret')
    if found != set(EXPECTED):
        raise ValueError(f'IAM plan omitted resources: {set(EXPECTED) - found}')


if __name__ == '__main__':
    with open(sys.argv[1], encoding='utf-8') as stream:
        check(json.load(stream), sys.argv[2], sys.argv[3])
    print('IAM plan guard passed: bootstrap group and one-secret read policy only.')
