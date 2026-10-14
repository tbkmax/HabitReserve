# `internal/user` workflows

These diagrams describe the contracts in
[`user.go`](../user.go) and [`security.go`](../security.go), not private
implementation details of a particular persistence adapter. Durable state is
owned by PostgreSQL; event hubs and browser-local timer projections are outside
this package.

## Contract and adapter relationship

```mermaid
classDiagram
    class user_Store {
        <<interface>>
        AccountStore
        SecurityStore
        PresenceStore
        RankingStore
        TimeBankStore
        FriendStore
        DirectMessageStore
        AnnouncementStore
        DesktopSessionStore
    }
    class database_UserStore {
        PostgreSQL adapter
    }
    class handler_memoryUsers {
        Test adapter
    }
    class handler_AuthHandler {
        Uses narrow capability interfaces
    }

    database_UserStore ..|> user_Store
    handler_memoryUsers ..|> user_Store
    handler_AuthHandler --> user_Store : composition
    handler_AuthHandler --> AccountStore : account endpoints
    handler_AuthHandler --> TimeBankStore : timer endpoints
    handler_AuthHandler --> SecurityStore : passkey/recovery endpoints
```

Both adapters must satisfy the same aggregate contract. The handler stores
narrow interfaces in its fields so feature code cannot accidentally depend on
unrelated capabilities. The implementation evidence is
[`auth.go`](../../handler/auth.go), the test double in
[`auth_test.go`](../../handler/auth_test.go), and the database adapters in
[`internal/database`](../../database/).

## V2 timer action

```mermaid
sequenceDiagram
    participant Client
    participant Handler as handler timebank API
    participant Contract as user.TimeBankStore
    participant DB as PostgreSQL adapter
    participant Hub as in-process event hub

    Client->>Handler: POST action_id, name, expected_version
    Handler->>Handler: Authenticate, validate UUID and action
    alt invalid input or unauthenticated
        Handler-->>Client: validation/auth error
    else valid request
        Handler->>Contract: ApplyTimeBankActionV2(userID, action)
        Contract->>DB: Lock state, settle elapsed time, check version
        alt stale version
            DB-->>Contract: ErrTimeBankConflict
            Contract-->>Handler: conflict
            Handler-->>Client: conflict plus authoritative state
        else accepted or idempotent receipt
            DB-->>Contract: TimeBankV2Result
            Contract-->>Handler: result and authoritative boundary
            Handler->>Hub: Publish updated state
            Handler-->>Client: result with version and timestamps
        end
    end
```

The handler validates the request, but the adapter owns atomic state
transitions, version checks, and action receipts. A retry with the same action
ID is safe because the V2 contract is idempotent. Reads and SSE events use the
same stored boundary; `SampledAt` only identifies when a response was sampled.
See [`timebank_v2_api.go`](../../handler/timebank_v2_api.go),
[`user_timebank_v2_store.go`](../../database/user_timebank_v2_store.go), and
[`000017_time_bank_v2.up.sql`](../../database/migrations/000017_time_bank_v2.up.sql).

## Security challenge lifecycle

```mermaid
stateDiagram-v2
    [*] --> Created: CreateSecurityChallenge
    Created --> Taken: TakeSecurityChallenge\nwith matching purpose/session/secret
    Created --> Expired: expiry reached
    Created --> [*]: invalid or missing lookup
    Taken --> Consumed: ConsumeStepUp\nor security operation succeeds
    Taken --> Expired: expires before use
    Consumed --> [*]
    Expired --> [*]
```

The state machine is a contract-level view: `SecurityChallenge` contains
purpose, session and secret hashes, ceremony data, and an expiry. A successful
take must not turn an expired or already-used challenge into a valid proof.
`ErrChallengeExpired` and `ErrRecoveryInvalid` are the failure signals for
these paths. Passkey registration, step-up, and recovery handlers orchestrate
the flow in [`passkey_registration.go`](../../handler/passkey_registration.go),
[`passkey_stepup.go`](../../handler/passkey_stepup.go), and
[`passkey_recovery.go`](../../handler/passkey_recovery.go).

## Account update and session invalidation

```mermaid
sequenceDiagram
    participant Client
    participant Handler as profile/account handler
    participant Accounts as user.AccountStore
    participant DB as PostgreSQL transaction

    Client->>Handler: account update
    Handler->>Handler: Authenticate and validate fields
    Handler->>Accounts: UpdateAccount(userID, AccountUpdate)
    Accounts->>DB: Update account and increment auth_version
    DB->>DB: Delete desktop sessions
    DB->>DB: Insert security event
    alt uniqueness or unavailable account
        DB-->>Accounts: ErrEmailExists, ErrDisplayNameExists,\nErrNotFound, or ErrSuspended
        Accounts-->>Handler: sentinel error
        Handler-->>Client: mapped API error
    else transaction commits
        DB-->>Accounts: updated User
        Accounts-->>Handler: User
        Handler-->>Client: success
    end
```

The transaction behavior is implemented by
[`UpdateAccount`](../../database/user_account_store.go). The domain contract
intentionally returns a `User` while keeping password and WebAuthn fields
excluded by JSON tags. A changed authentication version invalidates older
authentication state; callers must continue to use the handler's
authentication layer rather than interpreting `User` directly.

## Boundaries and omitted detail

- This package does not define HTTP routes, status codes, CSRF, token signing,
  password hashing, or SSE delivery.
- PostgreSQL table names and transaction locking are adapter concerns, except
  where the contract documents an invariant such as V2 versioning.
- Presence, ranking, friendships, direct messages, announcements, and desktop
  sessions have independent capability interfaces but can be composed through
  `Store`.
- Legacy `TimeBankState` actions remain supported for older clients; the V2
  action flow is the canonical path for the current browser and desktop
  clients.
