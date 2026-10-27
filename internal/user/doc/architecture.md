# `internal/user` architecture

## Overview

`internal/user` is the public domain-contract package for HabitReserve user
accounts and user-owned features. It contains no HTTP, PostgreSQL, WebAuthn
library, or event-hub implementation. Instead, it defines:

- JSON-facing domain values such as `User`, `Profile`, `TimeBankV2State`,
  `Friend`, and `DirectMessage`;
- capability interfaces that handlers consume;
- the aggregate `Store` interface implemented by the PostgreSQL store and by
  the handler test double;
- sentinel errors used to map domain outcomes to HTTP behavior; and
- security workflow values and persistence operations for passkeys, recovery,
  and step-up challenges.

`PendingSignup.SkipPendingLimit` is an in-memory request option for a validated
localhost development override; it is not persisted with the signup row.

The source of truth for the contracts is
[`user.go`](../user.go) and [`security.go`](../security.go). The concrete
PostgreSQL implementation is in
[`internal/database`](../../database/), while public request orchestration is
in [`internal/handler`](../../handler/).

## Contract structure

```mermaid
classDiagram
    class Store {
        <<interface>>
    }
    class AccountStore {
        <<interface>>
        +Create()
        +ByEmail()
        +ByLoginName()
        +ByID()
        +RecordActivity()
        +ProfileByID()
        +UpdateSettings()
        +UpdateAccount()
        +DeleteAccount()
    }
    class SecurityStore {
        <<interface>>
        +CreatePendingSignup()
        +PendingSignup()
        +CompletePendingSignup()
        +Passkeys()
        +AddPasskey()
        +UpdatePasskey()
        +RemovePasskey()
        +CreateSecurityChallenge()
        +TakeSecurityChallenge()
        +ConsumeStepUp()
        +ResetPasswordWithGrant()
        +ResetPasswordWithCode()
        +RedeemRecoveryCodeForPasskeyAdd()
        +ReplaceRecoveryCodes()
    }
    class PresenceStore {
        <<interface>>
        +HeartbeatPresence()
        +EndPresence()
        +EndAllPresence()
        +IsOnline()
    }
    class RankingStore {
        <<interface>>
        +Ranking()
        +Leaderboard()
    }
    class TimeBankStore {
        <<interface>>
        +TimeBank()
        +ApplyTimeBankAction()
        +TimeBankV2()
        +ApplyTimeBankActionV2()
        +TimeBankStats()
        +StopAllTimeBanks()
    }
    class FriendStore {
        <<interface>>
        +Friends()
        +RequestFriend()
        +AcceptFriend()
        +DeleteFriend()
        +FriendIDs()
        +AreFriends()
        +CanDirectMessage()
    }
    class DirectMessageStore {
        <<interface>>
        +DMConversations()
        +DirectMessages()
        +CreateDirectMessage()
        +MarkDirectMessagesRead()
    }
    class AnnouncementStore {
        <<interface>>
        +SystemAnnouncements()
        +MarkSystemAnnouncementsRead()
        +SystemAnnouncementUnreadCount()
    }
    class DesktopSessionStore {
        <<interface>>
        +CreateDesktopSession()
        +RotateDesktopSession()
        +DeleteDesktopSession()
    }
    class User
    class Profile
    class TimeBankV2State
    class Passkey
    class SecurityChallenge

    Store *-- AccountStore
    Store *-- SecurityStore
    Store *-- PresenceStore
    Store *-- RankingStore
    Store *-- TimeBankStore
    Store *-- FriendStore
    Store *-- DirectMessageStore
    Store *-- AnnouncementStore
    Store *-- DesktopSessionStore
    AccountStore ..> User : returns
    AccountStore ..> Profile : returns
    TimeBankStore ..> TimeBankV2State : returns
    SecurityStore ..> Passkey : manages
    SecurityStore ..> SecurityChallenge : consumes
```

The narrower interfaces are intentional dependency boundaries. A handler that
only reads profiles should depend on `AccountStore`, not on the full aggregate.
`Store` is the composition contract passed to
[`NewAuthHandler`](../../handler/auth.go); the PostgreSQL implementation
asserts this contract through its feature-specific `user_*_store.go` files,
and the in-memory implementation is maintained in
[`auth_test.go`](../../handler/auth_test.go).

