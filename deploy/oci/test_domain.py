import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import configure_domain as domain
from domain_network import check_dns, desired_rules, rule, state_ids, validate_host


class NetworkTests(unittest.TestCase):
    def test_host_and_dns_fail_before_ingress_changes(self):
        for host in ('localhost', '', 'https://example.com', 'app.example.com:443',
                     'example.com;id', '*.example.com', 'A.example.com', 'a' * 64 + '.com'):
            with self.subTest(host=host), self.assertRaises(ValueError):
                validate_host(host)
        validate_host('app.example.com')
        def answer(ip):
            return (2, 1, 6, '', (ip, 80))
        with patch('domain_network.socket.getaddrinfo', return_value=[answer('203.0.113.1')]):
            check_dns('app.example.com', '203.0.113.1')
        for answers in ([], [answer('203.0.113.2')], [answer('203.0.113.1'), answer('::1')]):
            with patch('domain_network.socket.getaddrinfo', return_value=answers), self.assertRaises(ValueError):
                check_dns('app.example.com', '203.0.113.1')

    def test_refuses_unrelated_or_incomplete_bootstrap_state(self):
        state = {'resources': [{'mode': 'managed', 'type': kind, 'name': name,
                               'instances': [{'attributes': {'id': identifier}}]}
                              for kind, name, identifier in [('oci_core_instance', 'app', 'vm1'),
                                  ('oci_core_subnet', 'public', 'subnet1'),
                                  ('oci_core_security_list', 'public', 'list1')]]}
        self.assertEqual(state_ids(state, 'vm1')['oci_core_security_list.public'], 'list1')
        with self.assertRaises(ValueError):
            state_ids(state, 'other-vm')
        state['resources'].pop()
        with self.assertRaises(ValueError):
            state_ids(state, 'vm1')

    def test_cleanup_preserves_operator_and_concurrent_rules(self):
        existing = [rule(22, '203.0.113.2/32', 'operator'), rule(443, '0.0.0.0/0', 'existing https')]
        record = {'marker': 'test-run', 'runner_ip': '203.0.113.3'}
        updated = desired_rules(existing, record)
        self.assertEqual(len(updated), 4)
        self.assertEqual(desired_rules(updated, record), updated)
        other = rule(22, '203.0.113.4/32', 'another operator')
        updated.append(other)
        cleaned = desired_rules(updated, record, cleanup=True, success=True)
        self.assertIn(other, cleaned)
        self.assertTrue(all(r in cleaned for r in existing))
        self.assertFalse(any(r['description'] == 'test-run:ssh' for r in cleaned))
        self.assertEqual(desired_rules(updated, record, cleanup=True), existing + [other])

    def test_updates_ingress_with_etag_preserving_other_fields(self):
        try:
            import oci
        except ImportError:
            self.skipTest('OCI SDK test runs in the Linux workflow')
        from unittest.mock import Mock
        from domain_network import update
        network = Mock()
        network.get_security_list.return_value = Mock(headers={'etag': 'version-1'}, data=Mock(
            ingress_security_rules=[oci.core.models.IngressSecurityRule(protocol='1', source='0.0.0.0/0',
                source_type='CIDR_BLOCK', icmp_options=oci.core.models.IcmpOptions(type=3, code=4))]))
        record = {'marker': 'test-run', 'runner_ip': '203.0.113.3', 'security_list': 'list1'}
        update(network, record)
        args, kwargs = network.update_security_list.call_args
        self.assertEqual(kwargs, {'if_match': 'version-1'})
        self.assertEqual(args[1].ingress_security_rules[0].icmp_options.code, 4)
        self.assertIsNone(args[1].egress_security_rules)
        self.assertEqual(args[1].ingress_security_rules[1].tcp_options.destination_port_range.min, 22)

    def test_etag_conflict_reloads_concurrent_ingress(self):
        try:
            import oci
        except ImportError:
            self.skipTest('OCI SDK test runs in the Linux workflow')
        from unittest.mock import Mock
        from domain_network import update
        network = Mock()
        operator = oci.core.models.IngressSecurityRule(protocol='6', source='203.0.113.9/32', source_type='CIDR_BLOCK')
        network.get_security_list.side_effect = [
            Mock(headers={'etag': 'old'}, data=Mock(ingress_security_rules=[])),
            Mock(headers={'etag': 'new'}, data=Mock(ingress_security_rules=[operator]))]
        network.update_security_list.side_effect = [oci.exceptions.ServiceError(412, 'conflict', {}, 'changed'), None]
        with patch('domain_network.time.sleep'):
            update(network, {'marker': 'test-run', 'runner_ip': '203.0.113.3', 'security_list': 'list1'})
        args, kwargs = network.update_security_list.call_args
        self.assertEqual(kwargs['if_match'], 'new')
        self.assertEqual(args[1].ingress_security_rules[0].source, '203.0.113.9/32')


class MigrationTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        base = Path(self.temporary.name)
        self.root, self.le = base / 'habitreserve', base / 'letsencrypt'
        self.root.mkdir()
        self.env = ('POSTGRES_PASSWORD=preserve-test-value\nJWT_SECRET=preserve-test-signing-value\n'
                    'PUBLIC_HOST=localhost\nWEBAUTHN_RP_ID=localhost\nWEBAUTHN_ORIGIN=https://localhost\n'
                    'TLS_CERTS_DIR=/opt/habitreserve/public-tls\n')
        (self.root / '.env').write_text(self.env)
        (self.root / 'bootstrap.json').write_text(json.dumps({'public_host': 'localhost', 'admin_email': 'owner@example.com'}))
        (self.root / 'bootstrap.complete').touch()
        (self.root / 'activation.complete').touch()
        (self.root / 'public-tls').mkdir()
        (self.root / 'public-tls/tls.crt').write_text('old-certificate')
        (self.root / 'public-tls/tls.key').write_text('old-key-fixture')
        self.calls = []
        self.fail = None
        for target, value in [('ROOT', self.root), ('LE', self.le)]:
            patcher = patch.object(domain, target, value)
            patcher.start()
            self.addCleanup(patcher.stop)
        patcher = patch.object(domain, 'run', side_effect=self.fake_run)
        patcher.start()
        self.addCleanup(patcher.stop)
        patcher = patch.object(domain.socket, 'getaddrinfo', return_value=[(2, 1, 6, '', ('203.0.113.1', 80))])
        patcher.start()
        self.addCleanup(patcher.stop)

    def fake_run(self, *args, **kwargs):
        self.calls.append(args)
        if self.fail and self.fail(args):
            raise subprocess.CalledProcessError(1, args)
        output, code = '', 0
        if args[:3] == ('systemctl', 'is-active', '--quiet'):
            code = 3
        if args[:3] == ('systemctl', 'is-enabled', '--quiet'):
            code = 1
        if args[:3] == ('habitreserve-compose', 'config', '--format'):
            output = json.dumps({'services': {'admin-proxy': {'volumes': [
                {'source': str(self.root / 'admin-tls'), 'target': '/etc/nginx/tls'}]}}})
        if args[:2] == ('habitreserve-compose', 'ps'):
            output = 'proxy-container-id'
        if args[:2] == ('certbot', 'certonly'):
            path = self.le / 'live/habitreserve'
            path.mkdir(parents=True, exist_ok=True)
            (path / 'privkey.pem').write_text('new-key-fixture')
            (path / 'fullchain.pem').write_text('new-certificate')
        if args[0] == 'install':
            Path(args[-1]).write_text(Path(args[-2]).read_text())
        if args[0] == 'curl':
            output = '308 https://app.example.com/health' if '--write-out' in args else 'OK'
        return subprocess.CompletedProcess(args, code, output)

    def test_success_updates_origin_and_cd_metadata_and_preserves_secrets(self):
        domain.configure('app.example.com', '203.0.113.1')
        env = (self.root / '.env').read_text()
        self.assertIn('POSTGRES_PASSWORD=preserve-test-value', env)
        self.assertIn('WEBAUTHN_ORIGIN=https://app.example.com', env)
        self.assertEqual(json.loads((self.root / 'bootstrap.json').read_text())['public_host'], 'app.example.com')
        self.assertEqual((self.root / 'public-tls/tls.crt').read_text(), 'new-certificate')
        self.assertTrue((self.le / 'renewal-hooks/post/habitreserve').exists())
        self.assertIn(('certbot', 'renew', '--cert-name', 'habitreserve', '--dry-run'), self.calls)
        self.assertFalse((self.root / 'domain.pending').exists())
        self.assertFalse(any('admin' in call[1:] or 'db' in call[1:] for call in self.calls))

    def test_certificate_failure_and_failed_renewal_restore_previous_configuration(self):
        for stage in ('certonly', 'renew'):
            with self.subTest(stage=stage):
                self.fail = lambda args: args[:2] == ('certbot', stage)
                with self.assertRaises(subprocess.CalledProcessError):
                    domain.configure('app.example.com', '203.0.113.1')
                self.assertEqual((self.root / '.env').read_text(), self.env)
                self.assertEqual(json.loads((self.root / 'bootstrap.json').read_text())['public_host'], 'localhost')
                self.assertEqual((self.root / 'public-tls/tls.crt').read_text(), 'old-certificate')
                self.assertFalse((self.le / 'live/habitreserve').exists())
                self.assertFalse((self.root / 'domain.pending').exists())

    def test_failed_rollback_keeps_recovery_record_and_next_run_recovers(self):
        self.fail = lambda args: args[:2] == ('certbot', 'renew') or (args[0] == 'habitreserve-compose' and args[-1] == 'app')
        with self.assertRaises(subprocess.CalledProcessError):
            domain.configure('app.example.com', '203.0.113.1')
        self.assertTrue((self.root / 'domain.pending').exists())
        self.fail = None
        domain.configure('app.example.com', '203.0.113.1')
        self.assertFalse((self.root / 'domain.pending').exists())

    def test_duplicate_env_rejected_and_values_not_interpolated(self):
        with self.assertRaises(ValueError):
            domain.replace_env('PUBLIC_HOST=a\nPUBLIC_HOST=b\n', 'example.com')
        original = 'SECRET=$literal\n# preserved\n'
        self.assertTrue(domain.replace_env(original, 'example.com').startswith(original))

    @unittest.skipIf(os.name == 'nt', 'Certbot symlinks are verified on the Linux runner')
    def test_rollback_restores_certbot_symlinks_and_archive(self):
        archive = self.le / 'archive/habitreserve'
        live = self.le / 'live/habitreserve'
        archive.mkdir(parents=True)
        live.mkdir(parents=True)
        (archive / 'privkey1.pem').write_text('previous-lineage-key')
        (archive / 'fullchain1.pem').write_text('previous-lineage-chain')
        (live / 'privkey.pem').symlink_to('../../archive/habitreserve/privkey1.pem')
        (live / 'fullchain.pem').symlink_to('../../archive/habitreserve/fullchain1.pem')
        self.fail = lambda args: args[:2] == ('certbot', 'renew')
        with self.assertRaises(subprocess.CalledProcessError):
            domain.configure('app.example.com', '203.0.113.1')
        self.assertTrue((live / 'privkey.pem').is_symlink())
        self.assertEqual((live / 'privkey.pem').read_text(), 'previous-lineage-key')


if __name__ == '__main__':
    unittest.main()
