# Admin server changelog

## Added

### 2026-10-15 - Started private metrics listener

- The admin process starts a separate private Prometheus listener and records request, PostgreSQL pool, and due-deletion job metrics without exposing admin dashboard routes.
- The listener stops before the database pool closes during normal shutdown.

## Migration and upgrade notes

- Direct runs bind metrics to loopback by default. Compose provides the private-network address.