## Domain values and ownership

| Value | Meaning | Durable owner or producer |
| --- | --- | --- |
| `User` | Account identity, authentication version, deletion permission, and demo status. Password and WebAuthn material are deliberately omitted from JSON. | `users`; `AccountStore` |
| `Profile` and `SettingsUpdate` | Public profile presentation and visibility controls. Object keys remain private. | `user_settings`; `AccountStore` |
| `TimeBankState` | Legacy seconds-based timer contract retained for older clients. | Time-bank tables; `TimeBankStore` |
| `TimeBankV2State` and `TimeBankV2Result` | Canonical millisecond boundary, mode, version, and idempotent action result. `SampledAt` is read metadata, not stored timer state. | V2 time-bank store; `TimeBankStore` |
| `Friend` | Relationship and presence projection used by the social UI. | Friends, profile, presence, and timer queries |
| `DirectMessage` and `DirectMessageReadReceipt` | Durable messages and monotonic read acknowledgements. | Direct-message tables; `DirectMessageStore` |
| `SystemAnnouncement` | Durable read-only product update separate from conversations. | Announcement tables; `AnnouncementStore` |
| `DesktopSession` | Server-side metadata for a revocable desktop refresh session; token hashes are never exposed. | Desktop-session table; `DesktopSessionStore` |
| `PendingSignup`, `Passkey`, `SecurityChallenge` | Short-lived registration/security ceremony state and passkey metadata. | Security tables; `SecurityStore` |

The package models both legacy and V2 timer contracts because compatibility is
part of the public API. V2 callers must supply an action UUID and expected
version; the implementation is responsible for locking, settling, checking
staleness, and recording receipts atomically. See
[`user_timebank_v2_store.go`](../../database/user_timebank_v2_store.go) and
[`000017_time_bank_v2.up.sql`](../../database/migrations/000017_time_bank_v2.up.sql).

## Error contract

The sentinel errors in [`user.go`](../user.go) and
[`security.go`](../security.go) are part of the boundary between persistence,
handlers, and tests. Important examples are:

- `ErrNotFound` and `ErrSuspended` distinguish absent and unavailable accounts;
- `ErrEmailExists` and `ErrDisplayNameExists` represent unique conflicts;
- `ErrForbidden` and `ErrConfirmationMismatch` protect account operations;
- `ErrTimeBankConflict` signals an optimistic-concurrency conflict;
- `ErrChallengeExpired`, `ErrRecoveryInvalid`, and `ErrPendingLimit` prevent
  replay or abuse of security ceremonies.

Implementations should wrap infrastructure failures with context while
preserving these sentinel errors with `%w` or direct returns. Handlers use
`errors.Is` to select status codes and must not expose database details.

## Runtime boundaries

1. A browser or desktop client reaches a public handler.
2. The handler authenticates the request and validates input.
3. The handler uses the narrowest `user` capability interface needed.
4. The database implementation performs SQL and, where required, a
   transaction; the test suite substitutes an in-memory `user.Store`.
5. The handler maps sentinel errors to the public JSON/API contract and may
   publish a live event through its in-process hub.

The package does not own SSE hubs, token signing, password hashing, request
validation, cleanup scheduling, or shutdown sequencing. Those responsibilities
remain in the handler, auth, account-cleanup, and server-composition packages.

## Security and compatibility invariants

- `PasswordHash`, `WebAuthnHandle`, credential IDs, ceremony data, and token
  hashes are not public JSON.
- Account updates increment `AuthVersion`; concrete stores revoke desktop
  sessions when authentication material changes.
- Account deletion requires permission, excludes demo accounts, and confirms
  the current login name in the concrete store.
- Security challenges and pending signups are expiring, consumable state.
- The aggregate contract must remain implemented by both the PostgreSQL store
  and the in-memory test store when interfaces change.
- Public and admin services remain separate; this package defines public
  contracts and does not grant admin capabilities.

## Maintenance

When changing a type, interface, sentinel error, or JSON tag:

1. update this document and the workflow document;
2. update PostgreSQL and in-memory implementations;
3. update the focused handler/database tests;
4. check related migrations and client compatibility; and
5. run `gofmt` and `go test ./...`.

