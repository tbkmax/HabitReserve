#!/usr/bin/env python3
"""Inspect both remote states without assuming an IAM state already exists."""
import argparse
import json
from pathlib import Path


def resources(module):
    yield from module.get('resources', [])
    for child in module.get('child_modules', []):
        yield from resources(child)


def managed(path):
    state = json.loads(Path(path).read_text(encoding='utf-8'))
    root = state.get('values', {}).get('root_module', {})
    return [item.get('address') for item in resources(root) if item.get('mode') == 'managed']


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('operation', choices=('inspect', 'verify'))
    parser.add_argument('--bootstrap', required=True)
    parser.add_argument('--iam', required=True)
    parser.add_argument('--github-output')
    args = parser.parse_args()
    bootstrap = managed(args.bootstrap)
    iam = managed(args.iam)
    if args.operation == 'verify':
        if bootstrap or iam:
            raise SystemExit(f'Managed resources remain: bootstrap={bootstrap}, iam={iam}')
        print('Both Terraform states contain no managed resources.')
        return
    if not args.github_output:
        parser.error('--github-output is required for inspect')
    with open(args.github_output, 'a', encoding='utf-8') as stream:
        stream.write(f'bootstrap={str(bool(bootstrap)).lower()}\n')
        stream.write(f'instance={str("oci_core_instance.app" in bootstrap).lower()}\n')
        stream.write(f'iam={str(bool(iam)).lower()}\n')
    print(f'Bootstrap state has {len(bootstrap)} managed resources; IAM state has {len(iam)}.')


if __name__ == '__main__':
    main()
