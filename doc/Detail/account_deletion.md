# Account deletion

For the dashboard actions and roles in plain language, see the
[TODO 8.2 guide](admin_dashboard_scope.md).

## Public self-deletion

Self-deletion is disabled for every account by default. An owner can grant or
revoke it per user in the private admin Users detail dialog, with a reason and
an audit record. The Settings deletion form appears only when the server reports
that this permission is enabled. An authorized user must enter the current
username exactly before the browser sends
`DELETE /api/me/account` with `{"username":"current username"}`.
The public browser must first complete a fresh, purpose-bound passkey check
and include its one-use proof with the delete request. The confirmation uses
the stable account username, which may differ from the public display name.
Protected demo accounts cannot be granted this permission.

The server checks the current permission and verifies the username inside a
database transaction before deleting
the user row. PostgreSQL foreign-key cascades remove the profile, HabitReserve
state and sessions, leaderboard totals, friendships, and direct messages. A
successful response is `204 No Content` and clears the session cookie.
Authentication also checks that the token's user still exists, so previously
issued cookie or bearer tokens stop authorizing protected requests immediately.
The API returns `403` when permission is disabled, including if an old browser
tab still shows the form after an owner revokes access. Grant and revoke updates
lock the same user row as deletion, so the last committed operation controls
whether deletion can proceed.

## Admin-requested deletion

The public endpoint remains self-service only and grants no administrator
permission. The separate private admin service has its own owner-only route.
It loads an impact preview and requires CSRF validation, a recorded reason,
the exact username, and administrator password re-authentication. The action is
disabled by deployment policy by default and protects the demo account. An
accepted request suspends access immediately and schedules permanent deletion
seven days later. An owner may restore the account and cancel the pending
deletion before the job commits. The hourly admin worker finalizes due
requests in small transactions. Each successful deletion and its audit event
commit together; related database rows follow their foreign-key cascades.

Object-storage uploads are not implemented in this repository. If an account
has avatar or banner object keys, the job fails safely and leaves the account
queued rather than orphaning those objects. Add a storage cleanup adapter
before those accounts can be finalized. For an authorized user, public
self-deletion remains immediate and irreversible at the application level.
Database backups expire under their retention policy and are not used
to restore one deleted user, because a whole-database restore would overwrite
newer data for everyone. See
[`database_backup_and_recovery.md`](database_backup_and_recovery.md).

## Inactive-account cleanup

The hourly inactive-account cleanup policy is separate from this self-deletion
permission. It still deletes eligible accounts when its product policy and
deployment execution gate are both enabled. See
[`account_auto_delete.md`](account_auto_delete.md).
