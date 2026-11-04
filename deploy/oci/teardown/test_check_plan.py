import copy
import unittest
from check_plan import check


INSTANCE = 'ocid1.instance.oc1.phx.test'


def plan():
    types = {
        'oci_core_instance.app': 'oci_core_instance',
        'oci_core_vcn.main': 'oci_core_vcn',
    }
    prior = [{'address': address, 'type': kind, 'mode': 'managed',
              'values': {'id': INSTANCE if kind == 'oci_core_instance' else 'ocid1.vcn.test'}}
             for address, kind in types.items()]
    return {'prior_state': {'values': {'root_module': {'resources': prior}}},
            'resource_changes': [
                {'address': item['address'], 'type': item['type'], 'mode': 'managed',
                 'change': {'actions': ['delete']}} for item in prior]}


class CheckPlanTests(unittest.TestCase):
    def test_exact_delete(self):
        check(plan(), INSTANCE)

    def test_rejects_wrong_instance_extra_resource_and_update(self):
        for change in ('wrong-instance', 'extra', 'update'):
            with self.subTest(change=change), self.assertRaises(ValueError):
                candidate = copy.deepcopy(plan())
                if change == 'wrong-instance':
                    check(candidate, 'ocid1.instance.oc1.phx.other')
                elif change == 'extra':
                    candidate['prior_state']['values']['root_module']['resources'].append(
                        {'address': 'oci_core_volume.other', 'type': 'oci_core_volume', 'mode': 'managed'})
                    check(candidate, INSTANCE)
                else:
                    candidate['resource_changes'][0]['change']['actions'] = ['update']
                    check(candidate, INSTANCE)


if __name__ == '__main__':
    unittest.main()
