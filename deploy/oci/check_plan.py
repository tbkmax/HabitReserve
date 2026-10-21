#!/usr/bin/env python3
"""Reject updates, replacements, destruction, and reuse as a CD workflow."""
import json
import sys

ALLOWED_TYPES = {
    'oci_core_vcn', 'oci_core_internet_gateway', 'oci_core_route_table',
    'oci_core_security_list', 'oci_core_subnet', 'oci_core_instance',
}


def resources(module):
    yield from module.get('resources', [])
    for child in module.get('child_modules', []):
        yield from resources(child)


def check_state(state):
    prior = state.get('values', {}).get('root_module', {})
    if any(r.get('mode') == 'managed' and r.get('type') == 'oci_core_instance' for r in resources(prior)):
        raise ValueError('An instance already exists in state. Use SSH for bootstrap diagnostics; this is not CD.')


def check(plan):
    check_state(plan.get('prior_state', {}))
    instances = []
    for item in plan.get('resource_changes', []):
        if item.get('mode') == 'data':
            continue
        actions = item['change']['actions']
        if item['type'] not in ALLOWED_TYPES or actions not in (['create'], ['no-op']):
            raise ValueError(f"Bootstrap refuses {item['address']}: {actions}")
        if item['type'] == 'oci_core_instance':
            instances.append(item)
    if len(instances) != 1 or instances[0]['change']['actions'] != ['create']:
        raise ValueError('Expected exactly one new instance')
    instance = instances[0]['change']['after']
    source = instance['source_details'][0]
    if (instance['shape'] != 'VM.Standard.E2.1.Micro' or
            str(source['boot_volume_size_in_gbs']) != '50' or
            str(source['boot_volume_vpus_per_gb']) != '10'):
        raise ValueError('Bootstrap allows only AMD Micro with a 50 GB balanced boot volume')


if __name__ == '__main__':
    state_only = len(sys.argv) == 3 and sys.argv[1] == '--state'
    with open(sys.argv[2] if state_only else sys.argv[1], encoding='utf-8') as stream:
        (check_state if state_only else check)(json.load(stream))
    print('No existing instance in state.' if state_only else
          'Bootstrap plan guard passed: create-only, one Always Free-eligible AMD Micro VM.')
