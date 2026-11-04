package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"app/internal/accountcleanup"
	appauth "app/internal/auth"
)

func newAdminRequest(method, target string, body io.Reader) *http.Request {
	return httptest.NewRequest(method, "https://localhost"+target, body)
}

type memoryStore struct {
	administrator   Administrator
	session         Session
	page            UserPage
	preview         DeletionPreview
	deleted         bool
	audits          []AuditEvent
	announcements   []Announcement
	policy          accountcleanup.Policy
	whitelist       []accountcleanup.WhitelistEntry
	overview        Overview
	jobs            JobPage
	lastAuditFilter AuditFilter
	auditError      error
	sessionCreated  bool
	sessionDeleted  bool
}

func (m *memoryStore) Overview(context.Context) (Overview, error) { return m.overview, nil }
func (m *memoryStore) Jobs(context.Context, int, int, string) (JobPage, error) {
	return m.jobs, nil
}
func (m *memoryStore) AuditEvents(_ context.Context, filter AuditFilter) (AuditPage, error) {
	m.lastAuditFilter = filter
	return AuditPage{Events: m.audits, Page: filter.Page, PageSize: filter.PageSize, Total: int64(len(m.audits)), TotalPages: 1}, nil
}

func (m *memoryStore) AccountPolicy(context.Context) (accountcleanup.Policy, error) {
	return m.policy, nil
}
func (m *memoryStore) UpdateAccountPolicy(_ context.Context, actor Administrator, value accountcleanup.Policy, _ string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	m.policy = value
	return nil
}
func (m *memoryStore) Whitelist(context.Context) ([]accountcleanup.WhitelistEntry, error) {
	return m.whitelist, nil
}
func (m *memoryStore) AddWhitelist(_ context.Context, actor Administrator, id int64, reason, _ string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	m.whitelist = append(m.whitelist, accountcleanup.WhitelistEntry{UserID: id, Reason: reason})
	return nil
}
func (m *memoryStore) RemoveWhitelist(_ context.Context, actor Administrator, id int64, _ string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	for i, v := range m.whitelist {
		if v.UserID == id {
			m.whitelist = append(m.whitelist[:i], m.whitelist[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}
func (m *memoryStore) AccountCleanupPreview(context.Context) (accountcleanup.Report, error) {
	return accountcleanup.Report{Enabled: m.policy.Enabled, InactivityDays: m.policy.InactivityDays}, nil
}

func (m *memoryStore) AdministratorByEmail(_ context.Context, email string) (Administrator, error) {
	if email != m.administrator.Email {
		return Administrator{}, ErrNotFound
	}
	return m.administrator, nil
}
func (m *memoryStore) CreateSessionWithAudit(_ context.Context, _ int64, _ string, csrf string, expires time.Time, event AuditEvent) error {
	if m.auditError != nil {
		return m.auditError
	}
	m.session = Session{Administrator: m.administrator, CSRFToken: csrf, ExpiresAt: expires}
	m.sessionCreated = true
	m.audits = append(m.audits, event)
	return nil
}
func (m *memoryStore) SessionByToken(context.Context, string) (Session, error) {
	if m.sessionDeleted {
		return Session{}, ErrNotFound
	}
	return m.session, nil
}
func (m *memoryStore) DeleteSessionWithAudit(_ context.Context, _ string, event AuditEvent) error {
	if m.auditError != nil {
		return m.auditError
	}
	m.sessionDeleted = true
	m.audits = append(m.audits, event)
	return nil
}
func (m *memoryStore) Users(context.Context, string, int, int, string, string) (UserPage, error) {
	return m.page, nil
}
func (m *memoryStore) UserDetail(_ context.Context, id int64) (UserDetail, error) {
	if id != m.preview.User.ID {
		return UserDetail{}, ErrNotFound
	}
	return UserDetail{User: m.preview.User, TimerMode: "idle"}, nil
}
func (m *memoryStore) DeletionPreview(context.Context, int64) (DeletionPreview, error) {
	return m.preview, nil
}
func (m *memoryStore) ScheduleUserDeletion(_ context.Context, actor Administrator, id int64, username, reason, requestID string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	if username != m.preview.User.Username {
		return ErrConfirmation
	}
	if reason == "" {
		return ErrConfirmation
	}
	m.deleted = true
	m.audits = append(m.audits, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "user.deletion_requested", TargetType: "user", TargetID: &id, TargetLabel: username, Result: "success", Reason: reason, RequestID: requestID})
	return nil
}
func (m *memoryStore) SuspendUser(_ context.Context, actor Administrator, id int64, reason, requestID string) error {
	if !Can(actor.Role, CapUsersSuspend) {
		return ErrForbidden
	}
	if reason == "" {
		return ErrConfirmation
	}
	m.preview.User.ModerationStatus = "suspended"
	m.audits = append(m.audits, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "user.suspend", TargetType: "user", TargetID: &id, Result: "success", Reason: reason, RequestID: requestID})
	return nil
}
func (m *memoryStore) RestoreUser(_ context.Context, actor Administrator, id int64, reason, requestID string) error {
	if !Can(actor.Role, CapUsersRestore) {
		return ErrForbidden
	}
	if reason == "" {
		return ErrConfirmation
	}
	m.preview.User.ModerationStatus = "active"
	m.audits = append(m.audits, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "user.restore", TargetType: "user", TargetID: &id, Result: "success", Reason: reason, RequestID: requestID})
	return nil
}
func (m *memoryStore) SetSelfDeletionPermission(_ context.Context, actor Administrator, id int64, allowed bool, reason, requestID string) error {
	if !Can(actor.Role, CapSelfDeletionManage) {
		return ErrForbidden
	}
	if id != m.preview.User.ID {
		return ErrNotFound
	}
	if m.preview.User.CanSelfDelete == allowed {
		return ErrStatusConflict
	}
	m.preview.User.CanSelfDelete = allowed
	action := "user.self_deletion_revoked"
	if allowed {
		action = "user.self_deletion_granted"
	}
	m.audits = append(m.audits, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email,
		Action: action, TargetType: "user", TargetID: &id,
		TargetLabel: m.preview.User.Username, Result: "success", Reason: reason, RequestID: requestID})
	return nil
}
func (m *memoryStore) RecordAudit(_ context.Context, event AuditEvent) error {
	if m.auditError != nil {
		return m.auditError
	}
	m.audits = append(m.audits, event)
	return nil
}
func (m *memoryStore) Announcements(context.Context) ([]Announcement, error) {
	return m.announcements, nil
}
func (m *memoryStore) CreateAnnouncement(_ context.Context, actor Administrator, input AnnouncementInput, _ string) (Announcement, error) {
	if !actor.CanManageAnnouncements() {
		return Announcement{}, ErrForbidden
	}
	value := Announcement{ID: int64(len(m.announcements) + 1), Body: input.Body, Audience: "all", Status: input.Status, PublishAt: input.PublishAt, ExpiresAt: input.ExpiresAt, CreatedAt: time.Now().UTC()}
	m.announcements = append(m.announcements, value)
	return value, nil
}
func (m *memoryStore) CancelAnnouncement(_ context.Context, actor Administrator, id int64, _ string) error {
	if !actor.CanManageAnnouncements() {
		return ErrForbidden
	}
	for index := range m.announcements {
		if m.announcements[index].ID == id {
			m.announcements[index].Status = "cancelled"
			return nil
		}
	}
	return ErrNotFound
}
func (m *memoryStore) PublishAnnouncement(_ context.Context, actor Administrator, id int64, _ string) error {
	if !actor.CanManageAnnouncements() {
		return ErrForbidden
	}
	for index := range m.announcements {
		if m.announcements[index].ID == id && m.announcements[index].Status == "draft" {
			m.announcements[index].Status = "published"
			return nil
		}
	}
	return ErrNotFound
}

