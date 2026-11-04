import copy
import unittest
from check_plan import check
from check_destroy_plan import check as check_destroy


COMPARTMENT = 'ocid1.compartment.oc1..test'
SECRET = 'ocid1.vaultsecret.oc1.phx.test'


def plan():
    return {'resource_changes': [
        {'address': 'oci_identity_dynamic_group.bootstrap_vm',
         'type': 'oci_identity_dynamic_group', 'mode': 'managed',
         'change': {'actions': ['create'], 'after': {
             'name': 'habitreserve-bootstrap-instances',
             'matching_rule': f"instance.compartment.id = '{COMPARTMENT}'"}}},
        {'address': 'oci_identity_policy.bootstrap_vm_secret',
         'type': 'oci_identity_policy', 'mode': 'managed',
         'change': {'actions': ['create'], 'after': {'compartment_id': COMPARTMENT, 'statements': [
             'Allow dynamic-group habitreserve-bootstrap-instances to read secret-bundles '
             f"in compartment id {COMPARTMENT} where target.secret.id = '{SECRET}'"]}}},
    ]}


class CheckPlanTests(unittest.TestCase):
    def test_expected_creates_and_noops(self):
        check(plan(), COMPARTMENT, SECRET)
        noops = plan()
        for item in noops['resource_changes']:
            item['change']['actions'] = ['no-op']
        check(noops, COMPARTMENT, SECRET)

    def test_rejects_mutation_or_broad_access(self):
        for mutation in ('update', 'delete', 'extra', 'broad'):
            with self.subTest(mutation=mutation), self.assertRaises(ValueError):
                candidate = copy.deepcopy(plan())
                if mutation == 'extra':
                    candidate['resource_changes'].append(candidate['resource_changes'][0])
                elif mutation == 'broad':
                    candidate['resource_changes'][1]['change']['after']['statements'] = [
                        'Allow dynamic-group habitreserve-bootstrap-instances to read secret-bundles in tenancy']
                else:
                    candidate['resource_changes'][0]['change']['actions'] = [mutation]
                check(candidate, COMPARTMENT, SECRET)

    def test_delete_guard_rejects_unrelated_or_changed_resources(self):
        candidate = plan()
        candidate['prior_state'] = {'values': {'root_module': {'resources': [
            {'address': item['address'], 'type': item['type'], 'mode': 'managed'}
            for item in candidate['resource_changes']]}}}
        for item in candidate['resource_changes']:
            item['change']['actions'] = ['delete']
        check_destroy(candidate)
        candidate['resource_changes'][0]['change']['actions'] = ['update']
        with self.assertRaises(ValueError):
            check_destroy(candidate)


if __name__ == '__main__':
    unittest.main()
