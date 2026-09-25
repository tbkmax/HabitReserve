package handler

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"app/internal/abuse"
	appauth "app/internal/auth"
)

type AbuseProtection struct {
	guard   *abuse.Guard
	config  abuse.Config
	logMu   sync.Mutex
	lastLog map[string]time.Time
}

func NewAbuseProtection(config abuse.Config) *AbuseProtection {
	return &AbuseProtection{guard: abuse.New(config), config: config, lastLog: make(map[string]time.Time)}
}

func defaultAbuseProtection() *AbuseProtection {
	return NewAbuseProtection(abuse.DefaultConfig())
}

func (p *AbuseProtection) allowAPI(w http.ResponseWriter, r *http.Request, policy abuse.Limit, key string) bool {
	decision := p.guard.Allow(policy, key)
	if decision.Allowed {
		return true
	}
	p.denyAPI(w, r, policy.Name, decision.RetryAfter)
	return false
}

func (p *AbuseProtection) allowPage(w http.ResponseWriter, r *http.Request, policy abuse.Limit, key string) bool {
	decision := p.guard.Allow(policy, key)
	if decision.Allowed {
		return true
	}
	writeRateLimitHeaders(w, decision.RetryAfter)
	p.logDenial(policy.Name, r.URL.Path, decision.RetryAfter)
	writeRateLimitPage(w, r, decision.RetryAfter)
	return false
}

func (p *AbuseProtection) denyAPI(w http.ResponseWriter, r *http.Request, policy string, retryAfter time.Duration) {
	writeRateLimitHeaders(w, retryAfter)
	p.logDenial(policy, r.URL.Path, retryAfter)
	writeError(w, http.StatusTooManyRequests, "too many requests; try again later")
}

func (p *AbuseProtection) logDenial(policy, path string, retryAfter time.Duration) {
	now := time.Now()
	p.logMu.Lock()
	last := p.lastLog[policy]
	if now.Sub(last) < 10*time.Second {
		p.logMu.Unlock()
		return
	}
	p.lastLog[policy] = now
	p.logMu.Unlock()
	slog.Warn("request rate limited", "policy", policy, "path", path, "retry_after_seconds", retryAfterSeconds(retryAfter))
}

func writeRateLimitHeaders(w http.ResponseWriter, retryAfter time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retryAfter)))
	w.Header().Set("Cache-Control", "no-store")
}

func retryAfterSeconds(value time.Duration) int {
	seconds := int(math.Ceil(value.Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}

func directClientKey(r *http.Request) string { return abuse.ClientIP(r) }
func privateKey(value string) string         { return abuse.Digest(value) }

var (
	dummyPasswordOnce sync.Once
	dummyPasswordHash string
)

func checkDummyPassword(password string) {
	dummyPasswordOnce.Do(func() {
		dummyPasswordHash, _ = appauth.HashPassword("dummy-password-that-is-never-valid")
	})
	if dummyPasswordHash != "" {
		_ = appauth.CheckPassword(dummyPasswordHash, password)
	}
}
