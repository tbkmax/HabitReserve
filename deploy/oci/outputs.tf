output "public_ip" {
  value = oci_core_instance.app.public_ip
}
output "instance_ocid" {
  value = oci_core_instance.app.id
}
output "image_ocid" {
  value = oci_core_instance.app.source_details[0].source_id
}
output "next_step" {
  value = var.public_host == "localhost" ? "After cloud-init finishes, in PowerShell use ssh -i \"$HOME/.ssh/habitreserve_oci\" -L 443:127.0.0.1:443 -L 8444:127.0.0.1:8444 ubuntu@${oci_core_instance.app.public_ip}. Trust the VM localhost certificate before opening https://localhost and https://localhost:8444/login. See doc/Detail/oracle_bootstrap.md." : "Point the A record for ${var.public_host} to ${oci_core_instance.app.public_ip}, remove conflicting AAAA records, then SSH with your matching private key as ubuntu and run: sudo /opt/habitreserve/activate.sh ${oci_core_instance.app.public_ip}"
}
