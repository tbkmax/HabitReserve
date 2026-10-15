package observability

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testMetrics(t *testing.T) *Metrics {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://test:test@localhost:5432/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return New(pool)
}

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", w.Code)
	}
	return w.Body.String()
}

func TestRequestMetricsUseRoutePattern(t *testing.T) {
	m := testMetrics(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	for _, path := range []string{"/items/one", "/items/two"} {
		m.Middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	output := scrape(t, m)
	if !strings.Contains(output, `habitreserve_http_requests_total{method="GET",route="GET /items/{id}",status="202"} 2`) {
		t.Fatalf("route-pattern series missing:\n%s", output)
	}
	if strings.Contains(output, "/items/one") || strings.Contains(output, "/items/two") {
		t.Fatal("raw URL leaked into metric labels")
	}
}

func TestMetricsListenerIsSeparateFromApplicationMux(t *testing.T) {
	m := testMetrics(t)
	response := httptest.NewRecorder()
	m.Middleware(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("application mux exposed metrics: %d", response.Code)
	}
}

func TestMiddlewarePreservesSSEFlushing(t *testing.T) {
	m := testMetrics(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/time-bank/v2/events", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("SSE flush failed: %v", err)
		}
		_, _ = io.WriteString(w, "data: ok\n\n")
	})
	w := httptest.NewRecorder()
	m.Middleware(mux).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/time-bank/v2/events", nil))
	if !w.Flushed || w.Body.String() != "data: ok\n\n" {
		t.Fatalf("SSE output was not flushed: %q", w.Body.String())
	}
	if !strings.Contains(scrape(t, m), `habitreserve_sse_connections{route="/api/time-bank/v2/events"} 0`) {
		t.Fatal("SSE gauge did not return to zero")
	}
}

func TestJobOutcomeMetrics(t *testing.T) {
	m := testMetrics(t)
	m.ObserveJob("due_deletions", nil)
	m.ObserveJob("due_deletions", context.DeadlineExceeded)
	output := scrape(t, m)
	if !strings.Contains(output, `habitreserve_job_runs_total{job="due_deletions",result="success"} 1`) ||
		!strings.Contains(output, `habitreserve_job_runs_total{job="due_deletions",result="failure"} 1`) ||
		!strings.Contains(output, `habitreserve_job_last_success_timestamp_seconds{job="due_deletions"}`) {
		t.Fatalf("job metrics missing:\n%s", output)
	}
}
