package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"app/internal/requestinfo"
)

func TestCapabilityMatrixAndRoutes(t *testing.T) {
	routes := []struct {
		method, path, body string
		cap                Capability
	}{
		{"GET", "/", "", CapOverviewRead},
		{"GET", "/overview", "", CapOverviewRead},
		{"GET", "/users", "", CapUsersRead},
		{"GET", "/announcements", "", CapAnnouncementsRead},
		{"GET", "/policies", "", CapPolicyRead},
		{"GET", "/jobs", "", CapJobsRead},
		{"GET", "/audit", "", CapAuditRead},
		{"GET", "/api/session", "", CapSessionRead},
		{"DELETE", "/api/session", "", CapSessionLogout},
		{"GET", "/api/overview", "", CapOverviewRead},
		{"GET", "/api/users", "", CapUsersRead},
		{"GET", "/api/users/2", "", CapUserDetailRead},
		{"GET", "/api/users/2/deletion-preview", "", CapDeletionPreview},
		{"DELETE", "/api/users/2", `{"username":"Person","reason":"Valid reason","password":"administrator-password"}`, CapUsersDelete},
		{"POST", "/api/users/2/suspend", `{"reason":"Valid reason"}`, CapUsersSuspend},
		{"POST", "/api/users/2/restore", `{"reason":"Valid reason"}`, CapUsersRestore},
		{"PUT", "/api/users/2/self-deletion", `{"allowed":true,"reason":"User requested access"}`, CapSelfDeletionManage},
		{"GET", "/api/announcements", "", CapAnnouncementsRead},
		{"POST", "/api/announcements", `{"body":"An update","status":"draft"}`, CapAnnouncementsManage},
		{"POST", "/api/announcements/2/publish", `{"confirmation":"PUBLISH TO ALL"}`, CapAnnouncementsManage},
		{"DELETE", "/api/announcements/2", "", CapAnnouncementsManage},
		{"GET", "/api/account-cleanup/policy", "", CapPolicyRead},
		{"PUT", "/api/account-cleanup/policy", `{"enabled":false,"inactivity_days":30}`, CapPolicyManage},
		{"GET", "/api/account-cleanup/preview", "", CapCleanupPreview},
		{"GET", "/api/account-cleanup/whitelist", "", CapWhitelistRead},
		{"POST", "/api/account-cleanup/whitelist", `{"user_id":2,"reason":"Hold"}`, CapWhitelistManage},
		{"DELETE", "/api/account-cleanup/whitelist/2", "", CapWhitelistManage},
		{"GET", "/api/jobs", "", CapJobsRead},
		{"GET", "/api/audit", "", CapAuditRead},
	}
	for _, role := range []string{"support", "moderator", "owner", "unknown"} {
		for _, route := range routes {
			t.Run(role+" "+route.method+" "+route.path, func(t *testing.T) {
				handler, store := newMemoryHandler(t, role, true)
				request := newAdminRequest(route.method, route.path, bytes.NewBufferString(route.body))
				request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
				request.Header.Set("X-Admin-CSRF", "csrf-token")
				response := httptest.NewRecorder()
				handler.Mux().ServeHTTP(response, request)
				allowed := Can(role, route.cap)
				if allowed && response.Code == http.StatusForbidden || !allowed && response.Code != http.StatusForbidden {
					t.Fatalf("allowed=%v status=%d body=%s", allowed, response.Code, response.Body.String())
				}
				if !allowed && len(store.audits) != 1 || !allowed && store.audits[0].Action != "admin.access_denied" {
					t.Fatalf("denial audit = %#v", store.audits)
				}
			})
		}
	}
	for _, role := range []string{"support", "moderator", "owner", "unknown"} {
		for _, planned := range []Capability{CapJobsRetry, CapJobsCancel, CapIntegrityRead, CapIntegrityRun} {
			if Can(role, planned) {
				t.Fatalf("%s unexpectedly has planned capability %s", role, planned)
			}
		}
		if Can(role, "unlisted") {
			t.Fatalf("%s has unknown capability", role)
		}
	}
}

