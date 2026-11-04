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
    key       = "habitreserve/bootstrap-iam/terraform.tfstate"
  }
}

provider "oci" {
  tenancy_ocid = var.tenancy_ocid
  region       = var.region
}
