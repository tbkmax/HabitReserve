// Package abuse provides bounded, in-process request throttling for the
// single-public-server deployment.
package abuse

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"app/internal/requestinfo"
)

// Limit is a token-bucket policy. Requests tokens are replenished over Window
// and Burst is the maximum number that may be spent at once.
type Limit struct {
	Name     string
	Requests int
	Window   time.Duration
	Burst    int
}

// LoginPolicy controls progressive cooldown after repeated failed sign-ins.
type LoginPolicy struct {
	Threshold  int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
	ResetAfter time.Duration
}

// Config contains the public-service abuse policies.
type Config struct {
	Disabled           bool
	MaxEntries         int
	Registration       Limit
	RegistrationDaily  Limit
	LoginIP            Limit
	DesktopAuthorize   Limit
	DesktopTokenIP     Limit
	DesktopTokenSecret Limit
	FriendSearch       Limit
	MessageSender      Limit
	MessagePair        Limit
	MessageHistory     Limit
	MessageList        Limit
	MessageRead        Limit
	MessageTyping      Limit
	MessageEvents      Limit
	LoginFailures      LoginPolicy
}

// DefaultConfig returns conservative starting values for a small public
// deployment. Operators can tune counts and windows through environment
// variables loaded by internal/config.
func DefaultConfig() Config {
	return Config{
		MaxEntries:         50_000,
		Registration:       Limit{Name: "registration.short", Requests: 5, Window: 10 * time.Minute, Burst: 3},
		RegistrationDaily:  Limit{Name: "registration.daily", Requests: 20, Window: 24 * time.Hour, Burst: 20},
		LoginIP:            Limit{Name: "login.ip", Requests: 20, Window: 5 * time.Minute, Burst: 10},
		DesktopAuthorize:   Limit{Name: "desktop.authorize", Requests: 20, Window: 5 * time.Minute, Burst: 10},
		DesktopTokenIP:     Limit{Name: "desktop.token.ip", Requests: 30, Window: 10 * time.Minute, Burst: 10},
		DesktopTokenSecret: Limit{Name: "desktop.token.secret", Requests: 10, Window: 10 * time.Minute, Burst: 5},
		FriendSearch:       Limit{Name: "friends.search", Requests: 60, Window: time.Minute, Burst: 10},
		MessageSender:      Limit{Name: "messages.sender", Requests: 30, Window: time.Minute, Burst: 10},
		MessagePair:        Limit{Name: "messages.pair", Requests: 10, Window: time.Minute, Burst: 5},
		MessageHistory:     Limit{Name: "messages.history", Requests: 60, Window: time.Minute, Burst: 15},
		MessageList:        Limit{Name: "messages.list", Requests: 60, Window: time.Minute, Burst: 15},
		MessageRead:        Limit{Name: "messages.read", Requests: 60, Window: time.Minute, Burst: 20},
		MessageTyping:      Limit{Name: "messages.typing", Requests: 30, Window: time.Minute, Burst: 5},
		MessageEvents:      Limit{Name: "messages.events", Requests: 10, Window: 5 * time.Minute, Burst: 3},
		LoginFailures: LoginPolicy{
			Threshold: 5, BaseDelay: 30 * time.Second, MaxDelay: 15 * time.Minute, ResetAfter: 24 * time.Hour,
		},
	}
}

// Decision describes whether work may proceed and, when denied, how long the
// caller should wait before retrying.
type Decision struct {
	Allowed    bool
	RetryAfter time.Duration
}

type bucket struct {
	tokens   float64
	updated  time.Time
	lastSeen time.Time
	window   time.Duration
}

type failure struct {
	count        int
	lastFailure  time.Time
	blockedUntil time.Time
}

// Guard owns bounded endpoint buckets and login-failure state.
type Guard struct {
	mu          sync.Mutex
	config      Config
	buckets     map[string]*bucket
	failures    map[string]failure
	now         func() time.Time
	lastCleanup time.Time
}

func New(config Config) *Guard {
	if config.MaxEntries < 1 {
		config.MaxEntries = DefaultConfig().MaxEntries
	}
	return &Guard{config: config, buckets: make(map[string]*bucket), failures: make(map[string]failure), now: time.Now}
}

// Config returns a copy of the active policies.
func (g *Guard) Config() Config { return g.config }

