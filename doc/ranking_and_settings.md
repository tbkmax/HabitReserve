# Settings and leaderboard backend

The authenticated settings APIs are:

- `GET /api/me/settings` returns the account and profile settings.
- `PATCH /api/me/settings` changes the username/profile and `allow_friend_requests`.
- `PATCH /api/me/account` changes email and optionally password. The current password is always required.
- `DELETE /api/me/account` permanently deletes the signed-in account after its current username is entered exactly. See `account_deletion.md`.

The public leaderboard API is `GET /api/leaderboard?metric=total&direction=desc&page=1`. `metric` can be `work`, `play`, or `total`, and `direction` can be `asc` or `desc`; pages contain 50 users. Rank `#1` always belongs to the highest value for the selected metric. Descending order starts at `#1`, while ascending order reverses the rows and rank numbers. Total ranking is completed work seconds minus completed play seconds, so it can be negative.

`leaderboard_stats` stores completed-session totals so leaderboard reads do not scan session history. A running timer is excluded until an action closes its current session. Resetting the current activity deletes its session fragments and recalculates that user's stored totals.

Browsers subscribe to `GET /api/ranking/events`. A timer action broadcasts a small event, and open profile/leaderboard pages reload authoritative ranking data.

All users appear in standings. Public usernames link to profiles; private and friends-only entries remain visible but are not linked from the leaderboard.

`GET /api/friends` includes each person's current total-time `rank`, allowing friend and search cards to show the same authoritative rank used on profiles.
