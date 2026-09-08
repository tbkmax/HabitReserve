# Direct messages

Direct messages are stored in PostgreSQL. Open a conversation from the Friends
page with the **Message** button; chat appears as a popup rather than a page.

The recipient's profile visibility controls who may send:

- `public`: any signed-in user
- `friends_only`: accepted friends
- `private`: nobody

Existing conversation history remains readable if visibility changes, but new
messages and typing signals are blocked. Messages are limited to 2,000
characters. The server records `read_at` when the recipient opens the chat.

`GET /api/dm-events` is a server-sent event stream for new messages, read
receipts, and typing signals. Typing is temporary and is not stored. Like the
other event hubs, it works within one server process; multiple replicas need a
shared event broker such as Redis or PostgreSQL `LISTEN/NOTIFY`.
