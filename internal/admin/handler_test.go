package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appauth "app/internal/auth"
)

type memoryStore struct {
	administrator Administrator
	session       Session
	page          UserPage
	preview       DeletionPreview
	deleted       bool
	audits        []AuditEvent
}

func (m *memoryStore) BootstrapAdmin(context.Context, string, string) error { return nil }
func (m *memoryStore) AdministratorByEmail(_ context.Context, email string) (Administrator, error) {
	if email != m.administrator.Email {
		return Administrator{}, ErrNotFound
	}
	return m.administrator, nil
}
func (m *memoryStore) CreateSession(_ context.Context, _ int64, _ string, csrf string, expires time.Time) error {
	m.session = Session{Administrator: m.administrator, CSRFToken: csrf, ExpiresAt: expires}
	return nil
}
func (m *memoryStore) SessionByToken(context.Context, string) (Session, error)   { return m.session, nil }
func (m *memoryStore) DeleteSession(context.Context, string) error               { return nil }
func (m *memoryStore) Users(context.Context, string, int, int) (UserPage, error) { return m.page, nil }
func (m *memoryStore) DeletionPreview(context.Context, int64) (DeletionPreview, error) {
	return m.preview, nil
}
func (m *memoryStore) DeleteUser(_ context.Context, actor Administrator, _ int64, username, reason, _ string) error {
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
	return nil
}
func (m *memoryStore) RecordAudit(_ context.Context, event AuditEvent) error {
	m.audits = append(m.audits, event)
	return nil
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
	return NewHandler(store, 30*time.Minute, deletionEnabled), store
}

func TestAdminServingBoundary(t *testing.T) {
	handler, _ := newMemoryHandler(t, "owner", true)
	mux := handler.Mux()

	login := httptest.NewRecorder()
	mux.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/login", nil))
	if login.Code != http.StatusOK || !bytes.Contains(login.Body.Bytes(), []byte("Private operations surface")) {
		t.Fatalf("login page status/body = %d/%q", login.Code, login.Body.String())
	}

	dashboard := httptest.NewRecorder()
	mux.ServeHTTP(dashboard, httptest.NewRequest(http.MethodGet, "/overview", nil))
	if dashboard.Code != http.StatusSeeOther || dashboard.Header().Get("Location") != "/login" {
		t.Fatalf("unauthenticated dashboard = %d, %q", dashboard.Code, dashboard.Header().Get("Location"))
	}

	allowed := httptest.NewRecorder()
	mux.ServeHTTP(allowed, httptest.NewRequest(http.MethodGet, "/admin-static/css/admin.css", nil))
	if allowed.Code != http.StatusOK {
		t.Fatalf("allowed asset = %d", allowed.Code)
	}
	blocked := httptest.NewRecorder()
	mux.ServeHTTP(blocked, httptest.NewRequest(http.MethodGet, "/admin-static/pages/dashboard.html", nil))
	if blocked.Code != http.StatusNotFound {
		t.Fatalf("unlisted asset = %d", blocked.Code)
	}
}

func TestAdminLoginAndDeletionRequiresCSRFAndReauthentication(t *testing.T) {
	handler, store := newMemoryHandler(t, "owner", true)
	mux := handler.Mux()
	body, _ := json.Marshal(map[string]string{"email": store.administrator.Email, "password": "administrator-password"})
	login := httptest.NewRecorder()
	mux.ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/api/session", bytes.NewReader(body)))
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
	withoutCSRF := httptest.NewRequest(http.MethodDelete, "/api/users/2", bytes.NewReader(deleteBody))
	withoutCSRF.AddCookie(login.Result().Cookies()[0])
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, withoutCSRF)
	if response.Code != http.StatusForbidden {
		t.Fatalf("delete without CSRF = %d", response.Code)
	}

	request := httptest.NewRequest(http.MethodDelete, "/api/users/2", bytes.NewReader(deleteBody))
	request.AddCookie(login.Result().Cookies()[0])
	request.Header.Set("X-Admin-CSRF", loginData.CSRF)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !store.deleted {
		t.Fatalf("delete = %d, deleted=%v: %s", response.Code, store.deleted, response.Body.String())
	}
}

func TestDeletionIsPermissionAndDeploymentGated(t *testing.T) {
	for _, test := range []struct {
		role    string
		enabled bool
		want    int
	}{{"support", true, http.StatusForbidden}, {"owner", false, http.StatusServiceUnavailable}} {
		handler, store := newMemoryHandler(t, test.role, test.enabled)
		request := httptest.NewRequest(http.MethodDelete, "/api/users/2", bytes.NewBufferString(`{"username":"Person","reason":"A valid reason","password":"administrator-password"}`))
		request.AddCookie(&http.Cookie{Name: adminCookieName, Value: "session"})
		request.Header.Set("X-Admin-CSRF", "csrf-token")
		response := httptest.NewRecorder()
		handler.Mux().ServeHTTP(response, request)
		if response.Code != test.want || store.deleted {
			t.Fatalf("role=%s enabled=%v: status=%d deleted=%v", test.role, test.enabled, response.Code, store.deleted)
		}
	}
}
