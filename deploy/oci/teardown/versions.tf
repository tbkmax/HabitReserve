# Deliberately contains no managed resources. The dedicated deletion workflow
# uses the bootstrap state and destroys only addresses approved by its guard.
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

variable "tenancy_ocid" { type = string }
variable "region" { type = string }

provider "oci" {
  tenancy_ocid = var.tenancy_ocid
  region       = var.region
}
