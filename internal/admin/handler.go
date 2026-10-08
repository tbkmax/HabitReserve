package admin

import (
	"net/http"
	"time"

	"app/internal/abuse"
)

const (
	adminCookieName = "timebank_admin_session"
	maxBody         = 1 << 20
)

type sessionContextKey struct{}

type Handler struct {
	sessionStore            SessionStore
	userStore               UserAdministrationStore
	announcementStore       AnnouncementStore
	auditStore              AuditStore
	operationsStore         OperationsStore
	cleanupStore            AccountCleanupStore
	sessionTTL              time.Duration
	deletionEnabled         bool
	cleanupExecutionEnabled bool
	loginLimiter            *abuse.Guard
	loginPolicy             abuse.Limit
}

func NewHandler(store Store, sessionTTL time.Duration, deletionEnabled, cleanupExecutionEnabled bool) *Handler {
	config := abuse.DefaultConfig()
	config.MaxEntries = 10_000
	policy := abuse.Limit{Name: "admin.login.ip", Requests: 5, Window: 5 * time.Minute, Burst: 5}
	return &Handler{
		sessionStore: store, userStore: store, announcementStore: store, auditStore: store, operationsStore: store, cleanupStore: store,
		sessionTTL: sessionTTL, deletionEnabled: deletionEnabled, cleanupExecutionEnabled: cleanupExecutionEnabled,
		loginLimiter: abuse.New(config), loginPolicy: policy,
	}
}

func (h *Handler) Mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /api/session", h.login)
	mux.Handle("GET /api/session", h.authenticateAPI(http.HandlerFunc(h.currentSession)))
	mux.Handle("DELETE /api/session", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.logout))))
	mux.Handle("GET /api/users", h.authenticateAPI(http.HandlerFunc(h.users)))
	mux.Handle("GET /api/users/{id}", h.authenticateAPI(http.HandlerFunc(h.userDetail)))
	mux.Handle("GET /api/overview", h.authenticateAPI(http.HandlerFunc(h.overview)))
	mux.Handle("GET /api/jobs", h.authenticateAPI(http.HandlerFunc(h.jobs)))
	mux.Handle("GET /api/audit", h.authenticateAPI(http.HandlerFunc(h.auditEvents)))
	mux.Handle("GET /api/users/{id}/deletion-preview", h.authenticateAPI(http.HandlerFunc(h.deletionPreview)))
	mux.Handle("DELETE /api/users/{id}", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.deleteUser))))
	mux.Handle("GET /api/announcements", h.authenticateAPI(http.HandlerFunc(h.announcements)))
	mux.Handle("GET /api/account-cleanup/policy", h.authenticateAPI(http.HandlerFunc(h.accountPolicy)))
	mux.Handle("PUT /api/account-cleanup/policy", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.updateAccountPolicy))))
	mux.Handle("GET /api/account-cleanup/preview", h.authenticateAPI(http.HandlerFunc(h.accountCleanupPreview)))
	mux.Handle("GET /api/account-cleanup/whitelist", h.authenticateAPI(http.HandlerFunc(h.whitelist)))
	mux.Handle("POST /api/account-cleanup/whitelist", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.addWhitelist))))
	mux.Handle("DELETE /api/account-cleanup/whitelist/{id}", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.removeWhitelist))))
	mux.Handle("POST /api/announcements", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.createAnnouncement))))
	mux.Handle("POST /api/announcements/{id}/publish", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.publishAnnouncement))))
	mux.Handle("DELETE /api/announcements/{id}", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.cancelAnnouncement))))
	for _, path := range []string{"/", "/overview", "/users", "/announcements", "/policies", "/jobs", "/audit"} {
		mux.Handle("GET "+path, h.authenticatePage(http.HandlerFunc(h.dashboardPage)))
	}
	mux.Handle("GET /admin-static/{name...}", adminStaticServer())
	return mux
}