func newMemoryHandler(t *testing.T, role string, deletionEnabled bool) (*Handler, *memoryStore) {
	t.Helper()
	hash, err := appauth.HashPassword("administrator-password")
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{
		administrator: Administrator{ID: 9, Email: "owner@example.test", Role: role, PasswordHash: hash},
		page:          UserPage{Users: []UserSummary{{ID: 2, Username: "Person", Email: "person@example.test", Status: "active"}}, Page: 1, PageSize: 20, TotalUsers: 1, TotalPages: 1},
		preview:       DeletionPreview{User: UserSummary{ID: 2, Username: "Person", Email: "person@example.test"}, SessionCount: 3, Permanent: true},
	}
	store.session = Session{Administrator: store.administrator, CSRFToken: "csrf-token", ExpiresAt: time.Now().Add(time.Hour)}
	handler := NewHandler(store, 30*time.Minute, deletionEnabled, false)
	handler.AllowInsecureLocalHTTP()
	return handler, store
}

func TestSelfDeletionPermissionManagement(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", false)
	request := func(body string, csrf bool) *httptest.ResponseRecorder {
		r := newAdminRequest(http.MethodPut, "/api/users/2/self-deletion", bytes.NewBufferString(body))
		r.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		if csrf {
			r.Header.Set("X-Admin-CSRF", "csrf-token")
		}
		response := httptest.NewRecorder()
		handler.Mux().ServeHTTP(response, r)
		return response
	}
	if got := request(`{"allowed":true,"reason":"User requested access"}`, false); got.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF status=%d", got.Code)
	}
	for _, body := range []string{`{"reason":"User requested access"}`, `{"allowed":true,"reason":"short"}`, `{"allowed":"true","reason":"User requested access"}`} {
		if got := request(body, true); got.Code != http.StatusBadRequest {
			t.Fatalf("invalid body=%s status=%d", body, got.Code)
		}
	}
	if got := request(`{"allowed":true,"reason":"User requested access"}`, true); got.Code != http.StatusOK || !store.preview.User.CanSelfDelete {
		t.Fatalf("grant status=%d body=%s", got.Code, got.Body.String())
	}
	if got := request(`{"allowed":true,"reason":"User requested access"}`, true); got.Code != http.StatusConflict {
		t.Fatalf("duplicate grant status=%d", got.Code)
	}
	if got := request(`{"allowed":false,"reason":"Access no longer needed"}`, true); got.Code != http.StatusOK || store.preview.User.CanSelfDelete {
		t.Fatalf("revoke status=%d body=%s", got.Code, got.Body.String())
	}
	if len(store.audits) != 3 || store.audits[0].Action != "admin.access_denied" || store.audits[1].Action != "user.self_deletion_granted" || store.audits[2].Action != "user.self_deletion_revoked" {
		t.Fatalf("permission audits=%#v", store.audits)
	}
}

