# Friend presence

The browser posts to `/api/presence` once per minute while a signed-in page is open. The server stores that activity time in `users.last_seen_at`.

`GET /api/friends` reports accepted friends as online when they were active in the last two minutes. Offline friends include whole days since their last activity; values above seven use `8` as a capped sentinel so the browser can display `7+ days ago`. Presence is not shown for pending requests or search results that are not friends.

Presence is approximate. Closing a page or logging out can leave an account online until the two-minute activity window expires.
