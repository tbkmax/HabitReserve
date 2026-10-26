# HabitReserve server sync

This document covers the server side of TODO 3.6.1.

## How time is stored

Each account has one row in `time_bank_states`. It stores:

- the millisecond balance at the last server action;
- whether the timer is idle, working, or playing;
- the current activity time;
- an anchor timestamp and version number.

The server does not update PostgreSQL every second. Instead, it projects the
elapsed milliseconds from the anchor timestamp whenever the state is read or changed.
This keeps database traffic low.

## Changing the timer

Older authenticated clients send actions to `POST /api/time-bank`: `work`, `play`,
`stop`, or `reset_activity`. Current clients include `expected_version`, the
last canonical state they saw. After a short GET round trip establishes an
approximate server clock offset, they include `client_action_at` translated
from the click time into the server clock domain. Otherwise they omit the
timestamp and the server uses receive time. This avoids backdating every
action when the device clock differs from the server's. The timestamp remains
a latency hint: the server accepts it within a narrow window, clamps it to the
current session and server receive time, and otherwise uses server time. A
stale version is rejected with HTTP 409.
The deprecated `client_elapsed_seconds` field is temporarily accepted for
rolling upgrades but is ignored; it can no longer replace server-owned time.

The server locks that user's row, calculates the complete elapsed interval from
the stored canonical anchor to the accepted action boundary, performs the
action, and commits the result in one transaction. Clients never replace that
interval with time measured since their latest refresh. This keeps reconnects,
page reloads, and multiple devices from truncating a running session.

Responses include `anchor_at`, `server_now`, and `version`. Browser and desktop
clients immediately render optimistic Start/Stop feedback, then reconcile to
that canonical snapshot. While running, they advance the snapshot locally; a
refresh or SSE reconnect safely rebases them onto the same server timeline.
The browser also keeps elapsed progress if a response for the same running
session arrives late. A click made while its initial account check is pending
is queued with its original click time and sent after that check completes.
The offset is an approximation, especially over a slow or asymmetric network;
the full timer contract redesign is in
[`habitreserve_timer_redesign.md`](habitreserve_timer_redesign.md).

`GET /api/time-bank` returns the current calculated state. A new account's
initial guest state, including millisecond balance, activity, and sessions, is
saved when registration creates its database row.

## V2 timer contract

The browser home timer and Windows client now use `/api/time-bank/v2` and
`/api/time-bank/v2/events`. A V2 state reports the stored balance and activity
in milliseconds at `boundary_at`, plus `mode`, `activity_mode`, `version`, and
`sampled_at`. GET, POST, and SSE use those fields with identical meanings.
Clients project the immutable boundary on a monotonic local clock; repainting
does not write to PostgreSQL. The legacy endpoint remains available for older
clients and other pages.

V2 actions require a UUID `action_id`, an `action`, and `expected_version`.
The optional `client_action_at` is translated into server time from a short
clock sample and the client's monotonic click time. The response repeats `action_id` and reports `received_at`,
`accepted_at`, and `clamped`. A retry with the same ID returns the original
receipt, even if the account version has since changed. The server locks the
account state row and settles milliseconds, sessions, balance, and rankings in
one transaction. Whole seconds are truncated from millisecond totals for
legacy displays and ranking output. A new forward-only migration adds precision and receipts.
The action response does not wait for the friend lookup and event fanout.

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