func TestAdminServingBoundary(t *testing.T) {
	handler, _ := newMemoryHandler(t, "owner", true)
	mux := handler.Mux()

	login := httptest.NewRecorder()
	mux.ServeHTTP(login, newAdminRequest(http.MethodGet, "/login", nil))
	if login.Code != http.StatusOK || !bytes.Contains(login.Body.Bytes(), []byte("Private operations surface")) || !bytes.Contains(login.Body.Bytes(), []byte("HabitReserve")) {
		t.Fatalf("login page status/body = %d/%q", login.Code, login.Body.String())
	}
	if !bytes.Contains(login.Body.Bytes(), []byte(`id="loginForm" method="post" action="/api/session"`)) {
		t.Fatal("login form must not submit credentials in a URL when JavaScript is unavailable")
	}

	dashboard := httptest.NewRecorder()
	mux.ServeHTTP(dashboard, newAdminRequest(http.MethodGet, "/overview", nil))
	if dashboard.Code != http.StatusSeeOther || dashboard.Header().Get("Location") != "/login" {
		t.Fatalf("unauthenticated dashboard = %d, %q", dashboard.Code, dashboard.Header().Get("Location"))
	}

	for _, path := range []string{
		"/admin-static/css/admin.css",
		"/admin-static/css/alpine-admin.css",
		"/admin-static/js/alpine-admin.js",
		"/admin-static/js/vendor/alpine-csp-3.17.4.js",
		"/admin-static/js/dashboard.js",
	} {
		allowed := httptest.NewRecorder()
		mux.ServeHTTP(allowed, newAdminRequest(http.MethodGet, path, nil))
		if allowed.Code != http.StatusOK {
			t.Errorf("allowed asset %s = %d", path, allowed.Code)
		}
	}
	icon := httptest.NewRecorder()
	mux.ServeHTTP(icon, newAdminRequest(http.MethodGet, "/admin-static/icons/habitreserve.svg", nil))
	if icon.Code != http.StatusOK {
		t.Fatalf("HabitReserve icon = %d", icon.Code)
	}
	blocked := httptest.NewRecorder()
	mux.ServeHTTP(blocked, newAdminRequest(http.MethodGet, "/admin-static/pages/dashboard.html", nil))
	if blocked.Code != http.StatusNotFound {
		t.Fatalf("unlisted asset = %d", blocked.Code)
	}
}

