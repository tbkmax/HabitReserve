# Observability changelog

## Added

### 2026-10-15 - Added private Prometheus metrics

- Added one private metrics listener per Go service with request count and duration, open SSE connections, Go/process metrics, PostgreSQL pool gauges, and scheduled-job outcomes.
- Request labels use bounded route patterns. The listener is separate from public and admin HTTP muxes and preserves SSE flushing.

## Migration and upgrade notes

- Compose supplies `METRICS_ADDR=0.0.0.0:9090` within its private network. Direct Go runs default to loopback. Never publish this listener through a proxy.
