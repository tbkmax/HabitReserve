package config

import (
	"strings"
	"testing"
	"time"
)

const testJWTSecret = "0123456789abcdef0123456789abcdef"

func setRequiredPublicEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://timebank:test-password@localhost:5432/timebank?sslmode=disable")
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("ADMIN_AUTO_BOOTSTRAP", "")
	t.Setenv("ADMIN_ENABLE_PERMANENT_DELETE", "")
	t.Setenv("ACCOUNT_CLEANUP_EXECUTION_ENABLED", "")
	t.Setenv("PASSKEY_SIGNUP_REQUIRED", "")
	t.Setenv("WEBAUTHN_RP_ID", "")
	t.Setenv("WEBAUTHN_ORIGIN", "")
	t.Setenv("LOCAL_DEV_DISABLE_RATE_LIMITS", "")
}

func TestLoadPublicLocalDevelopmentRateLimitOverride(t *testing.T) {
	setRequiredPublicEnvironment(t)
	cfg, err := LoadPublic()
	if err != nil || cfg.RateLimits.Disabled {
		t.Fatalf("default rate limits = %#v, %v", cfg, err)
	}
	t.Setenv("LOCAL_DEV_DISABLE_RATE_LIMITS", "true")
	cfg, err = LoadPublic()
	if err != nil || !cfg.RateLimits.Disabled {
		t.Fatalf("localhost override = %#v, %v", cfg, err)
	}
	t.Setenv("WEBAUTHN_ORIGIN", "https://example.test")
	if _, err := LoadPublic(); err == nil || !strings.Contains(err.Error(), "LOCAL_DEV_DISABLE_RATE_LIMITS requires") {
		t.Fatalf("non-local origin error = %v", err)
	}
	t.Setenv("WEBAUTHN_ORIGIN", "https://localhost")
	t.Setenv("LOCAL_DEV_DISABLE_RATE_LIMITS", "yes")
	if _, err := LoadPublic(); err == nil || !strings.Contains(err.Error(), "LOCAL_DEV_DISABLE_RATE_LIMITS must be true or false") {
		t.Fatalf("invalid override error = %v", err)
	}
}

func TestLoadPublic_Defaults(t *testing.T) {
	setRequiredPublicEnvironment(t)
	for _, key := range []string{"PORT", "HOST", "METRICS_ADDR", "READ_TIMEOUT", "WRITE_TIMEOUT", "IDLE_TIMEOUT", "SHUTDOWN_TIMEOUT", "ADMIN_SESSION_TTL", "ADMIN_BOOTSTRAP_EMAIL", "ADMIN_BOOTSTRAP_PASSWORD", "TRUSTED_PROXY_CIDRS"} {
		t.Setenv(key, "")
	}

	cfg, err := LoadPublic()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8080" || cfg.Host != "" || cfg.Addr() != ":8080" {
		t.Fatalf("unexpected default address configuration: %#v", cfg)
	}
	if cfg.MetricsAddr != "127.0.0.1:9090" {
		t.Fatalf("unexpected default metrics address: %q", cfg.MetricsAddr)
	}
	adminCfg, err := LoadAdmin()
	if err != nil {
		t.Fatal(err)
	}
	if adminCfg.MetricsAddr != "127.0.0.1:9091" {
		t.Fatalf("unexpected default admin metrics address: %q", adminCfg.MetricsAddr)
	}
	if cfg.ReadTimeout != 10*time.Second || cfg.WriteTimeout != 10*time.Second || cfg.IdleTimeout != 120*time.Second || cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected timeout defaults: %#v", cfg)
	}
	if cfg.AdminSessionTTL != 30*time.Minute || cfg.AdminBootstrapEmail != "" || cfg.AdminEnablePermanentDelete || cfg.AccountCleanupExecutionEnabled {
		t.Fatalf("unexpected default admin/destructive configuration: %#v", cfg)
	}
	if cfg.TrustedProxyCIDRs != "" {
		t.Fatalf("expected no trusted proxies by default, got %q", cfg.TrustedProxyCIDRs)
	}
	if cfg.WebAuthnRPID != "localhost" || cfg.WebAuthnOrigin != "https://localhost" || !cfg.PasskeySignupRequired {
		t.Fatalf("unexpected passkey defaults: %#v", cfg)
	}
}

func TestLoadPublic_PasskeySignupRollbackOverride(t *testing.T) {
	setRequiredPublicEnvironment(t)
	t.Setenv("PASSKEY_SIGNUP_REQUIRED", "false")
	cfg, err := LoadPublic()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PasskeySignupRequired {
		t.Fatal("explicit rollback override did not disable passkey signup requirement")
	}
}

