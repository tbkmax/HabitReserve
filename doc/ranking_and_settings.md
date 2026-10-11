# Settings and leaderboard backend

The authenticated settings APIs are:

- `GET /api/me/settings` returns the account and profile settings.
- `PATCH /api/me/settings` changes the public display name/profile and `allow_friend_requests`; it does not change the account username.
- `PATCH /api/me/account` changes either the account username or password. It requires the current password and a one-time, purpose-bound passkey proof. The change revokes old sessions.
- `DELETE /api/me/account` permanently deletes the signed-in account after its account username is entered exactly and a fresh passkey proof is supplied. See `account_deletion.md`.

Email retained on older accounts is unverified legacy data and cannot be used for password recovery. Passkeys and recovery codes are managed through `/api/me/security/`; see `account_recovery.md`.

The public leaderboard API is `GET /api/leaderboard?metric=total&direction=desc&page=1`. `metric` can be `work`, `play`, or `total`, and `direction` can be `asc` or `desc`; pages contain 50 users. Rank `#1` always belongs to the highest value for the selected metric. Descending order starts at `#1`, while ascending order reverses the rows and rank numbers. Total ranking is completed work seconds minus completed play seconds, so it can be negative.

`leaderboard_stats` stores completed-session totals so leaderboard reads do not scan session history. A running timer is excluded until an action closes its current session. Resetting the current activity deletes its session fragments and recalculates that user's stored totals.

Browsers subscribe to `GET /api/ranking/events`. A timer action broadcasts a small event, and open profile/leaderboard pages reload authoritative ranking data.

All users appear in standings. Public usernames link to profiles; private and friends-only entries remain visible but are not linked from the leaderboard.

`GET /api/friends` includes each person's current total-time `rank`, allowing friend and search cards to show the same authoritative rank used on profiles.
