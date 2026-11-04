import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest import mock

import boot_volume
import state_inventory
import state_objects


INSTANCE = 'ocid1.instance.oc1.phx.test'
COMPARTMENT = 'ocid1.compartment.oc1..test'
VOLUME = 'ocid1.bootvolume.oc1.phx.test'


class CleanupTests(unittest.TestCase):
    def test_empty_state_inventory_is_valid(self):
        with tempfile.TemporaryDirectory() as root:
            path = Path(root, 'empty.json')
            path.write_text('{"format_version":"1.0"}')
            self.assertEqual(state_inventory.managed(path), [])

    def test_captures_only_expected_vm_and_boot_volume(self):
        compute = mock.Mock()
        compute.get_instance.return_value.data = SimpleNamespace(
            compartment_id=COMPARTMENT, display_name='habitreserve-bootstrap',
            shape='VM.Standard.E2.1.Micro', availability_domain='test:PHX-AD-1')
        compute.list_boot_volume_attachments.return_value.data = [SimpleNamespace(
            lifecycle_state='ATTACHED', boot_volume_id=VOLUME)]
        with tempfile.TemporaryDirectory() as root:
            path = str(Path(root, 'volume.json'))
            boot_volume.capture(path, INSTANCE, COMPARTMENT, compute)
            self.assertEqual(json.loads(Path(path).read_text())['boot_volume_id'], VOLUME)
            with self.assertRaises(FileExistsError):
                boot_volume.capture(path, INSTANCE, COMPARTMENT, compute)

    def test_deletes_only_captured_volume_after_detach(self):
        storage = mock.Mock()
        storage.get_boot_volume.side_effect = [
            SimpleNamespace(data=SimpleNamespace(compartment_id=COMPARTMENT, lifecycle_state='AVAILABLE')),
            SimpleNamespace(data=SimpleNamespace(compartment_id=COMPARTMENT, lifecycle_state='TERMINATED')),
        ]
        with tempfile.TemporaryDirectory() as root, mock.patch('boot_volume.time.sleep'):
            path = Path(root, 'volume.json')
            path.write_text(json.dumps({'instance_id': INSTANCE, 'compartment_id': COMPARTMENT,
                                        'boot_volume_id': VOLUME}))
            boot_volume.delete(str(path), INSTANCE, COMPARTMENT, storage)
        storage.delete_boot_volume.assert_called_once_with(VOLUME)

    def test_state_version_listing_filters_exact_key(self):
        key = state_objects.KEYS[0]
        client = mock.Mock()
        client.list_object_versions.return_value = SimpleNamespace(
            data=SimpleNamespace(items=[SimpleNamespace(name=key, version_id='v1'),
                                        SimpleNamespace(name=key + '.other', version_id='v2')]),
            headers={})
        self.assertEqual([item.version_id for item in state_objects.versions(client, key)], ['v1'])

    def test_state_purge_refuses_live_lock(self):
        client = mock.Mock()
        with mock.patch('state_objects.exists', return_value=True), self.assertRaises(ValueError):
            state_objects.purge(client)
        client.delete_object.assert_not_called()


if __name__ == '__main__':
    unittest.main()
