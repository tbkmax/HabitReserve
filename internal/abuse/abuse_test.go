package abuse

import (
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTokenBucketDeniesAndRefills(t *testing.T) {
	config := DefaultConfig()
	guard := New(config)
	now := time.Unix(1_000, 0)
	guard.now = func() time.Time { return now }
	policy := Limit{Name: "test", Requests: 2, Window: time.Minute, Burst: 2}

	if !guard.Allow(policy, "client").Allowed || !guard.Allow(policy, "client").Allowed {
		t.Fatal("initial burst should be allowed")
	}
	denied := guard.Allow(policy, "client")
	if denied.Allowed || denied.RetryAfter != 30*time.Second {
		t.Fatalf("denied decision = %#v, want 30 second retry", denied)
	}
	now = now.Add(30 * time.Second)
	if !guard.Allow(policy, "client").Allowed {
		t.Fatal("one token should refill after 30 seconds")
	}
}

func TestDisabledGuardSkipsThrottleAndCooldown(t *testing.T) {
	config := DefaultConfig()
	config.Disabled = true
	guard := New(config)
	for range 10 {
		if decision := guard.Allow(config.Registration, "client"); !decision.Allowed {
			t.Fatalf("disabled bucket denied: %#v", decision)
		}
		if decision := guard.LoginFailed("identity"); !decision.Allowed {
			t.Fatalf("disabled cooldown denied: %#v", decision)
		}
	}
	if !guard.LoginAllowed("identity").Allowed || len(guard.buckets) != 0 || len(guard.failures) != 0 {
		t.Fatal("disabled guard stored throttling state")
	}
}

func TestTokenBucketConcurrentBurst(t *testing.T) {
	guard := New(DefaultConfig())
	policy := Limit{Name: "concurrent", Requests: 10, Window: time.Hour, Burst: 10}
	var allowed atomic.Int64
	var group sync.WaitGroup
	for range 100 {
		group.Add(1)
		go func() {
			defer group.Done()
			if guard.Allow(policy, "client").Allowed {
				allowed.Add(1)
			}
		}()
	}
	group.Wait()
	if got := allowed.Load(); got != 10 {
		t.Fatalf("allowed %d concurrent requests, want exactly the burst of 10", got)
	}
}

func TestProgressiveLoginCooldownAndReset(t *testing.T) {
	config := DefaultConfig()
	config.LoginFailures = LoginPolicy{Threshold: 2, BaseDelay: time.Second, MaxDelay: 4 * time.Second, ResetAfter: time.Hour}
	guard := New(config)
	now := time.Unix(1_000, 0)
	guard.now = func() time.Time { return now }

	if !guard.LoginFailed("identity").Allowed {
		t.Fatal("first failure should not start cooldown")
	}
	if decision := guard.LoginFailed("identity"); decision.Allowed || decision.RetryAfter != time.Second {
		t.Fatalf("second failure = %#v, want one second cooldown", decision)
	}
	now = now.Add(time.Second)
	if decision := guard.LoginFailed("identity"); decision.Allowed || decision.RetryAfter != 2*time.Second {
		t.Fatalf("third failure = %#v, want two second cooldown", decision)
	}
	guard.LoginSucceeded("identity")
	if !guard.LoginAllowed("identity").Allowed {
		t.Fatal("successful login should clear cooldown state")
	}
}

func TestBoundedStateFailsClosed(t *testing.T) {
	config := DefaultConfig()
	config.MaxEntries = 1
	guard := New(config)
	policy := Limit{Name: "test", Requests: 1, Window: time.Minute, Burst: 1}
	if !guard.Allow(policy, "first").Allowed {
		t.Fatal("first key should be allowed")
	}
	if decision := guard.Allow(policy, "second"); decision.Allowed {
		t.Fatal("new key should fail closed when state is full")
	}
}

func TestClientIPIgnoresForwardedHeadersAndStripsPort(t *testing.T) {
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "[2001:db8::1]:54321"
	request.Header.Set("X-Forwarded-For", "203.0.113.8")
	if got := ClientIP(request); got != "2001:db8::1" {
		t.Fatalf("ClientIP = %q, want direct IPv6 address", got)
	}
}
