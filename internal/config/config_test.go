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
}

func TestLoad_InvalidDurationFallback(t *testing.T) {
	t.Setenv("READ_TIMEOUT", "invalid_duration")

	cfg := Load()

	if cfg.ReadTimeout != 10*time.Second {
		t.Errorf("expected fallback ReadTimeout 10s for invalid input, got %v", cfg.ReadTimeout)
	}
}
