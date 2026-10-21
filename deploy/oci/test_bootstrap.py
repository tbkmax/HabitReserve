import copy
import base64
import hashlib
import io
import json
import pathlib
import tarfile
import tempfile
import unittest
from unittest import mock
from check_plan import check
from prepare_release import checksum, parse_images, main, COMPONENTS


class PlanGuardTests(unittest.TestCase):
    def plan(self):
        return {'resource_changes': [{
            'address': 'oci_core_instance.app', 'type': 'oci_core_instance', 'mode': 'managed',
            'change': {'actions': ['create'], 'after': {
                'shape': 'VM.Standard.E2.1.Micro',
                'source_details': [{'boot_volume_size_in_gbs': '50', 'boot_volume_vpus_per_gb': '10'}],
            }},
        }]}

    def test_new_free_instance(self):
        check(self.plan())

    def test_refuses_mutation_and_paid_resources(self):
        for actions in (['update'], ['delete'], ['delete', 'create'], ['create', 'delete'], ['no-op']):
            with self.subTest(actions=actions), self.assertRaises(ValueError):
                plan = self.plan()
                plan['resource_changes'][0]['change']['actions'] = actions
                check(plan)
        for field, value in [('shape', 'VM.Standard.E5.Flex'), ('storage', '250'), ('performance', '120')]:
            with self.subTest(field=field), self.assertRaises(ValueError):
                plan = self.plan()
                instance = plan['resource_changes'][0]['change']['after']
                if field == 'shape':
                    instance['shape'] = value
                else:
                    key = 'boot_volume_size_in_gbs' if field == 'storage' else 'boot_volume_vpus_per_gb'
                    instance['source_details'][0][key] = value
                check(plan)

    def test_refuses_existing_instance_even_if_drift_removed_it(self):
        plan = self.plan()
        plan['prior_state'] = {'values': {'root_module': {'resources': [
            {'mode': 'managed', 'type': 'oci_core_instance'}
        ]}}}
        with self.assertRaises(ValueError):
            check(plan)

    def test_refuses_extra_instance_or_unexpected_resource(self):
        for kind in ('oci_core_instance', 'oci_core_volume', 'oci_load_balancer'):
            plan = self.plan()
            extra = copy.deepcopy(plan['resource_changes'][0])
            extra['type'] = kind
            plan['resource_changes'].append(extra)
            with self.subTest(kind=kind), self.assertRaises(ValueError):
                check(plan)

    def test_allows_partial_network_retry(self):
        plan = self.plan()
        plan['resource_changes'].append({
            'address': 'oci_core_vcn.main', 'type': 'oci_core_vcn', 'mode': 'managed',
            'change': {'actions': ['no-op']},
        })
        check(plan)


class ReleaseTests(unittest.TestCase):
    def manifest(self):
        return 'Platform: linux/amd64\n' + '\n'.join(
            f'ghcr.io/owner/repo-{name}@sha256:' + 'a' * 64 for name in COMPONENTS)

    def test_requires_correct_architecture_repository_and_all_images(self):
        self.assertEqual(len(parse_images(self.manifest(), 'owner/repo')), 5)
        for manifest in (self.manifest().replace('amd64', 'arm64'),
                         self.manifest().replace('owner/repo', 'other/repo'),
                         self.manifest().splitlines()[0]):
            with self.assertRaises(ValueError):
                parse_images(manifest, 'owner/repo')

    def test_checksum_requires_one_exact_asset(self):
        line = 'a' * 64 + '  bundle.tar.gz'
        self.assertEqual(checksum(line, 'bundle.tar.gz'), 'a' * 64)
        for text in (line + '.old', line + '\n' + line, ''):
            with self.assertRaises(ValueError):
                checksum(text, 'bundle.tar.gz')

    def test_browser_assets_become_minimal_credential_free_payload(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = pathlib.Path(temporary)
            manifest = self.manifest().encode()
            files = {
                'docker-compose.yml': b'services: {}\n',
                'image-digests.txt': manifest,
                'deploy/nginx/habitreserve-proxy.conf': b'# shared config\n',
                'deploy/nginx/templates/public.conf.template': b'# public config\n',
                'deploy/nginx/admin-templates/admin.conf.template': b'# admin config\n',
                'deploy/monitoring/not-needed.yml': b'not part of the core bootstrap',
            }
            name = 'habitreserve-deploy-v0.0.1.tar.gz'
            with tarfile.open(root / name, 'w:gz') as archive:
                for path, contents in files.items():
                    member = tarfile.TarInfo('./' + path)
                    member.size = len(contents)
                    archive.addfile(member, io.BytesIO(contents))
            (root / 'image-digests.txt').write_bytes(manifest)
            (root / 'SHA256SUMS').write_text('\n'.join(
                hashlib.sha256((root / n).read_bytes()).hexdigest() + '  ' + n
                for n in (name, 'image-digests.txt')))
            output = root / 'inputs.json'
            argv = ['prepare_release.py', '--repository', 'owner/repo', '--assets-dir', str(root), '--output', str(output)]
            with mock.patch('sys.argv', argv), mock.patch.dict('os.environ', {'GITHUB_TOKEN': 'must-not-leak'}), mock.patch('prepare_release.download') as network:
                main()
                network.assert_not_called()
            self.assertNotIn('must-not-leak', output.read_text())
            release = json.loads(output.read_text())['release']
            with tarfile.open(fileobj=io.BytesIO(base64.b64decode(release['config_archive'])), mode='r:gz') as archive:
                self.assertNotIn('deploy/monitoring/not-needed.yml', archive.getnames())
                self.assertEqual(archive.getmember('docker-compose.yml').mode, 0o644)
            (root / name).write_bytes(b'tampered')
            with mock.patch('sys.argv', argv), self.assertRaises(ValueError):
                main()


if __name__ == '__main__':
    unittest.main()
