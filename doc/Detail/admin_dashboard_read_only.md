# Admin dashboard views

The private admin service provides read-only Overview, Jobs, and Audit views to
every administrator role. Users has read-only lookup for all roles and separate,
permission-checked account actions. These routes and assets stay in the admin
service; the public service does not serve them. They use the separate admin
session cookie and never return password hashes, session tokens, or
direct-message bodies. See the [short TODO 8.2 guide](admin_dashboard_scope.md)
for the complete dashboard scope.

## Overview

`GET /api/overview` returns account counts, completed work and play
milliseconds, message and announcement counts, failed-job count, and a server
refresh timestamp. An account is **inactive** when `last_seen_at` is older than
the saved inactivity threshold; all other accounts are active. This is an
activity classification, not a moderation status or a prediction that the
account will be deleted. Whitelisted and demo accounts may still be counted as
inactive. The page shows the threshold beside the counts.

Completed time comes from `leaderboard_stats`. A currently running interval is
excluded until settled. Message and announcement counts include all database
records in their tables, not read receipts. The page refreshes on request and
does not poll once per second.

## Users

`GET /api/users/{id}` returns account identity, profile summary, last activity,
timer mode, settled totals, and inactivity-whitelist state. It has no private
message contents or credentials. The Users table opens a detail dialog for any
administrator; the owner-only permanent-deletion review remains a separate
action inside that dialog. Its existing deployment interlock and confirmation
rules still apply.

The `active`, `protected`, and `auto_delete_off` badges describe the
inactivity-cleanup policy. They are labeled **Cleanup status**. A separate
**Account status** column shows active, suspended, or deletion pending. A
moderator or owner can suspend and restore with a reason; only an owner can
cancel a pending deletion or request one after reviewing its impact. The broader
integrity states proposed in TODO 8.5.7 still require a separate workflow.

## Jobs and audit

Migration `000018_create_admin_jobs.up.sql` adds durable job records. The public
service records hourly inactivity-cleanup runs when its deployment flag is
enabled. The private admin service records due-deletion runs when
`ADMIN_ENABLE_PERMANENT_DELETE=true`. `GET /api/jobs` lists records newest first,
with optional `state=running|succeeded|failed` and bounded pagination. Each
runner writes `running` before work and finishes with a safe result summary.
Internal database errors stay in server logs. The view is read-only; retry and
cancellation require a future idempotent job protocol.

`GET /api/audit` lists existing append-only admin audit records, newest first.
It accepts `actor`, `action`, `target`, `result`, `request_id`, `from`, `to`,
`page`, and `page_size`. Dates use `YYYY-MM-DD` in UTC; `to` includes the entire
selected day. Page size is capped at 100. The browser has no audit edit or
delete controls.

## Verification and limits

The admin handler tests cover authentication, validation, account-status
permissions, read-only responses, and serving boundaries.
`web/admin/static/js/dashboard.test.js` exercises the views, pending-deletion
permissions, and text-only rendering of user-controlled content. The full Go
suite, Go vet, and browser-JavaScript regression tests passed on October 8,
2026.

This workspace did not have Docker or `psql`, so migration `000019` and the
new status, settlement, and due-deletion SQL have not had a live PostgreSQL
integration run here. Before deployment, apply the forward-only migration to a
disposable restored database and check suspension, timer settlement, restore,
delayed deletion, and failure handling alongside empty and populated Overview,
Jobs, Audit, and User detail responses. Keep both destructive deployment
interlocks off until the backup and restore procedure in
`database_backup_and_recovery.md` has been completed.
