package observability

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics owns one private Prometheus registry for one service process.
type Metrics struct {
	registry       *prometheus.Registry
	requests       *prometheus.CounterVec
	duration       *prometheus.HistogramVec
	sse            *prometheus.GaugeVec
	jobs           *prometheus.CounterVec
	lastJobSuccess *prometheus.GaugeVec
}

func New(pool *pgxpool.Pool) *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{
		registry: registry,
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "habitreserve", Name: "http_requests_total",
			Help: "Completed HTTP requests by route, method, and status.",
		}, []string{"route", "method", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "habitreserve", Name: "http_request_duration_seconds",
			Help:    "HTTP request duration, including the lifetime of event streams.",
			Buckets: prometheus.DefBuckets,
		}, []string{"route", "method"}),
		sse: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "habitreserve", Name: "sse_connections",
			Help: "Open server-sent event connections by route.",
		}, []string{"route"}),
		jobs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "habitreserve", Name: "job_runs_total",
			Help: "Completed background job runs by job and result.",
		}, []string{"job", "result"}),
		lastJobSuccess: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "habitreserve", Name: "job_last_success_timestamp_seconds",
			Help: "Unix timestamp of the last successful background job run.",
		}, []string{"job"}),
	}
	registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	registry.MustRegister(m.requests, m.duration, m.sse, m.jobs, m.lastJobSuccess)
	registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Namespace: "habitreserve", Name: "database_pool_acquired_connections",
		Help: "Acquired PostgreSQL pool connections.",
	}, func() float64 { return float64(pool.Stat().AcquiredConns()) }))
	registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Namespace: "habitreserve", Name: "database_pool_idle_connections",
		Help: "Idle PostgreSQL pool connections.",
	}, func() float64 { return float64(pool.Stat().IdleConns()) }))
	registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Namespace: "habitreserve", Name: "database_pool_max_connections",
		Help: "Maximum PostgreSQL pool connections.",
	}, func() float64 { return float64(pool.Stat().MaxConns()) }))
	return m
}

// ObserveJob records outcomes using fixed job names supplied by the service.
func (m *Metrics) ObserveJob(job string, err error) {
	if err != nil {
		m.jobs.WithLabelValues(job, "failure").Inc()
		return
	}
	m.jobs.WithLabelValues(job, "success").Inc()
	m.lastJobSuccess.WithLabelValues(job).SetToCurrentTime()
}

// Handler is served only by the private metrics listener, never by a public mux.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

// Unwrap preserves ResponseController features used by SSE handlers.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

// Middleware records bounded route labels. Unknown paths share one label.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		writer := &statusWriter{ResponseWriter: w}
		sseRoute := eventRoute(r.URL.Path)
		if sseRoute != "" {
			m.sse.WithLabelValues(sseRoute).Inc()
			defer m.sse.WithLabelValues(sseRoute).Dec()
		}
		defer func() {
			route := r.Pattern
			if route == "" || route == "/" {
				route = "unmatched"
			}
			status := writer.status
			if status == 0 {
				status = http.StatusOK
			}
			m.requests.WithLabelValues(route, r.Method, strconv.Itoa(status)).Inc()
			m.duration.WithLabelValues(route, r.Method).Observe(time.Since(started).Seconds())
		}()
		next.ServeHTTP(writer, r)
	})
}

func eventRoute(path string) string {
	switch path {
	case "/api/time-bank/events", "/api/time-bank/v2/events", "/api/friend-events", "/api/dm-events", "/api/ranking/events":
		return path
	default:
		return ""
	}
}

// Server is an additional private listener for Prometheus scrapes.
type Server struct{ server *http.Server }

func (m *Metrics) Start(address string) (*Server, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", m.Handler())
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	return &Server{server: server}, nil
}

func (s *Server) Stop(ctx context.Context) error { return s.server.Shutdown(ctx) }