func TestAdminLoginAndDeletionRequiresCSRFAndReauthentication(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	mux := handler.Mux()
	body, _ := json.Marshal(map[string]string{"email": store.administrator.Email, "password": "administrator-password"})
	login := httptest.NewRecorder()
	mux.ServeHTTP(login, newAdminRequest(http.MethodPost, "/api/session", bytes.NewReader(body)))
	if login.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", login.Code, login.Body.String())
	}
	if len(login.Result().Cookies()) != 1 || !login.Result().Cookies()[0].HttpOnly {
		t.Fatal("admin session cookie is missing or not HTTP-only")
	}
	var loginData struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &loginData); err != nil {
		t.Fatal(err)
	}

	deleteBody, _ := json.Marshal(map[string]string{"username": "Person", "reason": "Requested by account owner", "password": "administrator-password"})
	withoutCSRF := newAdminRequest(http.MethodDelete, "/api/users/2", bytes.NewReader(deleteBody))
	withoutCSRF.AddCookie(login.Result().Cookies()[0])
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, withoutCSRF)
	if response.Code != http.StatusForbidden {
		t.Fatalf("delete without CSRF = %d", response.Code)
	}
	if store.audits[len(store.audits)-1].Action != "admin.access_denied" {
		t.Fatalf("missing CSRF denial audit: %#v", store.audits)
	}

	request := newAdminRequest(http.MethodDelete, "/api/users/2", bytes.NewReader(deleteBody))
	request.AddCookie(login.Result().Cookies()[0])
	request.Header.Set("X-Admin-CSRF", loginData.CSRF)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted || !store.deleted {
		t.Fatalf("delete = %d, deleted=%v: %s", response.Code, store.deleted, response.Body.String())
	}
	if store.audits[len(store.audits)-2].Action != "admin.reauthentication" || store.audits[len(store.audits)-2].Result != "success" || store.audits[len(store.audits)-1].Action != "user.deletion_requested" {
		t.Fatalf("missing re-authentication audit: %#v", store.audits)
	}
}

func TestAdminLoginLimitUsesIPWithoutSourcePort(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	mux := handler.Mux()
	for attempt := 0; attempt < 6; attempt++ {
		request := newAdminRequest(http.MethodPost, "/api/session", bytes.NewBufferString(`{"email":"missing@example.test","password":"wrong password"}`))
		request.RemoteAddr = "192.0.2.25:" + strconv.Itoa(20_000+attempt)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if attempt < 5 && response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d, want 401", attempt+1, response.Code)
		}
		if attempt == 5 && (response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "") {
			t.Fatalf("limited attempt status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
		}
	}
	if len(store.audits) != 6 || store.audits[5].Reason != "rate limited" {
		t.Fatalf("login failure audits = %#v", store.audits)
	}
}

func TestDeletionIsPermissionAndDeploymentGated(t *testing.T) {
	for _, test := range []struct {
		role    string
		enabled bool
		want    int
	}{{"support", true, http.StatusForbidden}, {"owner", false, http.StatusServiceUnavailable}} {
		handler, store := newMemoryHandler(t, test.role, test.enabled)
		request := newAdminRequest(http.MethodDelete, "/api/users/2", bytes.NewBufferString(`{"username":"Person","reason":"A valid reason","password":"administrator-password"}`))
		request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		request.Header.Set("X-Admin-CSRF", "csrf-token")
		response := httptest.NewRecorder()
		handler.Mux().ServeHTTP(response, request)
		if response.Code != test.want || store.deleted {
			t.Fatalf("role=%s enabled=%v: status=%d deleted=%v", test.role, test.enabled, response.Code, store.deleted)
		}
	}
}

func TestSuspendAndRestoreRequireRoleCSRFAndReason(t *testing.T) {
	handler, store := newMemoryHandler(t, "moderator", true)
	mux := handler.Mux()
	request := newAdminRequest(http.MethodPost, "/api/users/2/suspend", bytes.NewBufferString(`{"reason":"Account review"}`))
	request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || store.preview.User.ModerationStatus == "suspended" {
		t.Fatalf("missing CSRF status=%d", response.Code)
	}
	request = newAdminRequest(http.MethodPost, "/api/users/2/suspend", bytes.NewBufferString(`{"reason":"short"}`))
	request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	request.Header.Set("X-Admin-CSRF", "csrf-token")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("short reason status=%d", response.Code)
	}
	for _, action := range []string{"suspend", "restore"} {
		request = newAdminRequest(http.MethodPost, "/api/users/2/"+action, bytes.NewBufferString(`{"reason":"Account review"}`))
		request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		request.Header.Set("X-Admin-CSRF", "csrf-token")
		response = httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK || store.audits[len(store.audits)-1].Action != "user."+action {
			t.Fatalf("%s status=%d audit=%#v", action, response.Code, store.audits)
		}
	}
	if store.preview.User.ModerationStatus != "active" {
		t.Fatal("account was not restored")
	}
}

