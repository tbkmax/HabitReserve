# Monitoring and alert delivery

The default `docker compose up -d --build` starts Prometheus, Alertmanager,
Grafana, Blackbox Exporter, Node Exporter, Postgres Exporter, and a local
Mailpit alert inbox with the application. The core monitoring services have no
Compose profile. Grafana is bound to host loopback port 3000; Mailpit is bound
to host loopback port 8025. Neither is a public application route. Prometheus,
Alertmanager, exporters, and both Go `/metrics` listeners have no published
host port. Do not proxy or publish them to the internet.
Grafana and Mailpit also join a separate `monitoring-access` bridge so Docker
can publish their host-loopback ports; the private metrics bridge remains
`internal: true`.
Grafana's automatic updates of bundled plugins are disabled because its
container filesystem is read-only. Plugin versions change with the pinned
Grafana image instead; update and test that image to upgrade them.

### VirtualBox NAT access

When Compose runs inside a VirtualBox NAT guest, `127.0.0.1` in the Compose
port mapping means the guest's loopback interface. NAT forwarding from the
Windows host cannot reach that listener. Set `MONITORING_HOST_BIND_IP=0.0.0.0`
in the guest's protected `.env`, then run
`docker compose up -d --force-recreate grafana mailpit`. In VirtualBox, forward
host `127.0.0.1:3000` to guest port `3000` and host `127.0.0.1:8025` to guest
port `8025`. Keep the VirtualBox **Host IP** set to `127.0.0.1` so these
operator pages are reachable only from the Windows host. The Compose default
remains guest-loopback-only for a normal Linux or Oracle VM deployment.

On Windows with Docker Desktop, Node Exporter observes the Linux Docker VM,
not the Windows host. On an Oracle Linux VM, it observes the host filesystem.

The Go metrics listener defaults to `127.0.0.1:9090` for direct public runs
and `127.0.0.1:9091` for direct admin runs.
Compose sets `METRICS_ADDR=0.0.0.0:9090` inside the public and admin containers
so Prometheus on the private bridge can scrape them. The public and admin HTTP
muxes do not register `/metrics`. The admin browser gateway and direct admin
port keep their existing loopback-only boundaries. Request labels use Go route
patterns, never raw URLs or account identifiers. The SSE gauge counts open
streams; request duration for an SSE request is measured when its stream ends.
Scheduled cleanup, security-state pruning, and due-deletion jobs expose run
results and last-success timestamps when their gates allow them to run.

## Local check

1. Run `python3 scripts/generate_env.py` for a new `.env`, or
   `python3 scripts/generate_env.py --update` for an existing one. The generator
   creates a distinct `GRAFANA_ADMIN_PASSWORD` and preserves an existing value.
2. Run `docker compose up -d --build` and `docker compose ps`.
3. Open `http://localhost:3000` and sign in as `admin` using the generated
   Grafana password. The provisioned **HabitReserve Operations** dashboard
   opens as the default home dashboard and should show public, admin,
   PostgreSQL, and node targets. A personal or organization home-dashboard
   preference in Grafana can override this server default.
4. Open `http://localhost:8025` to inspect test alerts captured by Mailpit.
   Stopping `app` in an isolated local test should trigger `MonitoringTargetDown`
   and `ApplicationHealthFailed` after the configured delay. Restore it with
   `docker compose up -d app`.
5. Check Prometheus and Alertmanager configuration using their bundled tools:
   `docker compose exec prometheus promtool check config /etc/prometheus/prometheus.yml`
   and `docker compose exec alertmanager amtool check-config /etc/alertmanager/alertmanager.yml`.

The in-Compose Blackbox probes test the public Go health endpoint and the
Nginx HTTP-to-HTTPS redirect. They are **internal probes**; a separate monitor
outside the application VM is required to detect loss of the VM, its public
network, DNS, or TLS endpoint. On a production monitoring host, use the same
Prometheus, Alertmanager, and Blackbox configuration with an HTTPS probe for
the real public hostname. Provide private network access, such as a VPN, for
scraping exporters. Keep the metrics endpoints unexposed to public traffic.

## Backup metrics

After each scheduled local backup, run:

```text
DATABASE_BACKUP_DIR=/safe/staging/time-bank make monitoring-backup-status
```

The wrapper runs `make database-backup-status`, writes
`deploy/monitoring/textfile/backup_local.prom` atomically, and exits with the
check result. Set `MONITORING_TEXTFILE_DIR` if the deployment uses a different
host directory; Compose must mount the same directory read-only into Node
Exporter. The local status metric is **not** proof of an off-host copy.

After an uploader has verified the complete encrypted off-host copy and its
remote checksums, call
`bash scripts/record_verified_offhost_backup.sh /safe/staging/time-bank/<backup-set>`.
This validates the local set and records its creation time in
`backup_offhost.prom`. The uploader owns the remote verification step; calling
the script without that proof would report a false success. The default rules
alert on local failure, missing status, or a check older than 26 hours, and on
a missing or more than 36-hour-old verified off-host backup. Adjust those ages
to the production backup schedule and RPO. See
[database backup and recovery](database_backup_and_recovery.md).

## Database exporter access

For local testing, Postgres Exporter uses the Compose database owner's
credentials. In production, create a separate PostgreSQL login, grant it
`pg_monitor`, and set `POSTGRES_MONITOR_USER` and `POSTGRES_MONITOR_PASSWORD` in
the protected deployment `.env`. This keeps exporter queries out of the
application owner's login. The exporter runs only on the private Compose
network; its port is not published.

## Production alert delivery

The checked-in `deploy/monitoring/alertmanager.local.yml` sends mail to the
loopback-only Mailpit test inbox. It does not notify a real operator. Before
production exposure, create a protected Alertmanager configuration outside the
repository, with an external SMTP or other receiver and the incident owner as
recipient. Set `ALERTMANAGER_CONFIG_FILE` in the protected deployment `.env`
to that absolute file path. Keep SMTP credentials out of the repository and
normal logs, test a firing and resolved notification, and verify the receiver
still works when the application VM is offline. Alertmanager supports an
`auth_password_file` for SMTP credentials. Its container also joins the public
bridge for outbound SMTP; no Alertmanager port is published. Make a protected
configuration file readable by container UID 65534.

This Compose deployment is a single-host starting point. When Prometheus and
Alertmanager run on the same application VM, they cannot notify about loss of
that whole VM. For production resilience, move the monitoring services to an
independent host and use a private connection for scrapes. The exporters and
instrumented Go processes remain with the application. Provisioned dashboards,
alert rules, and scrape configuration are portable to that host.
The cloud rollout gates, including reversal of the VirtualBox host-binding
override and private Grafana access, are in
[cloud monitoring requirements](cloud_monitoring_requirements.md).

Prometheus keeps at most 14 days or 2 GB of local samples, whichever limit is
reached first. Watch the monitoring volume and increase it only after measuring
actual use. Grafana data and Alertmanager state use separate named volumes.
