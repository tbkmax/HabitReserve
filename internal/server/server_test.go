package server

import (
	"net/http"
	"testing"
	"time"

	"app/internal/config"
)

func TestNewServer(t *testing.T) {
	cfg := &config.Config{
		Port:            "9090",
		Host:            "127.0.0.1",
		ReadTimeout:     5 * time.Second,
		WriteTimeout:    5 * time.Second,
		IdleTimeout:     30 * time.Second,
		ShutdownTimeout: 5 * time.Second,
	}

	handler := http.NewServeMux()
	srv := New(cfg, handler)

	if srv.httpServer.Addr != "127.0.0.1:9090" {
		t.Errorf("expected Addr '127.0.0.1:9090', got %q", srv.httpServer.Addr)
	}
	if srv.httpServer.ReadTimeout != 5*time.Second {
		t.Errorf("expected ReadTimeout 5s, got %v", srv.httpServer.ReadTimeout)
	}
	if srv.httpServer.WriteTimeout != 5*time.Second {
		t.Errorf("expected WriteTimeout 5s, got %v", srv.httpServer.WriteTimeout)
	}
	if srv.httpServer.IdleTimeout != 30*time.Second {
		t.Errorf("expected IdleTimeout 30s, got %v", srv.httpServer.IdleTimeout)
	}
}
