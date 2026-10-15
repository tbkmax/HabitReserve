# Monitoring deployment changelog

## Added

### 2026-10-15 - Documented cloud monitoring release gates

- Added a monitoring backlog linked to the cloud requirements and the
  repository predeployment checklist. It covers private Grafana access, real
  alert delivery, independent outage detection, and verified off-host backups.

## Migration and upgrade notes

- No running-service change. Complete these checks on the actual cloud host
  before public launch; local VirtualBox verification does not satisfy them.

## Fixed

### 2026-10-15 - Kept the Prometheus data source loaded

- Disabled Grafana's automatic bundled-plugin updates. With a read-only root
  filesystem, a failed update unloaded the Prometheus plugin and left every
  dashboard panel without data even while Prometheus targets were healthy.

## Migration and upgrade notes

- Recreate Grafana with `docker compose up -d --force-recreate grafana`.
  Upgrade the pinned Grafana image after testing bundled plugin versions.

## Changed

### 2026-10-15 - Opened the operations dashboard by default

- Grafana now uses the provisioned HabitReserve Operations JSON as its server
  home dashboard after login.

## Migration and upgrade notes

- Recreate Grafana to apply the setting. Existing personal or organization
  home-dashboard preferences can still take precedence.

## Fixed

### 2026-10-15 - Made Grafana and Mailpit host ports reachable

- Attached both services to a non-internal `monitoring-access` bridge as well
  as the private metrics bridge. Docker now creates the requested host port
  mappings while Prometheus traffic stays on the private bridge.

## Migration and upgrade notes

- Recreate Grafana and Mailpit with `docker compose up -d --force-recreate
  grafana mailpit`. Keep the host binding on loopback unless using a protected
  VirtualBox NAT forward.

## Changed

### 2026-10-15 - Allowed controlled access through VirtualBox NAT

- Grafana and Mailpit host bindings now honor `MONITORING_HOST_BIND_IP`, which
  defaults to loopback. A NAT guest can bind its interface while VirtualBox
  restricts host forwarding to `127.0.0.1`.

## Migration and upgrade notes

- Existing Linux deployments need no change. VirtualBox NAT users set the
  override in the guest `.env` and recreate Grafana and Mailpit.

## Fixed

### 2026-10-15 - Reserved trusted proxy addresses

- Dynamic public-network allocations now use a separate IP range so
  Alertmanager and Blackbox Exporter cannot occupy the fixed proxy or app IP.

## Migration and upgrade notes

- Recreate the Compose network with `docker compose down` followed by
  `docker compose up -d --build`. Named database and monitoring volumes remain.

## Added

### 2026-10-15 - Added the default portable monitoring stack

- Added Prometheus scrape and alert rules, local Alertmanager delivery,
  Blackbox probes, and provisioned Grafana datasource and dashboard.
- Added backup textfile metrics for local status and verified off-host copies.

## Migration and upgrade notes

- Generate a Grafana admin password before starting Compose. Supply a protected
  external Alertmanager receiver and a separate monitoring host for resilient
  production alerting.
