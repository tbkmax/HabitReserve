# Direct messages

Direct messages are stored in PostgreSQL. Open a conversation from the Friends
page with the **Message** button; chat appears as a popup rather than a page.

The recipient's profile visibility controls who may send:

- `public`: any signed-in user
- `friends_only`: accepted friends
- `private`: nobody

Existing conversation history remains readable if visibility changes, but new
messages and typing signals are blocked. Messages are limited to 2,000
characters. The server records `read_at` only through the newest incoming
message actually displayed in a visible chat.

Message direction is derived from the authenticated user's ID and each
message's immutable `sender_id`; the client never trusts the presentation-only
`is_mine` value to decide which side to render.

`POST /api/dms/{userID}/read` accepts `up_to_message_id`. The database only
marks incoming messages through that boundary and returns an authoritative
receipt containing `reader_id`, `up_to_message_id`, and `read_at`. This prevents
a message arriving concurrently with the request from being marked read before
it is displayed. The browser only sends receipts while the conversation is
visible.

`POST /api/dms/{userID}/typing` accepts `{ "active": true|false }`. The browser
sends an immediate start, throttled heartbeats during continuous input, and an
immediate stop after idle, blur, send, or close. Start events contain a server
expiry, so a lost stop event cannot leave the indicator stuck.

`GET /api/dm-events` is a server-sent event stream for new messages,
authoritative read cursors, and ephemeral typing state. Durable messages and
receipts remain in PostgreSQL and are recovered by the history endpoint;
typing is intentionally not stored. The in-process hub is suitable for one
server process. Multiple replicas must replace it with shared fan-out such as
Redis Pub/Sub (ephemeral typing) plus Redis Streams or database resync for
durable events.

`GET /api/dms` returns conversation summaries with an authoritative
`unread_count` for each sender. The browser sums those counts for the Friends
navigation mark and uses each conversation's count on that friend's Message
button. Incoming SSE messages update the marks immediately; opening a visible
conversation sends the bounded read receipt above and then reloads the counts.

The Friends page also includes an undeletable virtual contact named
**Announcement**. It uses the reserved API participant ID `-1`, but it is not a
row in `users`: it has no login, profile, friendship, presence, Time Bank, or
leaderboard entry. `GET /api/dms/-1` returns currently published system
announcements and `POST /api/dms/-1/read` records per-user receipts. All other
POST operations are forbidden, so users can read but cannot reply or type.

Announcements and their receipts are durable PostgreSQL records. Scheduled
records become visible when their publish time arrives; expired or cancelled
records are hidden. Clients periodically reload `/api/dms`, so the database
remains authoritative even though the public and admin services use separate
processes.
