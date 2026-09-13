# Account deletion

Signed-in users can permanently delete their own account from Settings. The
browser requires the current username to be entered exactly and sends
`DELETE /api/me/account` with `{"username":"current username"}`.

The server verifies the username inside a database transaction before deleting
the user row. PostgreSQL foreign-key cascades remove the profile, Time Bank
state and sessions, leaderboard totals, friendships, and direct messages. A
successful response is `204 No Content` and clears the session cookie.
Authentication also checks that the token's user still exists, so previously
issued cookie or bearer tokens stop authorizing protected requests immediately.

This is only a self-service user endpoint. It does not grant administrators any
permission. A future admin service must use the separate roles, re-authentication,
audit, impact-preview, grace-period, and recovery design in
`doc/admin_operations.md` and TODO 8 rather than exposing this public handler.
