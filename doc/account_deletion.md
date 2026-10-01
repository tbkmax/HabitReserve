# Account deletion

Signed-in users can permanently delete their own account from Settings. The
browser requires the current username to be entered exactly and sends
`DELETE /api/me/account` with `{"username":"current username"}`.

The server verifies the username inside a database transaction before deleting
the user row. PostgreSQL foreign-key cascades remove the profile, HabitReserve
state and sessions, leaderboard totals, friendships, and direct messages. A
successful response is `204 No Content` and clears the session cookie.
Authentication also checks that the token's user still exists, so previously
issued cookie or bearer tokens stop authorizing protected requests immediately.

The public endpoint remains self-service only and grants no administrator
permission. The separate private admin service has its own owner-only route.
It loads an impact preview and requires CSRF validation, a recorded reason,
the exact username, and administrator password re-authentication. The action is
disabled by deployment policy by default, protects the demo account, and
records its audit event atomically with deletion. It does not yet implement the
planned grace period or asynchronous cleanup, so operators must verify backup
and restore before explicitly enabling it. The public self-service endpoint is
already available and remains immediate and irreversible at the application
level. Database backups expire under their retention policy and are not used
to restore one deleted user, because a whole-database restore would overwrite
newer data for everyone. See
[`database_backup_and_recovery.md`](database_backup_and_recovery.md).
