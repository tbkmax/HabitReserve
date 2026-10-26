# HabitReserve timer design review and redesign plan

This review covers the browser timer, Windows timer, public API, PostgreSQL
state, guest storage, and live updates. It describes the design decisions as of
October 2026. The V2 server protocol and the browser and desktop timer paths
are now implemented in source. Deployment and PostgreSQL integration validation
in the VirtualBox guest remain separate steps.

The reported failure occurs in the signed-in browser and desktop clients;
guest browser timing works. The user did not see an error toast when the web
timer returned to its starting value. The local HTTPS page served
`home.js?v=20261006.1`, confirming that the earlier client patch was deployed.
After the user signed in, a controlled Work/Stop trial reproduced the failure:
Work immediately added six seconds to the displayed activity. About 5.6 seconds
later, Stop reduced the saved activity by one second. A read-only HTTPS response
measured the server clock about 6.5 seconds ahead of the client clock. The HTTP
Date header has one-second precision, so this is an approximate offset.
The user runs the local HTTPS server in VirtualBox; guest time synchronization
is therefore an operational check alongside the client fix. The Windows source
checkout and the running guest deployment are separate, so editing this source
does not by itself change the page currently served at `https://localhost/`.

## Current timer path

```text
Browser home.js ─┐
                 ├─ POST/GET /api/time-bank ─ handler ─ user.Store ─ PostgreSQL
Windows app.py ──┘                │
                                 └─ in-process SSE hub ─ browser/desktop

Browser guest mode ─ localStorage ─ storage events in other tabs
```

PostgreSQL stores a whole-second balance, mode, activity duration, anchor,
activity start, and version in `time_bank_states`. A write locks the row,
calculates whole seconds from the stored anchor to an accepted action time,
updates the balance and activity, inserts a session, updates leaderboard totals,
and advances the anchor and version in one transaction. Reads calculate elapsed
seconds without writing. On normal server shutdown, running timers are settled
and stopped. This server-side transaction boundary is sound and should remain.

The API sends the same JSON fields for reads, actions, and SSE, but they have
different effective bases: GET returns a balance already calculated through
`server_now` and replaces `anchor_at` with that time in the response; POST and
SSE return the stored balance at the action boundary and keep the stored
`anchor_at`. Every client must infer which seconds have already been included.
The browser and desktop app each implement that inference and maintain their
own pending-action, version, and display state.

The browser guest path is a third timer implementation. It saves changing
whole-second totals to `localStorage` on each tick and accepts storage events
from other tabs. Charts and friends pages contain additional display-time
calculations. The Qt overlay repaints independently from the desktop window.

## Confirmed cause and additional failure paths

1. **Live clock skew backdates every action.** The server's
   `acceptedTimeBankActionAt` accepts `client_action_at` if it is up to 30
   seconds old. With the server about 6.5 seconds ahead, a Start click at
   client time `c` is stored at `c`, while `server_now` is near `c + 6.5s`.
   The action response therefore claims the newly started activity is already
   six seconds old. At Stop, both click boundaries are backdated, so the
   transaction settles approximately the actual elapsed time. The display
   snaps backward from its phantom six-second lead. This exactly matches the
   observed signed-in Work/Stop sequence; Play uses the same action path.
2. **Delayed server response rewinds desktop time.** `TimeBankState.from_json`
   maps `server_now - anchor_at` onto the moment the response is received. A
   response whose snapshot was taken at Start but arrives six seconds later
   therefore starts at zero on receipt. A direct model probe produced a local
   preview of 6 seconds and a received state of 0 seconds. The UI then accepts
   the higher-version response. The prior optimistic Stop change does not fix
   this Start/reconciliation path.
3. **Unknown authentication becomes guest mode in the browser.** `signedIn`
   starts false. If the initial GET fails or is skipped, `syncFromServer`
   leaves it false and `init` finishes. Start then changes guest storage without
   sending a server action. A later successful GET replaces the visible timer
   with the account's state. The page currently has no distinct `loading`,
   `offline signed-in`, and `confirmed guest` states.
4. **The server cannot always honor the click boundary.** It accepts the client
   wall timestamp only inside a 30-second past / 2-second future window and
   otherwise uses server receive time. Client clock skew or a delayed queued
   action can move the recorded Stop later than the actual click. There is no
   response field explaining that the timestamp was clamped.
