# Direct messages

Direct messages are stored in PostgreSQL. Open a conversation from the Friends
page with the **Message** button; chat appears as a popup rather than a page.

The recipient's profile visibility controls who may send:

- `public`: any signed-in user
- `friends_only`: accepted friends
- `private`: nobody

Built-in demo accounts cannot send direct messages or active typing signals to
any user, regardless of recipient visibility or friendship. Their Friends page
offers a view-only conversation action with a disabled composer. The API still
allows them to read existing conversation history and mark incoming messages
read. The database enforces the
sender restriction when inserting a message, including requests made outside
the browser.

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

System announcements are not direct messages and do not appear as a fake
friend or conversation. They have a dedicated Updates page and API described
in [`announcements.md`](announcements.md). This keeps person-to-person unread
counts, typing state, permissions, and conversation history independent from
one-to-many operational communication.