// Allow spends one token for policy/key.
func (g *Guard) Allow(policy Limit, key string) Decision {
	if g.config.Disabled {
		return Decision{Allowed: true}
	}
	if policy.Requests < 1 || policy.Window <= 0 || policy.Burst < 1 {
		return Decision{Allowed: false, RetryAfter: time.Minute}
	}
	now := g.now()
	compound := policy.Name + "\x00" + key
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked(now)
	entry, ok := g.buckets[compound]
	if !ok {
		if len(g.buckets)+len(g.failures) >= g.config.MaxEntries {
			return Decision{Allowed: false, RetryAfter: policy.Window}
		}
		entry = &bucket{tokens: float64(policy.Burst), updated: now, lastSeen: now, window: policy.Window}
		g.buckets[compound] = entry
	}
	elapsed := now.Sub(entry.updated)
	if elapsed > 0 {
		entry.tokens = math.Min(float64(policy.Burst), entry.tokens+elapsed.Seconds()*float64(policy.Requests)/policy.Window.Seconds())
		entry.updated = now
	}
	entry.lastSeen = now
	entry.window = policy.Window
	if entry.tokens >= 1 {
		entry.tokens--
		return Decision{Allowed: true}
	}
	waitSeconds := (1 - entry.tokens) * policy.Window.Seconds() / float64(policy.Requests)
	return Decision{Allowed: false, RetryAfter: time.Duration(math.Ceil(waitSeconds)) * time.Second}
}

// LoginAllowed checks the cooldown for a normalized identity digest.
func (g *Guard) LoginAllowed(key string) Decision {
	if g.config.Disabled {
		return Decision{Allowed: true}
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked(now)
	value, ok := g.failures[key]
	if !ok || !value.blockedUntil.After(now) {
		return Decision{Allowed: true}
	}
	return Decision{Allowed: false, RetryAfter: value.blockedUntil.Sub(now)}
}

// LoginFailed records one failed sign-in and starts or extends the cooldown.
func (g *Guard) LoginFailed(key string) Decision {
	if g.config.Disabled {
		return Decision{Allowed: true}
	}
	now := g.now()
	policy := g.config.LoginFailures
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cleanupLocked(now)
	value, ok := g.failures[key]
	if !ok && len(g.buckets)+len(g.failures) >= g.config.MaxEntries {
		return Decision{Allowed: false, RetryAfter: policy.MaxDelay}
	}
	if !value.lastFailure.IsZero() && now.Sub(value.lastFailure) > policy.ResetAfter {
		value = failure{}
	}
	value.count++
	value.lastFailure = now
	if value.count >= policy.Threshold {
		exponent := value.count - policy.Threshold
		delay := policy.BaseDelay
		for exponent > 0 && delay < policy.MaxDelay {
			delay *= 2
			exponent--
		}
		if delay > policy.MaxDelay {
			delay = policy.MaxDelay
		}
		value.blockedUntil = now.Add(delay)
	}
	g.failures[key] = value
	if value.blockedUntil.After(now) {
		return Decision{Allowed: false, RetryAfter: value.blockedUntil.Sub(now)}
	}
	return Decision{Allowed: true}
}

func (g *Guard) LoginSucceeded(key string) {
	if g.config.Disabled {
		return
	}
	g.mu.Lock()
	delete(g.failures, key)
	g.mu.Unlock()
}

func (g *Guard) cleanupLocked(now time.Time) {
	if !g.lastCleanup.IsZero() && now.Sub(g.lastCleanup) < time.Minute && len(g.buckets)+len(g.failures) < g.config.MaxEntries {
		return
	}
	for key, entry := range g.buckets {
		staleAfter := 2 * entry.window
		if staleAfter < 15*time.Minute {
			staleAfter = 15 * time.Minute
		}
		if now.Sub(entry.lastSeen) > staleAfter {
			delete(g.buckets, key)
		}
	}
	for key, value := range g.failures {
		if now.Sub(value.lastFailure) > g.config.LoginFailures.ResetAfter {
			delete(g.failures, key)
		}
	}
	g.lastCleanup = now
}

// ClientIP returns the client identity resolved by the trusted-proxy
// middleware. Without that middleware it safely falls back to the direct
// socket peer and ignores forwarded headers.
func ClientIP(r *http.Request) string {
	if client := requestinfo.ClientIP(r); client != "" {
		return client
	}
	remote := strings.TrimSpace(r.RemoteAddr)
	host, _, err := net.SplitHostPort(remote)
	if err == nil {
		return strings.ToLower(host)
	}
	return strings.ToLower(remote)
}

// Digest creates a fixed-size in-memory key without retaining an email,
// authorization code, or refresh token in limiter state.
func Digest(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(strings.ToLower(value))))
	return hex.EncodeToString(sum[:])
}