5. **Snapshot age is lost.** `server_now` is sampled before transaction commit,
   friend lookup, SSE publication, response serialization, and network
   delivery. Browser and desktop clients generally rebase to receipt time
   without accounting for that age. The browser's current `max`/`min` rule can
   hide one rewind, but it can also keep an incorrect local value ahead of the
   server indefinitely within the same version. In particular,
   `TimeBank` calls `publishFriendProgress` before writing its response, and
   that function performs a synchronous `FriendIDs` database query. A slow
   friend lookup can delay the action acknowledgement after the timer change
   is already committed.
6. **Several independent writers and clocks remain.** Guest tabs write
   `localStorage` each second and accept one another's whole-second snapshots.
   Signed-in tabs receive GET, POST, SSE, and BroadcastChannel updates. The
   desktop app receives action responses, GET, and SSE. `charts.js` and
   `friends.js` each calculate displayed time differently. Version ordering
   alone does not identify the action that produced a snapshot or account for
   response delivery time.
7. **Tests do not cover the full timing path.** Browser tests use a mocked API
   and one controlled clock. Desktop model tests do not exercise the Qt action
   queue. The Go handler tests use an in-memory store for many cases. There is
   no end-to-end test with PostgreSQL, a delayed response, SSE reordering,
   clock skew, and the visible browser/desktop display.

The first path is confirmed on the running site. The desktop response rebasing
was reproduced with a model probe. The remaining paths are code-level risks
that need dedicated integration tests before assigning them to a specific live
failure. Current UI feedback compounds the problem: the browser has no visible
pending or reconnecting state, and the desktop can display “Synced” while an
action is still pending.

## Desired contract and invariants

1. PostgreSQL owns one canonical timer state per account. Clients never write
   their displayed balance back as the authority.
2. Each canonical state has a **stored boundary**: balance and activity
   duration at that boundary, mode, boundary timestamp, activity start, and
   version. GET, POST, and SSE return those fields with identical meanings.
   A read does not rewrite the boundary in its response. A separate `sampled_at`
   reports when the server assembled the response.
3. Store subsecond precision internally, or carry a fractional remainder
   across settlements. Round only for display and published whole-second
   statistics. Switching modes must not discard partial seconds.
4. A UI repaint computes a projection from an immutable canonical snapshot
   and a monotonic local clock. The repaint timer never increments the balance
   or writes storage. A delayed repaint catches up automatically.
5. A local action creates a pending preview immediately. The preview remains
   associated with an `action_id` until that exact action is acknowledged or
   rejected. An unrelated GET/SSE response cannot silently erase it.
6. Action IDs make retries idempotent. Expected version protects against
   concurrent devices. A conflict refreshes the canonical state and reports
   the conflict; it does not silently turn a signed-in action into guest work.
7. Guest mode is entered only after a confirmed unauthenticated response.
   Unknown/network-error state retains the last known account state and shows
   `Reconnecting` or `Action pending` instead of changing authority.
8. The UI distinguishes **balance** from **current activity duration** and
   shows whether a Start/Stop is saved, pending, or needs attention. Stop
   freezes immediately at the click on both clients; any later server
   correction is visible and explained.

## Time and action protocol

Use an additive API version during migration. A state response should contain
`balance_ms_at_boundary`, `activity_ms_at_boundary`, `mode`, `boundary_at`,
`activity_mode`, `activity_started_at`, `version`, and `sampled_at`. The server
returns this stored boundary for GET, POST, and SSE. The client maps one server
sample to a local monotonic timestamp and projects elapsed time from there.
The same calculation should be specified once and verified by shared JSON
fixtures in Go, JavaScript, and Python.

Commands should contain `action_id`, `action`, `expected_version`, and an
estimated server-time click boundary. Derive the estimate from a server clock
sample plus the client's **monotonic** time since that sample, rather than the
device's wall clock alone. The server records `received_at`, the accepted
boundary, and whether clamping was needed. Bound backdating to protect the
server-owned balance. Exact click time is impossible to prove from an
untrusted remote client with unknown network delay; the API and UI should be
explicit about that limit.

Queue commands in click order in one controller per client. A response with
`action_id` acknowledges only its matching pending command. SSE and GET states
with older versions are discarded; a newer version from another device triggers
conflict handling. Reconnects fetch a fresh snapshot. SSE is a change signal,
not a per-second ticker.

For guests, store the boundary, mode, revision, and action time only when an
action occurs. Other tabs read that immutable snapshot and project locally;
they do not exchange per-second totals. Compare revisions when accepting
storage events, and use one writer or conflict handling for simultaneous tabs.

## Implemented V2 contract

