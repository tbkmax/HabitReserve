# Time Bank server sync

This document covers the server side of TODO 3.6.1.

## How time is stored

Each account has one row in `time_bank_states`. It stores:

- the balance at the last server action;
- whether the timer is idle, working, or playing;
- the current activity time;
- an anchor timestamp and version number.

The server does not update PostgreSQL every second. Instead, it calculates the
elapsed seconds from the anchor timestamp whenever the state is read or changed.
This keeps database traffic low.

## Changing the timer

Authenticated clients send actions to `POST /api/time-bank`: `work`, `play`,
`stop`, or `reset_activity`. Clients may include `client_elapsed_seconds`, the
whole seconds measured locally since the last client-visible running state.
When supplied, the server uses that value to preserve the user's click-to-click
duration and avoid adding request latency to the timer. Clients that omit it
fall back to server-anchor elapsed time.

The server locks that user's row, applies the client-reported duration when
available (or server-anchor elapsed time otherwise), performs the action, and
commits the result in one transaction. This prevents two devices from
overwriting or double-counting each other's changes; clients should serialize
their own actions and use the returned version for reconciliation.

`GET /api/time-bank` returns the current calculated state. A new account's
initial local state is saved when registration creates its database row.

## Live updates

`GET /api/time-bank/events` opens a Server-Sent Events (SSE) connection. After a
successful action, the server publishes the new state to every open connection
for that user. It sends a small keepalive every 25 seconds, but no timer update
is sent every second.

The normal server write timeout is disabled only for this streaming response.
All other requests keep their configured timeout protection.

## Server shutdown

When the server shuts down, it closes all live event streams and waits for HTTP
requests to finish. It then calculates each running timer through the shutdown
moment, saves the result, and changes the timer to `idle`. Time while the server
is offline is therefore not counted as work or play time.

After the server starts again, an open browser reconnects and receives the saved
idle state.

## Scaling note

The live event hub is currently stored in one server process. This is suitable
for a single deployed server. If the application later runs multiple server
replicas, use PostgreSQL `LISTEN/NOTIFY`, Redis Pub/Sub, or another shared message
system so an action handled by one replica reaches connections on the others.
