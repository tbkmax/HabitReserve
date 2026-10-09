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
	allowInsecureLocalHTTP  bool
	loginLimiter            *abuse.Guard
	loginPolicy             abuse.Limit
}

// AllowInsecureLocalHTTP enables the explicit loopback browser exception used
// for local development and SSH tunnels. Other browser origins require HTTPS.
func (h *Handler) AllowInsecureLocalHTTP() { h.allowInsecureLocalHTTP = true }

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

func (h *Handler) Mux() http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, capability Capability, write bool, handler http.HandlerFunc) {
		var next http.Handler = handler
		if write {
			next = h.requireCSRF(next)
		}
		mux.Handle(pattern, h.authenticateAPI(h.requireCapability(capability, next)))
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /api/session", h.login)
	api("GET /api/session", CapSessionRead, false, h.currentSession)
	api("DELETE /api/session", CapSessionLogout, true, h.logout)
	api("GET /api/users", CapUsersRead, false, h.users)
	api("GET /api/users/{id}", CapUserDetailRead, false, h.userDetail)
	api("GET /api/overview", CapOverviewRead, false, h.overview)
	api("GET /api/jobs", CapJobsRead, false, h.jobs)
	api("GET /api/audit", CapAuditRead, false, h.auditEvents)
	api("GET /api/users/{id}/deletion-preview", CapDeletionPreview, false, h.deletionPreview)
	api("DELETE /api/users/{id}", CapUsersDelete, true, h.deleteUser)
	api("POST /api/users/{id}/suspend", CapUsersSuspend, true, h.suspendUser)
	api("POST /api/users/{id}/restore", CapUsersRestore, true, h.restoreUser)
	api("PUT /api/users/{id}/self-deletion", CapSelfDeletionManage, true, h.setSelfDeletionPermission)
	api("GET /api/announcements", CapAnnouncementsRead, false, h.announcements)
	api("GET /api/account-cleanup/policy", CapPolicyRead, false, h.accountPolicy)
	api("PUT /api/account-cleanup/policy", CapPolicyManage, true, h.updateAccountPolicy)
	api("GET /api/account-cleanup/preview", CapCleanupPreview, false, h.accountCleanupPreview)
	api("GET /api/account-cleanup/whitelist", CapWhitelistRead, false, h.whitelist)
	api("POST /api/account-cleanup/whitelist", CapWhitelistManage, true, h.addWhitelist)
	api("DELETE /api/account-cleanup/whitelist/{id}", CapWhitelistManage, true, h.removeWhitelist)
	api("POST /api/announcements", CapAnnouncementsManage, true, h.createAnnouncement)
	api("POST /api/announcements/{id}/publish", CapAnnouncementsManage, true, h.publishAnnouncement)
	api("DELETE /api/announcements/{id}", CapAnnouncementsManage, true, h.cancelAnnouncement)
	for path, capability := range map[string]Capability{"/": CapOverviewRead, "/overview": CapOverviewRead, "/users": CapUsersRead, "/announcements": CapAnnouncementsRead, "/policies": CapPolicyRead, "/jobs": CapJobsRead, "/audit": CapAuditRead} {
		mux.Handle("GET "+path, h.authenticatePage(h.requireCapability(capability, http.HandlerFunc(h.dashboardPage))))
	}
	mux.Handle("GET /admin-static/{name...}", adminStaticServer())
	return h.requireHTTPS(mux)
}
