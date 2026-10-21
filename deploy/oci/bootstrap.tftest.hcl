# All tests use mock OCI responses and command=plan. No live cloud mutations.
mock_provider "oci" {
  mock_data "oci_identity_region_subscriptions" {
    defaults = {
      region_subscriptions = [{ region_name = "us-phoenix-1", is_home_region = true }]
    }
  }
  mock_data "oci_identity_availability_domains" {
    defaults = {
      availability_domains = [{ name = "test:PHX-AD-1" }]
    }
  }
  mock_data "oci_core_shapes" {
    defaults = {
      shapes = [{ name = "VM.Standard.E2.1.Micro" }]
    }
  }
  mock_data "oci_core_images" {
    defaults = {
      images = [{ id = "ocid1.image.oc1.phx.mock" }]
    }
  }
}

variables {
  tenancy_ocid     = "ocid1.tenancy.oc1..mock"
  region           = "us-phoenix-1"
  ssh_public_key   = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockForValidationOnly operator"
  ssh_allowed_cidr = "203.0.113.10/32"
  admin_email      = "owner@example.com"
  release = {
    tag            = "v0.0.1"
    bundle_url     = "https://github.com/tbkmax/go_server_template/releases/download/v0.0.1/habitreserve-deploy-v0.0.1.tar.gz"
    bundle_sha256  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    config_archive = "dGVzdA=="
    images = {
      public   = "ghcr.io/tbkmax/go_server_template-public@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      admin    = "ghcr.io/tbkmax/go_server_template-admin@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      proxy    = "ghcr.io/tbkmax/go_server_template-proxy@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      db       = "ghcr.io/tbkmax/go_server_template-db@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      tls-init = "ghcr.io/tbkmax/go_server_template-tls-init@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
  }
}

run "tunnel_only_bootstrap" {
  command = plan
  assert {
    condition     = oci_core_instance.app.shape == "VM.Standard.E2.1.Micro" && oci_core_instance.app.source_details[0].boot_volume_size_in_gbs == "50"
    error_message = "Bootstrap must stay within its intended Always Free footprint."
  }
  assert {
    condition     = length([for rule in oci_core_security_list.public.ingress_security_rules : rule if rule.protocol == "6"]) == 1
    error_message = "Tunnel-only bootstrap must expose only SSH."
  }
  assert {
    condition     = oci_core_instance.app.availability_domain == "test:PHX-AD-1" && oci_core_instance.app.source_details[0].source_id == "ocid1.image.oc1.phx.mock"
    error_message = "AD and compatible Ubuntu image discovery must work."
  }
}

run "public_domain_ports" {
  command = plan
  variables { public_host = "habit.example.com" }
  assert {
    condition     = length([for rule in oci_core_security_list.public.ingress_security_rules : rule if rule.protocol == "6"]) == 3
    error_message = "Public-domain mode should expose only SSH, HTTP and HTTPS."
  }
}

run "reject_non_home_region" {
  command = plan
  variables { region = "us-ashburn-1" }
  expect_failures = [oci_core_instance.app]
}

run "reject_open_ssh" {
  command = plan
  variables { ssh_allowed_cidr = "0.0.0.0/0" }
  expect_failures = [var.ssh_allowed_cidr]
}

run "ssh_public_key_with_clipboard_whitespace" {
  command = plan
  variables { ssh_public_key = " \r\nssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockForValidationOnly operator\r\n " }
  assert {
    condition     = oci_core_instance.app.metadata["ssh_authorized_keys"] == "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockForValidationOnly operator"
    error_message = "Strip surrounding clipboard whitespace before installing the SSH key."
  }
}

run "reject_multiple_ssh_keys" {
  command = plan
  variables { ssh_public_key = "ssh-ed25519 AAAA first\nssh-ed25519 AAAA second" }
  expect_failures = [var.ssh_public_key]
}

run "reject_ssh_private_key" {
  command = plan
  variables { ssh_public_key = "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----" }
  expect_failures = [var.ssh_public_key]
}

run "reject_ssh_key_path" {
  command = plan
  variables { ssh_public_key = "C:/Users/operator/.ssh/habitreserve_oci.pub" }
  expect_failures = [var.ssh_public_key]
}