`GET /api/time-bank/v2` returns a stored boundary in `time_bank`:
`balance_ms_at_boundary`, `activity_ms_at_boundary`, `mode`, `activity_mode`,
`boundary_at`, `activity_started_at`, `version`, and `sampled_at`. GET never
rewrites the boundary. `POST /api/time-bank/v2` requires `action_id`, `action`,
and `expected_version`; `client_action_at` is optional. Its response includes
the same state plus `action_id`, `received_at`, `accepted_at`, and `clamped`.
`GET /api/time-bank/v2/events` streams the same state shape. V1 endpoints remain
available for older clients, and both versions write the same PostgreSQL row.

The migration adds millisecond state and session totals and an action receipt
table. The row lock serializes actions; receipts make a repeated action ID
return its original acknowledgement before checking a now-stale version. The
browser projects the stored boundary from a monotonic clock and queues actions
in click order. The desktop uses a monotonic projection and keeps its own Start
preview anchor when that exact action is acknowledged. Both clients show when
a change is pending. A failed initial browser account check remains an unknown
account state rather than silently becoming a guest timer.

Both clients derive the server-time click estimate from a short clock sample
and the monotonic time of the click, so a later wall-clock correction does not
shift action boundaries. The action response no longer waits for a friend
lookup. A guest account import carries millisecond balance, activity, and
short sessions through registration.

The guest browser path migrates its old localStorage value once, then stores a
millisecond boundary and revision only when an action occurs. Other tabs
project that boundary locally and adopt the latest stored revision. The charts
page reads the V2 boundary and the guest V2 snapshot; friend displays still
read the legacy friend projection API. The V2 API
continues to send server change events without per-second writes. The client
clock sample remains approximate when network latency is asymmetric; server
responses expose accepted boundaries and clamping so a correction can be
explained.

## Delivery plan

1. **Contain the confirmed skew.** Calibrate the browser and desktop clocks
   against `server_now` on a short GET round trip. Translate click times into
   the server clock domain. If a reliable sample is unavailable, omit
   `client_action_at` so the server uses receive time. Project action responses
   with the offset so a delayed response does not restart the desktop timer.
   Rebuild the public service inside the VirtualBox guest and verify that the
   served browser script and packaged desktop executable match this patch.
   Check guest clock synchronization. This reduces the observed jump without
   changing the API contract.
2. **Add diagnostics.** Record non-sensitive action timing data: action ID,
   versions, client-estimated click, server receive/accepted times, clamp
   reason, commit and response latency. Capture a browser and desktop trace
   under imposed clock skew and delayed responses.
3. **Define and test the contract.** Write deterministic projection/action
   fixtures covering six-second delivery delay, ±60-second wall-clock skew,
   tab throttling, repeated commands, retries, conflict, switching, reset,
   shutdown, and SSE/GET reordering. Add a real PostgreSQL API integration test
   with a controllable clock or latency proxy.
4. **Add server v2 without breaking old clients.** Introduce a forward-only
   migration for precise state and action IDs. Keep the existing endpoint until
   the new browser and desktop clients are released. Preserve row locking,
   atomic session/ranking updates, authentication, and shutdown order. Return
   the committed action acknowledgement without waiting for optional friend
   and ranking fan-out; dispatch those updates through a bounded post-commit
   path and retain the SSE shutdown guarantees.
5. **Move browser and desktop to the v2 controller.** Replace mutable tick
   totals and duplicated reconciliation with a projection plus pending-command
   state machine. Convert guest tabs to action-only storage. Make charts and
   friend displays use the shared response semantics. Show loading, pending,
   reconnecting, and conflict states in the UI.
6. **Release and verify.** Exercise guest and signed-in browser flows, two
   tabs, desktop window/overlay/hotkeys, and cross-device Start/Stop against the
   same server. Delay requests by at least six seconds during tests. Confirm
   the packaged desktop build and deployed web assets, then monitor clamp and
   conflict metrics before retiring the old API.

## Acceptance criteria

- Work and Play display 0 seconds at the click, then advance with real elapsed
  time even if the next repaint or response arrives six seconds later.
- Stop freezes both displays at the click and remains frozen while the request
  is pending. The acknowledged balance matches the documented server boundary.
- A transient initial GET error never creates an unannounced guest timer for a
  signed-in account.
- A delayed or reordered GET/SSE/POST response cannot rewind a running timer or
  resurrect a stopped one.
- Repeating an action request with the same ID never applies it twice.
- Guest tabs and signed-in devices converge after reconnect without per-second
  database writes.
