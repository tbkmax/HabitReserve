variable "tenancy_ocid" {
  type = string
}

variable "region" {
  type = string
}

variable "compartment_ocid" {
  type = string
  validation {
    condition     = startswith(var.compartment_ocid, "ocid1.compartment.")
    error_message = "Supply the VM and secret compartment OCID."
  }
}

variable "ghcr_secret_ocid" {
  type = string
  validation {
    condition     = startswith(var.ghcr_secret_ocid, "ocid1.vaultsecret.")
    error_message = "Supply the existing GHCR Vault secret OCID."
  }
}

resource "oci_identity_dynamic_group" "bootstrap_vm" {
  compartment_id = var.tenancy_ocid
  name           = "habitreserve-bootstrap-instances"
  description    = "HabitReserve bootstrap VM instance principal"
  matching_rule  = "instance.compartment.id = '${var.compartment_ocid}'"
}

resource "oci_identity_policy" "bootstrap_vm_secret" {
  compartment_id = var.compartment_ocid
  name           = "habitreserve-bootstrap-vm-secret"
  description    = "Allow HabitReserve bootstrap VMs to read only the GHCR token"
  statements = [
    "Allow dynamic-group ${oci_identity_dynamic_group.bootstrap_vm.name} to read secret-bundles in compartment id ${var.compartment_ocid} where target.secret.id = '${var.ghcr_secret_ocid}'"
  ]
}