func TestLoadPublic_CustomEnvironment(t *testing.T) {
	setRequiredPublicEnvironment(t)
	t.Setenv("PORT", "3000")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("METRICS_ADDR", "127.0.0.1:9191")
	t.Setenv("READ_TIMEOUT", "5s")
	t.Setenv("WRITE_TIMEOUT", "15s")
	t.Setenv("IDLE_TIMEOUT", "60s")
	t.Setenv("SHUTDOWN_TIMEOUT", "20s")
	t.Setenv("ADMIN_SESSION_TTL", "15m")
	t.Setenv("ADMIN_BOOTSTRAP_EMAIL", " Owner@Example.Test ")
	t.Setenv("ADMIN_BOOTSTRAP_PASSWORD", "administrator-password")
	t.Setenv("ADMIN_ENABLE_PERMANENT_DELETE", "true")
	t.Setenv("ACCOUNT_CLEANUP_EXECUTION_ENABLED", "true")
	t.Setenv("TRUSTED_PROXY_CIDRS", " 172.30.0.2/32 ")
	t.Setenv("WEBAUTHN_RP_ID", "habitreserve.example")
	t.Setenv("WEBAUTHN_ORIGIN", "https://habitreserve.example")
	t.Setenv("PASSKEY_SIGNUP_REQUIRED", "true")
	t.Setenv("RATE_LIMIT_MAX_ENTRIES", "1234")
	t.Setenv("RATE_LIMIT_LOGIN_IP_REQUESTS", "12")
	t.Setenv("RATE_LIMIT_LOGIN_IP_WINDOW", "2m")
	t.Setenv("RATE_LIMIT_LOGIN_IP_BURST", "4")
	t.Setenv("RATE_LIMIT_LOGIN_FAILURE_THRESHOLD", "3")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_BASE", "10s")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_MAX", "5m")

	cfg, err := LoadPublic()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "3000" || cfg.Host != "127.0.0.1" || cfg.Addr() != "127.0.0.1:3000" {
		t.Fatalf("unexpected custom address configuration: %#v", cfg)
	}
	if cfg.MetricsAddr != "127.0.0.1:9191" {
		t.Fatalf("unexpected metrics address: %q", cfg.MetricsAddr)
	}
	if cfg.ReadTimeout != 5*time.Second || cfg.WriteTimeout != 15*time.Second || cfg.IdleTimeout != 60*time.Second || cfg.ShutdownTimeout != 20*time.Second {
		t.Fatalf("unexpected custom timeout configuration: %#v", cfg)
	}
	if cfg.AdminSessionTTL != 15*time.Minute || cfg.AdminBootstrapEmail != "owner@example.test" || cfg.AdminBootstrapPassword != "administrator-password" || cfg.AdminEnablePermanentDelete || !cfg.AccountCleanupExecutionEnabled {
		t.Fatalf("unexpected custom admin configuration: %#v", cfg)
	}
	adminCfg, err := LoadAdmin()
	if err != nil {
		t.Fatal(err)
	}
	if !adminCfg.AdminEnablePermanentDelete || !adminCfg.AccountCleanupExecutionEnabled {
		t.Fatalf("admin service did not load destructive interlocks: %#v", adminCfg)
	}
	if cfg.TrustedProxyCIDRs != "172.30.0.2/32" {
		t.Fatalf("unexpected trusted proxy configuration: %q", cfg.TrustedProxyCIDRs)
	}
	if cfg.WebAuthnRPID != "habitreserve.example" || cfg.WebAuthnOrigin != "https://habitreserve.example" || !cfg.PasskeySignupRequired {
		t.Fatalf("unexpected passkey configuration: %#v", cfg)
	}
	if cfg.RateLimits.MaxEntries != 1234 || cfg.RateLimits.LoginIP.Requests != 12 || cfg.RateLimits.LoginIP.Window != 2*time.Minute || cfg.RateLimits.LoginIP.Burst != 4 {
		t.Fatalf("unexpected rate-limit configuration: %#v", cfg.RateLimits)
	}
	if cfg.RateLimits.LoginFailures.Threshold != 3 || cfg.RateLimits.LoginFailures.BaseDelay != 10*time.Second || cfg.RateLimits.LoginFailures.MaxDelay != 5*time.Minute {
		t.Fatalf("unexpected login cooldown configuration: %#v", cfg.RateLimits.LoginFailures)
	}
}

func TestLoadPublic_RequiredValues(t *testing.T) {
	tests := []struct {
		name      string
		database  string
		secret    string
		wantError string
	}{
		{name: "database URL", database: "", secret: testJWTSecret, wantError: "DATABASE_URL is required"},
		{name: "JWT secret", database: "postgres://example", secret: "", wantError: "JWT_SECRET is required"},
		{name: "short JWT secret", database: "postgres://example", secret: "too-short", wantError: "at least 32"},
		{name: "old JWT fallback", database: "postgres://example", secret: "development-only-change-me", wantError: "placeholder"},
		{name: "documented JWT placeholder", database: "postgres://example", secret: "replace-with-a-long-random-secret", wantError: "placeholder"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", test.database)
			t.Setenv("JWT_SECRET", test.secret)
			t.Setenv("ADMIN_ENABLE_PERMANENT_DELETE", "")
			t.Setenv("ACCOUNT_CLEANUP_EXECUTION_ENABLED", "")
			_, err := LoadPublic()
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("error = %v, want text %q", err, test.wantError)
			}
		})
	}
}