func TestSessionPermissionsAndAuditFailure(t *testing.T) {
	for _, role := range []string{"support", "moderator", "owner"} {
		handler, store := newMemoryHandler(t, role, true)
		request := newAdminRequest(http.MethodGet, "/api/session", nil)
		request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		response := httptest.NewRecorder()
		handler.Mux().ServeHTTP(response, request)
		var payload struct {
			Permissions map[Capability]bool `json:"permissions"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		for _, cap := range []Capability{CapUsersRead, CapUsersDelete, CapAnnouncementsManage, CapPolicyManage, CapJobsRetry} {
			if payload.Permissions[cap] != Can(role, cap) {
				t.Fatalf("%s %s mismatch", role, cap)
			}
		}
		store.auditError = errors.New("audit unavailable")
		body := `{"email":"owner@example.test","password":"administrator-password"}`
		login := httptest.NewRecorder()
		handler.Mux().ServeHTTP(login, newAdminRequest(http.MethodPost, "/api/session", bytes.NewBufferString(body)))
		if login.Code != http.StatusInternalServerError || store.sessionCreated || len(login.Result().Cookies()) != 0 {
			t.Fatalf("%s login audit failure = %d created=%v", role, login.Code, store.sessionCreated)
		}
	}
}

func TestUnknownRoleCannotSignIn(t *testing.T) {
	handler, store := newMemoryHandler(t, "unknown", true)
	request := newAdminRequest(http.MethodPost, "/api/session", bytes.NewBufferString(`{"email":"owner@example.test","password":"administrator-password"}`))
	response := httptest.NewRecorder()
	handler.Mux().ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || store.sessionCreated || len(response.Result().Cookies()) != 0 || len(store.audits) != 1 || store.audits[0].Reason != "role denied" {
		t.Fatalf("unknown role login = %d created=%v audits=%#v", response.Code, store.sessionCreated, store.audits)
	}
}

func TestFailedReauthenticationIsAuditedWithoutPassword(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	secret := "incorrect-private-password"
	request := newAdminRequest(http.MethodDelete, "/api/users/2", bytes.NewBufferString(`{"username":"Person","reason":"Valid reason","password":"`+secret+`"}`))
	request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	request.Header.Set("X-Admin-CSRF", "csrf-token")
	response := httptest.NewRecorder()
	handler.Mux().ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || store.deleted {
		t.Fatalf("failed reauth = %d deleted=%v", response.Code, store.deleted)
	}
	if len(store.audits) != 2 || store.audits[0].Action != "admin.reauthentication" || store.audits[0].Result != "failure" || store.audits[1].Action != "user.delete" {
		t.Fatalf("failed reauth audits = %#v", store.audits)
	}
	for _, event := range store.audits {
		encoded, _ := json.Marshal(event)
		if bytes.Contains(encoded, []byte(secret)) {
			t.Fatalf("password leaked into audit: %s", encoded)
		}
	}
}

func TestHTTPSLocalExceptionAndSessionLifecycle(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	strict := NewHandler(store, 30*time.Minute, true, false)
	loginBody := `{"email":"owner@example.test","password":"administrator-password"}`
	request := httptest.NewRequest(http.MethodPost, "http://localhost/api/session", bytes.NewBufferString(loginBody))
	request.Header.Set("X-Forwarded-Proto", "https")
	response := httptest.NewRecorder()
	strict.Mux().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("plain HTTP status=%d", response.Code)
	}

	for _, host := range []string{"admin.example.test", "localhost.evil.test"} {
		response = httptest.NewRecorder()
		handler.Mux().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://"+host+"/login", nil))
		if response.Code != http.StatusForbidden {
			t.Fatalf("HTTP host %s status=%d", host, response.Code)
		}
	}
	response = httptest.NewRecorder()
	handler.Mux().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "http://localhost/api/session", bytes.NewBufferString(loginBody)))
	if response.Code != http.StatusOK || len(response.Result().Cookies()) != 1 || response.Result().Cookies()[0].Secure {
		t.Fatalf("local HTTP login = %d cookies=%v", response.Code, response.Result().Cookies())
	}
	response = httptest.NewRecorder()
	strict.Mux().ServeHTTP(response, newAdminRequest(http.MethodPost, "/api/session", bytes.NewBufferString(loginBody)))
	if response.Code != http.StatusOK || !response.Result().Cookies()[0].Secure || !response.Result().Cookies()[0].HttpOnly || response.Result().Cookies()[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("HTTPS login cookie = %d %v", response.Code, response.Result().Cookies())
	}
	store.session.ExpiresAt = time.Now().Add(-time.Second)
	expired := newAdminRequest(http.MethodGet, "/api/session", nil)
	expired.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	response = httptest.NewRecorder()
	strict.Mux().ServeHTTP(response, expired)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expired session = %d", response.Code)
	}
	store.session.ExpiresAt = time.Now().Add(time.Hour)
	logout := newAdminRequest(http.MethodDelete, "/api/session", nil)
	logout.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	logout.Header.Set("X-Admin-CSRF", store.session.CSRFToken)
	response = httptest.NewRecorder()
	strict.Mux().ServeHTTP(response, logout)
	if response.Code != http.StatusNoContent || !store.sessionDeleted {
		t.Fatalf("logout = %d deleted=%v", response.Code, store.sessionDeleted)
	}
	if store.audits[len(store.audits)-1].Action != "admin.logout" {
		t.Fatalf("logout audit = %#v", store.audits)
	}
	revoked := newAdminRequest(http.MethodGet, "/api/session", nil)
	revoked.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	response = httptest.NewRecorder()
	strict.Mux().ServeHTTP(response, revoked)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session = %d", response.Code)
	}
}

func TestSensitiveReadAuditFailureClosesAccess(t *testing.T) {
	handler, store := newMemoryHandler(t, "support", true)
	store.auditError = errors.New("audit unavailable")
	request := newAdminRequest(http.MethodGet, "/api/users/2", nil)
	request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	response := httptest.NewRecorder()
	handler.Mux().ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("sensitive read = %d", response.Code)
	}
}

func TestLogoutAuditFailureKeepsSession(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	store.auditError = errors.New("audit unavailable")
	request := newAdminRequest(http.MethodDelete, "/api/session", nil)
	request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	request.Header.Set("X-Admin-CSRF", "csrf-token")
	response := httptest.NewRecorder()
	handler.Mux().ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || store.sessionDeleted {
		t.Fatalf("logout audit failure = %d revoked=%v", response.Code, store.sessionDeleted)
	}
}

func TestTrustedProxyHTTPSSetsSecureCookie(t *testing.T) {
	_, store := newMemoryHandler(t, "owner", true)
	strict := NewHandler(store, 30*time.Minute, true, false)
	resolver, err := requestinfo.New("172.30.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://admin.example.test/api/session", bytes.NewBufferString(`{"email":"owner@example.test","password":"administrator-password"}`))
	request.RemoteAddr = "172.30.0.2:12345"
	request.Header.Set("X-Forwarded-Proto", "https")
	response := httptest.NewRecorder()
	resolver.Middleware(strict.Mux()).ServeHTTP(response, request)
	if response.Code != http.StatusOK || len(response.Result().Cookies()) != 1 || !response.Result().Cookies()[0].Secure {
		t.Fatalf("trusted proxy HTTPS = %d cookies=%v", response.Code, response.Result().Cookies())
	}
}
