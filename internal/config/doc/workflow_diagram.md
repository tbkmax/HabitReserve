# `internal/config` workflow diagrams

These diagrams show the startup-only configuration path in
[`config.go`](../config.go). They describe process memory; configuration is not
stored in PostgreSQL or updated live.

## Types and consumers

```mermaid
classDiagram
    class Config {
        +Host string
        +Port string
        +MetricsAddr string
        +DatabaseURL string
        +JWTSecret string
        +AdminSessionTTL time.Duration
        +AdminEnablePermanentDelete bool
        +AccountCleanupExecutionEnabled bool
        +TrustedProxyCIDRs string
        +RateLimits abuse.Config
        +Addr() string
    }
    class AbuseConfig {
        +MaxEntries int
        +LoginIP Limit
        +LoginFailures LoginPolicy
    }
    class Limit {
        +Name string
        +Requests int
        +Window time.Duration
        +Burst int
    }
    class LoginPolicy {
        +Threshold int
        +BaseDelay time.Duration
        +MaxDelay time.Duration
        +ResetAfter time.Duration
    }
    Config *-- AbuseConfig : contains
    AbuseConfig *-- Limit : contains policies
    AbuseConfig *-- LoginPolicy : contains
```

`Config` contains an [`abuse.Config`](../../abuse/abuse.go), which in turn
contains named `Limit` policies and a `LoginPolicy`. The public and private
entry points request different validation paths. Only meaningful fields are
shown; the full structs are in [`config.go`](../config.go) and
[`abuse.go`](../../abuse/abuse.go). The diagram omits the database and handlers
because configuration does not own them.

## Public and admin startup validation

```mermaid
sequenceDiagram
    participant OS as Process environment
    participant Public as cmd/server/main.go
    participant Admin as cmd/admin/main.go
    participant Config as internal/config
    participant Consumer as Service composition

    alt public process
        Public->>Config: LoadPublic()
        Config->>OS: read shared variables and rate limits
        Config->>OS: parse cleanup and passkey flags
        alt invalid flag or missing required setting
            Config-->>Public: error
            Public-->>Public: log and exit
        else valid configuration
            Config-->>Public: *Config
            Public->>Consumer: validate proxy and passkeys, then compose service
        end
    else private admin process or command
        Admin->>Config: LoadAdmin()
        Config->>OS: read shared variables
        Config->>OS: parse admin TTL, flags, cleanup gate
        alt invalid flag, TTL, or missing DATABASE_URL
            Config-->>Admin: error
            Admin-->>Admin: log and exit
        else valid configuration
            Config-->>Admin: *Config
            Admin->>Consumer: execute command or compose admin service
        end
    end
```

Both loaders call `load()` first. Public validation requires a database URL,
public signing secret, and valid strict flags; admin validation requires a
database URL, bounded session TTL, and valid strict flags. Further connection,
proxy, passkey, and admin-command checks happen in their consumers. There is no
retry inside the loaders; correcting the environment and restarting is required.
Sources: [`config.go`](../config.go), [`cmd/server/main.go`](../../../cmd/server/main.go),
[`cmd/admin/main.go`](../../../cmd/admin/main.go).

## Boundaries

The class diagram maps the returned value and its callers; the sequence diagram
shows when it is built and rejected. Configuration is process-local and immutable
by convention after startup. Neither flow starts a job, opens a network socket,
or persists state in this package. Deployment settings and their defaults are
listed in [`.env.example`](../../../.env.example).
