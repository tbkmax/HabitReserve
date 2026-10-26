# System announcements

System announcements are a first-class, read-only product feed. They are not a
user, friend, or direct-message participant. Signed-in users open **Updates**
from the application sidebar to read product news, maintenance information,
policy changes, and end-of-service notices.

## Durable history and visibility

PostgreSQL is authoritative. A published announcement is returned to every
signed-in account, including an account created after the announcement was
published. This supports important historical notices without copying a
message into every user's inbox.

Scheduled announcements become visible at `publish_at`. Cancelled records and
records past `expires_at` are hidden. Important notices that must remain in the
archive, especially end-of-service information, should have no expiry time.
Per-user read receipts only control unread indicators; they do not control
whether the announcement exists or is visible.

## Public application API

- `GET /api/announcements` returns up to 50 visible records and an authoritative
  unread count. `before={id}` pages through older records.
- `GET /api/announcements/unread-count` returns the lightweight navigation
  badge count.
- `POST /api/announcements/read` accepts `up_to_announcement_id` and records a
  monotonic per-user read boundary.

The public application has no create, edit, publish, or cancel operation. Those
operations remain in the separately authenticated admin service. Browser
rendering uses text content rather than HTML, and the API is protected by the
ordinary account authentication middleware.

The admin dashboard currently targets all signed-in users. A notice is limited
to 2,000 characters. The editor renders an escaped preview, and immediate
publication requires typing `PUBLISH TO ALL`. Scoped audiences await an
authorization and targeting design; see the
[TODO 8.2 guide](admin_dashboard_scope.md).

The navigation count is periodically reloaded from PostgreSQL. A future shared
event system may invalidate connected clients sooner, but it must still cause
an authoritative reload rather than treating the event itself as the record.
