#!/usr/bin/env python3
"""Open web ingress and a temporary runner SSH rule on the recorded bootstrap VM."""
import argparse
import ipaddress
import json
import os
from pathlib import Path
import re
import socket
import time


def validate_host(host):
    if len(host) > 253 or not re.fullmatch(r'([a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,63}', host):
        raise ValueError('Use a lowercase public hostname without scheme, port, or path')
    if any(len(label) > 63 for label in host.split('.')):
        raise ValueError('Hostname label is too long')


def check_dns(host, public_ip):
    validate_host(host)
    ipaddress.IPv4Address(public_ip)
    found = {entry[4][0] for entry in socket.getaddrinfo(host, 80, type=socket.SOCK_STREAM)}
    if found != {public_ip}:
        raise ValueError('DNS must resolve only to the VM IPv4; use DNS-only and remove conflicting AAAA records')


def state_ids(state, instance):
    expected = {'oci_core_instance.app', 'oci_core_subnet.public', 'oci_core_security_list.public'}
    found = {}
    for resource in state.get('resources', []):
        address = resource['type'] + '.' + resource['name']
        if resource.get('mode') == 'managed' and not resource.get('module') and address in expected:
            entries = resource.get('instances', [])
            if len(entries) != 1 or entries[0].get('deposed'):
                raise ValueError('Bootstrap state must have one current instance of each target resource')
            found[address] = entries[0]['attributes']['id']
    if set(found) != expected or found['oci_core_instance.app'] != instance:
        raise ValueError('Confirmed instance does not match the existing bootstrap state')
    return found


def rule(port, source, description):
    return {'protocol': '6', 'source': source, 'source_type': 'CIDR_BLOCK',
            'is_stateless': False, 'description': description,
            'tcp_options': {'destination_port_range': {'min': port, 'max': port}}}


def has_web_rule(rules, port):
    return any(r.get('protocol') == '6' and r.get('source') == '0.0.0.0/0'
               and r.get('source_type') == 'CIDR_BLOCK' and not r.get('is_stateless')
               and (r.get('tcp_options') or {}).get('destination_port_range') == {'min': port, 'max': port}
               and not (r.get('tcp_options') or {}).get('source_port_range') for r in rules)


def desired_rules(rules, record, cleanup=False, success=False):
    marker = record['marker']
    if cleanup:
        remove = {marker + ':ssh'}
        if not success:
            remove |= {marker + ':http', marker + ':https'}
        return [r for r in rules if r.get('description') not in remove]
    result = list(rules)
    if not any(r.get('description') == marker + ':ssh' for r in result):
        result.append(rule(22, record['runner_ip'] + '/32', marker + ':ssh'))
    for port, suffix in ((80, 'http'), (443, 'https')):
        if not has_web_rule(result, port):
            result.append(rule(port, '0.0.0.0/0', marker + ':' + suffix))
    return result


def update(network, record, cleanup=False, success=False):
    import oci
    for attempt in range(5):
        response = network.get_security_list(record['security_list'])
        current = oci.util.to_dict(response.data.ingress_security_rules)
        desired = desired_rules(current, record, cleanup, success)
        if desired == current:
            return
        # Model construction is required for nested TCP options; do not replace egress or tags.
        models = []
        for item in desired:
            values = dict(item)
            for key, model in (('tcp_options', oci.core.models.TcpOptions),
                               ('udp_options', oci.core.models.UdpOptions)):
                if values.get(key):
                    options = dict(values[key])
                    for name in ('source_port_range', 'destination_port_range'):
                        if options.get(name):
                            options[name] = oci.core.models.PortRange(**options[name])
                    values[key] = model(**options)
            if values.get('icmp_options'):
                values['icmp_options'] = oci.core.models.IcmpOptions(**values['icmp_options'])
            models.append(oci.core.models.IngressSecurityRule(**values))
        try:
            network.update_security_list(record['security_list'],
                oci.core.models.UpdateSecurityListDetails(ingress_security_rules=models),
                if_match=response.headers['etag'])
            return
        except oci.exceptions.ServiceError as error:
            if error.status != 412 or attempt == 4:
                raise
            time.sleep(1)


def main():
    import oci
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation', choices=('prepare', 'cleanup'))
    parser.add_argument('--record', required=True)
    parser.add_argument('--success', action='store_true')
    args = parser.parse_args()
    config = {key: os.environ['OCI_' + source] for key, source in {
        'tenancy': 'tenancy_ocid', 'user': 'user_ocid', 'fingerprint': 'fingerprint',
        'key_file': 'private_key_path', 'region': 'region',
    }.items()}
    network = oci.core.VirtualNetworkClient(config)
    path = Path(args.record)
    if args.operation == 'cleanup':
        if path.exists():
            update(network, json.loads(path.read_text()), cleanup=True, success=args.success)
        return
    host, instance, compartment = (os.environ[key] for key in ('DOMAIN_HOST', 'INSTANCE_OCID', 'OCI_COMPARTMENT'))
    validate_host(host)
    storage = oci.object_storage.ObjectStorageClient(config)
    state = json.loads(storage.get_object('axqexnzoiwqp', 'terraform-state-bucket',
                                         'habitreserve/bootstrap/terraform.tfstate').data.content)
    ids = state_ids(state, instance)
    compute = oci.core.ComputeClient(config)
    vm = compute.get_instance(instance).data
    if vm.compartment_id != compartment or vm.lifecycle_state != 'RUNNING':
        raise ValueError('Confirmed bootstrap VM must be running in the configured compartment')
    attachments = oci.pagination.list_call_get_all_results(compute.list_vnic_attachments,
        compartment_id=compartment, instance_id=instance).data
    vnics = [network.get_vnic(a.vnic_id).data for a in attachments if a.lifecycle_state == 'ATTACHED']
    vnics = [v for v in vnics if v.is_primary]
    if len(vnics) != 1 or vnics[0].subnet_id != ids['oci_core_subnet.public']:
        raise ValueError('Primary VNIC does not match the bootstrap subnet')
    vnic = vnics[0]
    subnet = network.get_subnet(vnic.subnet_id).data
    security_id = ids['oci_core_security_list.public']
    if security_id not in subnet.security_list_ids:
        raise ValueError('Bootstrap security list is not attached to the VM subnet')
    check_dns(host, vnic.public_ip)
    runner_ip = str(ipaddress.IPv4Address(os.environ['RUNNER_PUBLIC_IP']))
    run = os.environ['GITHUB_RUN_ID'] + '-' + os.environ['GITHUB_RUN_ATTEMPT']
    if not re.fullmatch(r'[0-9]+-[0-9]+', run):
        raise ValueError('Invalid workflow run identity')
    record = {'security_list': security_id, 'public_ip': vnic.public_ip,
              'runner_ip': runner_ip, 'marker': 'habitreserve-domain-' + run}
    # Record before any mutation, including a request whose response is lost.
    with path.open('x', encoding='utf-8') as stream:
        json.dump(record, stream)
    print('Maintenance ingress marker: ' + record['marker'] + '; security list: ' + security_id, flush=True)
    update(network, record)
    with open(os.environ['GITHUB_OUTPUT'], 'a', encoding='utf-8') as stream:
        stream.write('public_ip=' + vnic.public_ip + '\n')
    print('Verified existing VM and DNS; opened HTTP/HTTPS and temporary runner-only SSH.')


if __name__ == '__main__':
    main()
