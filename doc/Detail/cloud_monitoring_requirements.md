# Cloud monitoring requirements

Status: planned; complete and verify these requirements on the actual cloud
deployment before public launch. This document describes the target state, not
the current VirtualBox configuration. It is provider-neutral so the monitoring
stack can move from Oracle to another host without redesigning the application.

## Current baseline

The default [Compose stack](../docker-compose.yml) runs Prometheus,
Alertmanager, Grafana, exporters, and Mailpit on the application host. Grafana
and Mailpit publish host ports 3000 and 8025 through
`MONITORING_HOST_BIND_IP`, which defaults to `127.0.0.1`. Prometheus,
Alertmanager, exporters, and Go metrics listeners have no published host
ports. The local [Alertmanager configuration](../deploy/monitoring/alertmanager.local.yml)
sends alerts only to Mailpit. The bundled Blackbox probes run inside the same
VM, so they cannot report the loss of that VM or its public network. Backup
metrics require an operator's scheduled backup and verified off-host upload.

## Requirements before cloud exposure

### CM-1: Private operator access

- Set `MONITORING_HOST_BIND_IP=127.0.0.1` in the cloud `.env`. Do not copy the
  VirtualBox NAT override `0.0.0.0` to the cloud host.
- Allow internet-wide inbound traffic only for the application's required
  HTTP/HTTPS ports 80/443. Restrict SSH to an operator address or managed
  access path.
  Keep 3000, 8025, 9090, 9093, exporter ports, Go metrics ports, and database
  ports closed in both cloud and host firewalls. Preserve the admin service's
  existing loopback/private-network boundary.
- View Grafana through an SSH tunnel or private VPN. For a default Oracle Linux
  image, an operator can run
  `ssh -i <private-key> -N -L 127.0.0.1:3000:127.0.0.1:3000 opc@<vm-ip>`
  and open `http://localhost:3000`. Use the actual SSH username for other
  images. The browser-to-local-tunnel hop is loopback; SSH encrypts the remote
  hop. Keep Grafana authentication enabled.
- Verify from a machine outside the cloud network that the public HTTPS app
  works and direct connections to 3000/8025 and metrics ports fail. Verify the
  tunnel opens the provisioned dashboard and Grafana can query Prometheus.
  If a browser-accessible monitoring URL is later required, design a separate
  authenticated HTTPS ingress and update Grafana's root URL; do not publish
  raw port 3000.

### CM-2: Real alert delivery

- Replace Mailpit delivery before launch with a protected, externally
  reachable receiver such as an SMTP mailbox. Set `ALERTMANAGER_CONFIG_FILE`
  to an absolute path outside the repository and keep credentials out of Git,
  images, and ordinary logs. Make the configuration readable by the
  Alertmanager container identity.
- Remove or disable Mailpit in the production deployment so its test inbox is
  not mistaken for an incident channel. Keep local Compose testing available.
- Name an alert owner and escalation path. Test a firing notification and its
  resolution end to end. Confirm the owner receives notifications without
  access to the application VM; links in notifications must be usable through
  the chosen private access path or be omitted.

### CM-3: Independent availability detection

- Run an HTTPS probe of the real public hostname from outside the application
  VM and its network, including DNS, TLS validity, and response health. Route
  its failures to an operator through a channel that still works when the VM
  is offline.
- Treat the in-Compose Prometheus/Alertmanager pair as a single-host starting
  point. Decide whether to move it to an independent host with private scrape
  access for production resilience. Do not expose metrics endpoints publicly
  merely to enable remote scraping.
- Demonstrate in a controlled drill that an application-VM outage produces an
  external notification. Record the probe location, ownership, and recovery
  procedure.

### CM-4: Backup evidence and recovery

- Choose and record the production RPO/RTO, backup schedule, off-host storage,
  encryption and key-recovery owner, retention, and incident owner. Schedule
  local backup status collection and encrypted off-host uploads with remote
  checksum verification. Call
  [`record_verified_offhost_backup.sh`](../scripts/record_verified_offhost_backup.sh)
  only after that remote verification; do not write a synthetic success metric.
- Verify that `backup_local.prom` and `backup_offhost.prom` are visible to Node
  Exporter, that missing/stale/failing backups reach the real alert receiver,
  and that the chosen alert ages match the actual backup schedule and RPO.
- Restore a real off-host backup into an isolated environment and record the
  result before enabling destructive account jobs. Follow
  [database backup and recovery](database_backup_and_recovery.md).

## Release evidence

Record the cloud `.env` values relevant to port binding and alert routing
without copying secrets; the cloud and host firewall checks; a successful SSH
tunnel and dashboard query; Prometheus and Alertmanager configuration checks;
firing/resolved alert delivery; an external VM-outage notification; and the
off-host backup restore drill. Recheck these after changes to Compose networks,
Grafana, Alertmanager, firewall rules, or backup jobs. The implementation work
is tracked in the [monitoring backlog](../deploy/monitoring/doc/backlog.md) and
the [predeployment checklist](../TODO.md).
