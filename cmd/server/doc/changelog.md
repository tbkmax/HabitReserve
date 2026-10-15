# Public server changelog

## Added

### 2026-10-15 - Started private metrics listener

- The public process starts a private Prometheus listener and records request, PostgreSQL pool, and scheduled cleanup/prune metrics without changing public routes.
- The listener stops before the database pool closes during normal shutdown.

## Migration and upgrade notes

- Direct runs bind metrics to loopback by default. Compose provides the private-network address.
