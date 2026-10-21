locals {
  # v0.0.1 is AMD64. Never silently substitute a paid shape or emulate AMD on ARM.
  shape = "VM.Standard.E2.1.Micro"
}

data "oci_identity_region_subscriptions" "tenancy" {
  tenancy_id = var.tenancy_ocid
}

variable "tenancy_ocid" {
  type        = string
  description = "Same tenancy as OCI_tenancy_ocid; used for home-region and AD checks."
}
variable "region" {
  type        = string
  default     = "us-phoenix-1"
  description = "Same region as OCI_region; must be the tenancy home region."
}

data "oci_identity_availability_domains" "available" {
  compartment_id = var.tenancy_ocid
}
data "oci_core_shapes" "available" {
  for_each            = toset([for ad in data.oci_identity_availability_domains.available.availability_domains : ad.name])
  compartment_id      = var.compartment_ocid
  availability_domain = each.value
}
locals {
  eligible_ads = sort([for name, result in data.oci_core_shapes.available : name if contains([for shape in result.shapes : shape.name], local.shape)])
  selected_ad  = var.availability_domain != "" ? var.availability_domain : try(local.eligible_ads[0], "")
}
data "oci_core_images" "ubuntu" {
  compartment_id           = var.compartment_ocid
  operating_system         = "Canonical Ubuntu"
  operating_system_version = "24.04"
  shape                    = local.shape
  state                    = "AVAILABLE"
  sort_by                  = "TIMECREATED"
  sort_order               = "DESC"
}

resource "oci_core_vcn" "main" {
  compartment_id = var.compartment_ocid
  cidr_blocks    = ["10.42.0.0/16"]
  display_name   = "habitreserve"
  dns_label      = "habitreserve"
}
resource "oci_core_internet_gateway" "main" {
  compartment_id = var.compartment_ocid
  vcn_id         = oci_core_vcn.main.id
  display_name   = "habitreserve"
  enabled        = true
}
resource "oci_core_route_table" "public" {
  compartment_id = var.compartment_ocid
  vcn_id         = oci_core_vcn.main.id
  route_rules {
    destination       = "0.0.0.0/0"
    destination_type  = "CIDR_BLOCK"
    network_entity_id = oci_core_internet_gateway.main.id
  }
}
resource "oci_core_security_list" "public" {
  compartment_id = var.compartment_ocid
  vcn_id         = oci_core_vcn.main.id
  display_name   = "habitreserve-web-and-operator-ssh"
  egress_security_rules {
    protocol    = "all"
    destination = "0.0.0.0/0"
  }
  dynamic "ingress_security_rules" {
    for_each = merge({ "22" = var.ssh_allowed_cidr }, var.public_host == "localhost" ? {} : { "80" = "0.0.0.0/0", "443" = "0.0.0.0/0" })
    content {
      protocol = "6"
      source   = ingress_security_rules.value
      tcp_options {
        min = tonumber(ingress_security_rules.key)
        max = tonumber(ingress_security_rules.key)
      }
    }
  }
  ingress_security_rules {
    protocol = "1"
    source   = "0.0.0.0/0"
    icmp_options {
      type = 3
      code = 4
    }
  }
}
resource "oci_core_subnet" "public" {
  compartment_id             = var.compartment_ocid
  vcn_id                     = oci_core_vcn.main.id
  cidr_block                 = "10.42.1.0/24"
  display_name               = "habitreserve"
  dns_label                  = "app"
  route_table_id             = oci_core_route_table.public.id
  security_list_ids          = [oci_core_security_list.public.id]
  prohibit_public_ip_on_vnic = false
}

locals {
  bootstrap_config = jsonencode({
    public_host      = var.public_host
    admin_email      = var.admin_email
    release          = var.release
    ghcr_secret_ocid = var.ghcr_secret_ocid
    ghcr_username    = var.ghcr_username
  })
  cloud_init = "#cloud-config\n${yamlencode({
    ssh_pwauth   = false
    disable_root = true
    write_files = [
      { path = "/opt/habitreserve/bootstrap.json", permissions = "0600", encoding = "b64", content = base64encode(local.bootstrap_config) },
      { path = "/opt/habitreserve/bootstrap.sh", permissions = "0700", encoding = "b64", content = filebase64("${path.module}/bootstrap.sh") },
      { path = "/opt/habitreserve/activate.sh", permissions = "0700", encoding = "b64", content = filebase64("${path.module}/activate.sh") },
      { path = "/opt/habitreserve/compose.oci.yml", permissions = "0600", encoding = "b64", content = filebase64("${path.module}/compose.oci.yml") },
      { path = "/opt/habitreserve/registry_login.py", permissions = "0700", encoding = "b64", content = filebase64("${path.module}/registry_login.py") }
    ]
    runcmd = [["bash", "/opt/habitreserve/bootstrap.sh"]]
  })}"
}

resource "oci_core_instance" "app" {
  compartment_id       = var.compartment_ocid
  availability_domain  = local.selected_ad
  display_name         = "habitreserve-bootstrap"
  shape                = local.shape
  preserve_boot_volume = true
  source_details {
    source_type             = "image"
    source_id               = var.image_ocid != "" ? var.image_ocid : try(data.oci_core_images.ubuntu.images[0].id, "")
    boot_volume_size_in_gbs = 50
    boot_volume_vpus_per_gb = 10
  }
  create_vnic_details {
    subnet_id        = oci_core_subnet.public.id
    assign_public_ip = true
    hostname_label   = "habitreserve"
  }
  metadata = {
    ssh_authorized_keys = trimspace(var.ssh_public_key)
    user_data           = base64gzip(local.cloud_init)
  }
  # Make internet routing available before cloud-init attempts downloads.
  depends_on = [oci_core_internet_gateway.main, oci_core_route_table.public]
  lifecycle {
    prevent_destroy = true
    # Image discovery is for initial launch, never automatic OS replacement.
    ignore_changes = [source_details[0].source_id]
    precondition {
      condition     = contains([for r in data.oci_identity_region_subscriptions.tenancy.region_subscriptions : r.region_name if r.is_home_region], var.region)
      error_message = "Always Free compute and boot storage must use the tenancy home region."
    }
    precondition {
      condition     = contains(local.eligible_ads, local.selected_ad)
      error_message = "The selected AD does not advertise VM.Standard.E2.1.Micro. No paid fallback is allowed."
    }
    precondition {
      condition     = var.image_ocid != "" || length(data.oci_core_images.ubuntu.images) > 0
      error_message = "No compatible Ubuntu 24.04 image found; supply its platform image OCID explicitly."
    }
    precondition {
      condition     = length(base64gzip(local.cloud_init)) <= 30000
      error_message = "Cloud-init exceeds the safe OCI metadata budget."
    }
  }
}
