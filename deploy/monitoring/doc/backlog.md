# Monitoring deployment backlog

## How to use this backlog

These are open release gates for the first public cloud deployment. Complete
each item on the real host, attach the evidence listed in
[cloud monitoring requirements](../../../doc/cloud_monitoring_requirements.md),
and then check the corresponding entry in [TODO.md](../../../TODO.md).
Local VirtualBox success is not cloud verification.

## Before public cloud launch

### [ ] CM-1 - Keep monitoring access private

- **Problem or opportunity:** The current VirtualBox `.env` uses
  `MONITORING_HOST_BIND_IP=0.0.0.0` to cross NAT; carrying it into cloud would
  bind Grafana and Mailpit on every host interface.
- **Desired outcome:** Operators reach Grafana through SSH or a private VPN,
  while only the public app's intended ports are internet-facing.
- **Scope:** Cloud `.env`, Compose host bindings, cloud/host firewall rules,
  operator access instructions; preserve public and admin network separation.
- **Acceptance criteria:** Cloud binding is `127.0.0.1`; direct external access
  to 3000/8025/metrics/database ports fails; the SSH tunnel opens Grafana and
  its Prometheus dashboard; Grafana sign-in remains required.
- **Dependencies and risks:** Requires the cloud host, operator SSH keys, and
  working public HTTPS. Do not lock out the operator while changing firewall
  rules. A future public monitoring URL requires its own authenticated HTTPS
  design.
- **Verification:** Inspect resolved `docker compose config` without exposing
  secrets; test the tunnel and external port reachability from another network.
- **Priority:** P0 before public launch because exposed operator interfaces
  would compromise the deployment boundary.

### [ ] CM-2 - Replace the local test inbox with real alert delivery

- **Problem or opportunity:** Checked-in Alertmanager configuration delivers
  only to Mailpit on the same VM, so nobody is notified remotely.
- **Desired outcome:** A named operator receives actionable firing and
  resolved alerts through an independent mailbox or equivalent receiver.
- **Scope:** Protected Alertmanager configuration, `ALERTMANAGER_CONFIG_FILE`,
  production Compose treatment of Mailpit, alert ownership, operator runbook.
- **Acceptance criteria:** Production alerts no longer target Mailpit; Mailpit
  is disabled or removed from production; receiver credentials are protected;
  a test alert and resolution reach the owner; notification links are usable or
  omitted.
- **Dependencies and risks:** Requires a chosen receiver and credentials.
  Keep local Mailpit testing available. Rotate any exposed receiver secret and
  retain a known-good config for rollback.
- **Verification:** `amtool check-config`, controlled firing/resolution test,
  delivery confirmation outside the VM, and production Compose inspection.
- **Priority:** P0 before public launch because undelivered alerts create a
  false sense of monitoring coverage.

### [ ] CM-3 - Detect loss of the VM from outside it

- **Problem or opportunity:** In-VM probes and Alertmanager stop with the VM
  and cannot report host, DNS, TLS, or upstream network failure.
- **Desired outcome:** An independent HTTPS probe notifies an operator during
  an application-VM outage.
- **Scope:** External probe location, real hostname, DNS/TLS/HTTPS checks,
  alert routing, and a decision on an independent Prometheus/Alertmanager host.
- **Acceptance criteria:** Controlled outage drill causes an alert outside the
  VM; probe and notification remain available while the VM is offline; metrics
  are not made public to support remote scraping.
- **Dependencies and risks:** Requires a separate failure domain and a
  reachable notification path. Record who operates that monitor and how to
  recover it. A second monitoring host may be staged separately from the first
  independent uptime probe.
- **Verification:** Record probe location and an observed outage notification
  from a controlled drill.
- **Priority:** P0 before public launch because a full-VM outage is otherwise
  silent.

### [ ] CM-4 - Prove off-host backup monitoring and restore

- **Problem or opportunity:** Backup textfile metrics are not produced until
  backup/upload jobs run, and the current off-host alert correctly fires when
  verification is absent.
- **Desired outcome:** Scheduled encrypted off-host backups are verified,
  monitored, and restorable within the chosen RPO/RTO.
- **Scope:** Backup scheduler/uploader, remote checksum verification, Node
  Exporter textfiles, alert thresholds, storage access, restore procedure.
- **Acceptance criteria:** Fresh local/off-host metrics reflect real evidence;
  missing/stale/failing backup alerts reach the production receiver; an isolated
  restore drill succeeds before destructive jobs are enabled.
- **Dependencies and risks:** Choose storage, retention, RPO/RTO, encryption
  key owner, and restore authorization. Never create a success metric without
  verified remote data. Keep a recoverable backup during configuration changes.
- **Verification:** Inspect exported metrics and alert delivery, validate a
  stored set, and record an isolated restore and application smoke check.
- **Priority:** P0 before public launch because backup claims without a
  verified off-host copy leave user data at risk.
