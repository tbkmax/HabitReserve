package config

import (
	"os"
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	os.Unsetenv("PORT")
	os.Unsetenv("HOST")
	os.Unsetenv("READ_TIMEOUT")
	os.Unsetenv("WRITE_TIMEOUT")
	os.Unsetenv("IDLE_TIMEOUT")
	os.Unsetenv("SHUTDOWN_TIMEOUT")
	os.Unsetenv("ADMIN_SESSION_TTL")
	os.Unsetenv("ADMIN_BOOTSTRAP_EMAIL")
	os.Unsetenv("ADMIN_BOOTSTRAP_PASSWORD")
	os.Unsetenv("ADMIN_ENABLE_PERMANENT_DELETE")
	os.Unsetenv("TRUSTED_PROXY_CIDRS")

	cfg := Load()

	if cfg.Port != "8080" {
		t.Errorf("expected default Port '8080', got %q", cfg.Port)
	}
	if cfg.Host != "" {
		t.Errorf("expected default Host '', got %q", cfg.Host)
	}
	if cfg.Addr() != ":8080" {
		t.Errorf("expected Addr ':8080', got %q", cfg.Addr())
	}
	if cfg.ReadTimeout != 10*time.Second {
		t.Errorf("expected default ReadTimeout 10s, got %v", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 10*time.Second {
		t.Errorf("expected default WriteTimeout 10s, got %v", cfg.WriteTimeout)
	}
	if cfg.IdleTimeout != 120*time.Second {
		t.Errorf("expected default IdleTimeout 120s, got %v", cfg.IdleTimeout)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("expected default ShutdownTimeout 10s, got %v", cfg.ShutdownTimeout)
	}
	if cfg.AdminSessionTTL != 30*time.Minute || cfg.AdminBootstrapEmail != "" || cfg.AdminEnablePermanentDelete {
		t.Errorf("unexpected default admin configuration: %#v", cfg)
	}
	if cfg.TrustedProxyCIDRs != "" {
		t.Errorf("expected no trusted proxies by default, got %q", cfg.TrustedProxyCIDRs)
	}
}

func TestLoad_CustomEnv(t *testing.T) {
	t.Setenv("PORT", "3000")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("READ_TIMEOUT", "5s")
	t.Setenv("WRITE_TIMEOUT", "15s")
	t.Setenv("IDLE_TIMEOUT", "60s")
	t.Setenv("SHUTDOWN_TIMEOUT", "20s")
	t.Setenv("ADMIN_SESSION_TTL", "15m")
	t.Setenv("ADMIN_BOOTSTRAP_EMAIL", " Owner@Example.Test ")
	t.Setenv("ADMIN_BOOTSTRAP_PASSWORD", "administrator-password")
	t.Setenv("ADMIN_ENABLE_PERMANENT_DELETE", "true")
	t.Setenv("TRUSTED_PROXY_CIDRS", " 172.30.0.2/32 ")
	t.Setenv("RATE_LIMIT_MAX_ENTRIES", "1234")
	t.Setenv("RATE_LIMIT_LOGIN_IP_REQUESTS", "12")
	t.Setenv("RATE_LIMIT_LOGIN_IP_WINDOW", "2m")
	t.Setenv("RATE_LIMIT_LOGIN_IP_BURST", "4")
	t.Setenv("RATE_LIMIT_LOGIN_FAILURE_THRESHOLD", "3")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_BASE", "10s")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_MAX", "5m")

	cfg := Load()

	if cfg.Port != "3000" {
		t.Errorf("expected Port '3000', got %q", cfg.Port)
	}
	if cfg.Host != "127.0.0.1" {
		t.Errorf("expected Host '127.0.0.1', got %q", cfg.Host)
	}
	if cfg.Addr() != "127.0.0.1:3000" {
		t.Errorf("expected Addr '127.0.0.1:3000', got %q", cfg.Addr())
	}
	if cfg.ReadTimeout != 5*time.Second {
		t.Errorf("expected ReadTimeout 5s, got %v", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 15*time.Second {
		t.Errorf("expected WriteTimeout 15s, got %v", cfg.WriteTimeout)
	}
	if cfg.IdleTimeout != 60*time.Second {
		t.Errorf("expected IdleTimeout 60s, got %v", cfg.IdleTimeout)
	}
	if cfg.ShutdownTimeout != 20*time.Second {
		t.Errorf("expected ShutdownTimeout 20s, got %v", cfg.ShutdownTimeout)
	}
	if cfg.AdminSessionTTL != 15*time.Minute || cfg.AdminBootstrapEmail != "owner@example.test" || cfg.AdminBootstrapPassword != "administrator-password" || !cfg.AdminEnablePermanentDelete {
		t.Errorf("unexpected custom admin configuration: %#v", cfg)
	}
	if cfg.TrustedProxyCIDRs != "172.30.0.2/32" {
		t.Errorf("unexpected trusted proxy configuration: %q", cfg.TrustedProxyCIDRs)
	}
	if cfg.RateLimits.MaxEntries != 1234 || cfg.RateLimits.LoginIP.Requests != 12 || cfg.RateLimits.LoginIP.Window != 2*time.Minute || cfg.RateLimits.LoginIP.Burst != 4 {
		t.Errorf("unexpected rate-limit configuration: %#v", cfg.RateLimits)
	}
	if cfg.RateLimits.LoginFailures.Threshold != 3 || cfg.RateLimits.LoginFailures.BaseDelay != 10*time.Second || cfg.RateLimits.LoginFailures.MaxDelay != 5*time.Minute {
		t.Errorf("unexpected login cooldown configuration: %#v", cfg.RateLimits.LoginFailures)
	}
}

func TestLoad_InvalidDurationFallback(t *testing.T) {
	t.Setenv("READ_TIMEOUT", "invalid_duration")
	t.Setenv("RATE_LIMIT_LOGIN_IP_REQUESTS", "0")
	t.Setenv("RATE_LIMIT_LOGIN_IP_WINDOW", "-1s")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_BASE", "10m")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_MAX", "1m")

	cfg := Load()

	if cfg.ReadTimeout != 10*time.Second {
		t.Errorf("expected fallback ReadTimeout 10s for invalid input, got %v", cfg.ReadTimeout)
	}
	if cfg.RateLimits.LoginIP.Requests != 20 || cfg.RateLimits.LoginIP.Window != 5*time.Minute {
		t.Errorf("invalid rate-limit values did not use defaults: %#v", cfg.RateLimits.LoginIP)
	}
	if cfg.RateLimits.LoginFailures.MaxDelay != 10*time.Minute {
		t.Errorf("max cooldown should be raised to base cooldown, got %v", cfg.RateLimits.LoginFailures.MaxDelay)
	}
}