func TestLoadAdmin_DoesNotRequireJWTSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://timebank:test-password@localhost:5432/timebank")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("ADMIN_ENABLE_PERMANENT_DELETE", "false")
	t.Setenv("ACCOUNT_CLEANUP_EXECUTION_ENABLED", "false")
	if _, err := LoadAdmin(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAdminAutoBootstrapDefaultsOffAndRequiresBoolean(t *testing.T) {
	setRequiredPublicEnvironment(t)
	t.Setenv("ADMIN_AUTO_BOOTSTRAP", "")
	cfg, err := LoadAdmin()
	if err != nil || cfg.AdminAutoBootstrap {
		t.Fatalf("default auto bootstrap = %#v, %v", cfg, err)
	}
	t.Setenv("ADMIN_AUTO_BOOTSTRAP", "true")
	cfg, err = LoadAdmin()
	if err != nil || !cfg.AdminAutoBootstrap {
		t.Fatalf("enabled auto bootstrap = %#v, %v", cfg, err)
	}
	t.Setenv("ADMIN_AUTO_BOOTSTRAP", "yes")
	if _, err := LoadAdmin(); err == nil || !strings.Contains(err.Error(), "ADMIN_AUTO_BOOTSTRAP must be true or false") {
		t.Fatalf("invalid auto bootstrap flag error = %v", err)
	}
}

func TestLoadAdminSessionBoundsAndHTTPException(t *testing.T) {
	setRequiredPublicEnvironment(t)
	for _, value := range []string{"invalid", "0", "4m", "61m", "-5m"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("ADMIN_SESSION_TTL", value)
			if _, err := LoadAdmin(); err == nil || !strings.Contains(err.Error(), "ADMIN_SESSION_TTL") {
				t.Fatalf("TTL %q error = %v", value, err)
			}
		})
	}
	for _, value := range []string{"5m", "60m"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("ADMIN_SESSION_TTL", value)
			cfg, err := LoadAdmin()
			want, _ := time.ParseDuration(value)
			if err != nil || cfg.AdminSessionTTL != want {
				t.Fatalf("TTL %q: %#v %v", value, cfg, err)
			}
		})
	}
	t.Setenv("ADMIN_SESSION_TTL", "")
	t.Setenv("ADMIN_ALLOW_INSECURE_LOCAL_HTTP", "yes")
	if _, err := LoadAdmin(); err == nil || !strings.Contains(err.Error(), "ADMIN_ALLOW_INSECURE_LOCAL_HTTP") {
		t.Fatalf("insecure HTTP flag error = %v", err)
	}
	t.Setenv("ADMIN_ALLOW_INSECURE_LOCAL_HTTP", "true")
	cfg, err := LoadAdmin()
	if err != nil || !cfg.AdminAllowInsecureLocalHTTP {
		t.Fatalf("insecure HTTP flag = %#v %v", cfg, err)
	}
}

func TestLoad_StrictDestructiveFlags(t *testing.T) {
	setRequiredPublicEnvironment(t)
	for _, key := range []string{"ADMIN_ENABLE_PERMANENT_DELETE", "ACCOUNT_CLEANUP_EXECUTION_ENABLED"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "yes")
			var err error
			if key == "ADMIN_ENABLE_PERMANENT_DELETE" {
				_, err = LoadAdmin()
			} else {
				_, err = LoadPublic()
			}
			if err == nil || !strings.Contains(err.Error(), key+" must be true or false") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestLoadPublicRejectsInvalidPasskeyRolloutFlag(t *testing.T) {
	setRequiredPublicEnvironment(t)
	t.Setenv("PASSKEY_SIGNUP_REQUIRED", "yes")
	if _, err := LoadPublic(); err == nil || !strings.Contains(err.Error(), "PASSKEY_SIGNUP_REQUIRED") {
		t.Fatalf("invalid rollout flag error = %v", err)
	}
}

func TestLoad_InvalidDurationFallback(t *testing.T) {
	setRequiredPublicEnvironment(t)
	t.Setenv("READ_TIMEOUT", "invalid_duration")
	t.Setenv("RATE_LIMIT_LOGIN_IP_REQUESTS", "0")
	t.Setenv("RATE_LIMIT_LOGIN_IP_WINDOW", "-1s")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_BASE", "10m")
	t.Setenv("RATE_LIMIT_LOGIN_COOLDOWN_MAX", "1m")

	cfg, err := LoadPublic()
	if err != nil {
		t.Fatal(err)
	}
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