func TestCleanupPolicyReportsDeploymentInterlock(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", false)
	store.policy = accountcleanup.Policy{Enabled: true, InactivityDays: 30}
	handler.cleanupExecutionEnabled = true
	request := newAdminRequest(http.MethodGet, "/api/account-cleanup/policy", nil)
	request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	response := httptest.NewRecorder()
	handler.Mux().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("policy status=%d body=%s", response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["enabled"] != true || body["execution_enabled"] != true {
		t.Fatalf("policy response did not expose both gates: %#v", body)
	}
}

func TestAnnouncementPublishingRequiresPermissionCSRFAndConfirmation(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	request := func(body string, csrf bool) *httptest.ResponseRecorder {
		req := newAdminRequest(http.MethodPost, "/api/announcements", bytes.NewBufferString(body))
		req.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		if csrf {
			req.Header.Set("X-Admin-CSRF", "csrf-token")
		}
		response := httptest.NewRecorder()
		handler.Mux().ServeHTTP(response, req)
		return response
	}
	if response := request(`{"body":"Important update","status":"published","confirmation":"PUBLISH TO ALL"}`, false); response.Code != http.StatusForbidden {
		t.Fatalf("publish without CSRF=%d", response.Code)
	}
	if response := request(`{"body":"Important update","status":"published","confirmation":"wrong"}`, true); response.Code != http.StatusBadRequest {
		t.Fatalf("publish without confirmation=%d", response.Code)
	}
	if response := request(`{"body":"Important update","status":"published","confirmation":"PUBLISH TO ALL"}`, true); response.Code != http.StatusCreated || len(store.announcements) != 1 {
		t.Fatalf("publish=%d body=%s", response.Code, response.Body.String())
	}

	support, _ := newMemoryHandler(t, "support", true)
	req := newAdminRequest(http.MethodPost, "/api/announcements", bytes.NewBufferString(`{"body":"No","status":"draft"}`))
	req.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
	req.Header.Set("X-Admin-CSRF", "csrf-token")
	response := httptest.NewRecorder()
	support.Mux().ServeHTTP(response, req)
	if response.Code != http.StatusForbidden {
		t.Fatalf("support publish=%d", response.Code)
	}
}

func TestAdminOperationalReadEndpoints(t *testing.T) {
	handler, store := newMemoryHandler(t, "support", false)
	store.overview = Overview{TotalUsers: 1, ActiveUsers: 1, InactivityDays: 30, RefreshedAt: time.Now().UTC()}
	store.jobs = JobPage{Jobs: []JobSummary{{ID: 7, JobType: "account_cleanup", State: "failed"}}, Page: 1, PageSize: 20, Total: 1, TotalPages: 1}
	store.audits = []AuditEvent{{ID: 3, ActorLabel: "owner@example.test", Action: "admin.login", Result: "success", RequestID: "request-3"}}
	mux := handler.Mux()
	request := func(path string, authenticated bool) *httptest.ResponseRecorder {
		req := newAdminRequest(http.MethodGet, path, nil)
		if authenticated {
			req.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	if got := request("/api/overview", false); got.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated overview = %d", got.Code)
	}
	if got := request("/api/overview", true); got.Code != http.StatusOK || !bytes.Contains(got.Body.Bytes(), []byte(`"total_users":1`)) {
		t.Fatalf("overview = %d: %s", got.Code, got.Body.String())
	}
	if got := request("/api/users/2", true); got.Code != http.StatusOK || bytes.Contains(got.Body.Bytes(), []byte("password_hash")) {
		t.Fatalf("user detail = %d: %s", got.Code, got.Body.String())
	}
	if got := request("/api/users/999", true); got.Code != http.StatusNotFound {
		t.Fatalf("missing user detail = %d", got.Code)
	}
	if got := request("/api/jobs?state=failed", true); got.Code != http.StatusOK || !bytes.Contains(got.Body.Bytes(), []byte(`"job_type":"account_cleanup"`)) {
		t.Fatalf("jobs = %d: %s", got.Code, got.Body.String())
	}
	if got := request("/api/jobs?state=other", true); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid job state = %d", got.Code)
	}
	if got := request("/api/audit?result=other", true); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid audit result = %d", got.Code)
	}
	if got := request("/api/audit?from=tomorrow", true); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid audit date = %d", got.Code)
	}
	if got := request("/api/audit?from=2026-10-01&to=2026-10-07&page=2&page_size=150", true); got.Code != http.StatusOK {
		t.Fatalf("audit page = %d: %s", got.Code, got.Body.String())
	}
	if store.lastAuditFilter.Page != 2 || store.lastAuditFilter.PageSize != 100 ||
		store.lastAuditFilter.From == nil || store.lastAuditFilter.To == nil ||
		store.lastAuditFilter.To.Format("2006-01-02") != "2026-10-08" {
		t.Fatalf("audit filter = %#v", store.lastAuditFilter)
	}
}
