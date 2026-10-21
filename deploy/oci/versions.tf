terraform {
  required_version = "~> 1.16.0"
  required_providers {
    oci = {
      source  = "oracle/oci"
      version = "~> 7.0"
    }
  }
  backend "oci" {
    bucket    = "terraform-state-bucket"
    namespace = "axqexnzoiwqp"
    key       = "habitreserve/bootstrap/terraform.tfstate"
  }
}

# Provider reads TF_VAR_* or uppercase OCI_*; backend uses lowercase suffixes
# such as OCI_user_ocid. The workflow exports both forms. Never put keys in tfvars.
provider "oci" {
  tenancy_ocid = var.tenancy_ocid
  region       = var.region
}
