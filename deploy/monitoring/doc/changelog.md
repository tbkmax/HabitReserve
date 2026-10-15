# Monitoring deployment changelog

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
