# Account deletion

For the dashboard actions and roles in plain language, see the
[TODO 8.2 guide](admin_dashboard_scope.md).

## Public self-deletion

Signed-in users can permanently delete their own account from Settings. The
browser requires the current username to be entered exactly and sends
`DELETE /api/me/account` with `{"username":"current username"}`.

The server verifies the username inside a database transaction before deleting
the user row. PostgreSQL foreign-key cascades remove the profile, HabitReserve
state and sessions, leaderboard totals, friendships, and direct messages. A
successful response is `204 No Content` and clears the session cookie.
Authentication also checks that the token's user still exists, so previously
issued cookie or bearer tokens stop authorizing protected requests immediately.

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
before those accounts can be finalized. The public self-service endpoint is
already available and remains immediate and irreversible at the application
level. Database backups expire under their retention policy and are not used
to restore one deleted user, because a whole-database restore would overwrite
newer data for everyone. See
[`database_backup_and_recovery.md`](database_backup_and_recovery.md).
