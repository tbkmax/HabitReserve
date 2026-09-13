# Friend presence

Each browser tab posts its random client ID to `/api/presence` once per minute while a signed-in page is open. The server stores active tabs in `user_presence_sessions` and keeps the durable activity time in `users.last_seen_at`.

`GET /api/friends` reports accepted friends as online when they were active in the last two minutes. Offline friends include whole days since their last activity; values above seven use `8` as a capped sentinel so the browser can display `7+ days ago`. Presence is not shown for pending requests or search results that are not friends.

Logging out removes all presence sessions immediately. Closing a tab sends a lightweight beacon that removes only that tab, so another open tab keeps the account online. If the browser crashes or cannot send the close beacon, the two-minute heartbeat timeout is the fallback.
