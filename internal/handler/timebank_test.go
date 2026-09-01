package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"app/internal/handler"
)

func TestRootServesIndex(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestChartsPage(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/charts.html", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestCleanChartsRoute(t *testing.T) {
	mux := handler.NewMux()

	req := httptest.NewRequest(http.MethodGet, "/charts", nil)
	rr := httptest.NewRecorder()

	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rr.Code, http.StatusOK)
	}
}
