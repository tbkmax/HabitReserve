package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"app/internal/handler"
)

func TestHealth(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}

	if got := rr.Body.String(); got != "OK" {
		t.Errorf("got body %q, want %q", got, "OK")
	}
}
