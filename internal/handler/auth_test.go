package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"app/internal/auth"
	"app/internal/handler"
	"app/internal/user"
)

type memoryUsers struct {
	nextID   int64
	byID     map[int64]user.User
	profiles map[int64]user.Profile
}

func newMemoryUsers() *memoryUsers {
	return &memoryUsers{nextID: 1, byID: make(map[int64]user.User), profiles: make(map[int64]user.Profile)}
}

func (m *memoryUsers) Create(_ context.Context, email, passwordHash string) (user.User, error) {
	for _, existing := range m.byID {
		if existing.Email == email {
			return user.User{}, user.ErrEmailExists
		}
	}
	created := user.User{ID: m.nextID, Email: email, PasswordHash: passwordHash, CreatedAt: time.Unix(1_000, 0).UTC()}
	m.byID[created.ID] = created
	m.profiles[created.ID] = user.Profile{
		UserID: created.ID, DisplayName: "Person", AccentColor: "#a0c3ec",
		BannerPreset: "midnight", Visibility: user.VisibilityPublic, JoinedAt: created.CreatedAt, UpdatedAt: created.CreatedAt,
	}
	m.nextID++
	return created, nil
}

func (m *memoryUsers) ProfileByID(_ context.Context, id int64) (user.Profile, error) {
	profile, ok := m.profiles[id]
	if !ok {
		return user.Profile{}, user.ErrNotFound
	}
	return profile, nil
}

func (m *memoryUsers) UpdateSettings(_ context.Context, id int64, update user.SettingsUpdate) (user.Profile, error) {
	profile, ok := m.profiles[id]
	if !ok {
		return user.Profile{}, user.ErrNotFound
	}
	profile.DisplayName = update.DisplayName
	profile.Bio = update.Bio
	profile.CountryCode = update.CountryCode
	profile.AccentColor = update.AccentColor
	profile.BannerPreset = update.BannerPreset
	profile.Visibility = update.Visibility
	m.profiles[id] = profile
	return profile, nil
}

func (m *memoryUsers) ByEmail(_ context.Context, email string) (user.User, error) {
	for _, existing := range m.byID {
		if existing.Email == email {
			return existing, nil
		}
	}
	return user.User{}, user.ErrNotFound
}

func (m *memoryUsers) ByID(_ context.Context, id int64) (user.User, error) {
	found, ok := m.byID[id]
	if !ok {
		return user.User{}, user.ErrNotFound
	}
	return found, nil
}

func authMux() *http.ServeMux {
	users := newMemoryUsers()
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	return handler.NewMux(handler.NewAuthHandler(users, tokens))
}

func requestJSON(t *testing.T, mux http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	return response
}

func TestRegisterLoginAndMe(t *testing.T) {
	mux := authMux()
	registration := map[string]string{
		"email": "Person@Example.com", "password": "correct horse", "password_confirmation": "correct horse",
	}
	response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if bytes.Contains(response.Body.Bytes(), []byte("password_hash")) || bytes.Contains(response.Body.Bytes(), []byte("correct horse")) {
		t.Fatalf("register response exposed password data: %s", response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "person@example.com", "password": "correct horse",
	}, "")
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("login did not set a protected session cookie: %+v", cookies)
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil || login.Token == "" {
		t.Fatalf("login token missing: %s", response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("me status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("person@example.com")) {
		t.Fatalf("me response missing user: %s", response.Body.String())
	}

	cookieRequest := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	cookieRequest.AddCookie(cookies[0])
	cookieResponse := httptest.NewRecorder()
	mux.ServeHTTP(cookieResponse, cookieRequest)
	if cookieResponse.Code != http.StatusOK {
		t.Fatalf("cookie-authenticated me status = %d, want 200", cookieResponse.Code)
	}
}

func TestRegisterValidationAndDuplicateEmail(t *testing.T) {
	mux := authMux()
	tests := []struct {
		name string
		body map[string]string
	}{
		{"invalid email", map[string]string{"email": "not-an-email", "password": "long-enough", "password_confirmation": "long-enough"}},
		{"short password", map[string]string{"email": "a@example.com", "password": "short", "password_confirmation": "short"}},
		{"mismatch", map[string]string{"email": "a@example.com", "password": "long-enough", "password_confirmation": "different-one"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := requestJSON(t, mux, http.MethodPost, "/api/register", test.body, "")
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", response.Code, response.Body.String())
			}
		})
	}

	valid := map[string]string{"email": "duplicate@example.com", "password": "long-enough", "password_confirmation": "long-enough"}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", valid, ""); response.Code != http.StatusCreated {
		t.Fatalf("first register status = %d, want 201", response.Code)
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", valid, ""); response.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409; body=%s", response.Code, response.Body.String())
	}
}

func TestLoginAndMeRejectBadAuthentication(t *testing.T) {
	mux := authMux()
	valid := map[string]string{"email": "person@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	requestJSON(t, mux, http.MethodPost, "/api/register", valid, "")

	response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "person@example.com", "password": "wrong password",
	}, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-password status = %d, want 401", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing-token status = %d, want 401", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("error content type = %q, want application/json", got)
	}
}

func TestProfileSettingsAndPrivacy(t *testing.T) {
	mux := authMux()
	valid := map[string]string{"email": "person@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	requestJSON(t, mux, http.MethodPost, "/api/register", valid, "")
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "person@example.com", "password": "correct horse",
	}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}

	update := map[string]string{
		"display_name": "Clocksmith", "bio": "Making time visible.", "country_code": "US",
		"accent_color": "#ff7a17", "visibility": "private",
		"banner_preset": "sunset",
	}
	invalidUpdate := make(map[string]string, len(update))
	for key, value := range update {
		invalidUpdate[key] = value
	}
	invalidUpdate["banner_preset"] = "unknown"
	if response := requestJSON(t, mux, http.MethodPatch, "/api/me/settings", invalidUpdate, login.Token); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid banner status = %d, want 400", response.Code)
	}
	response := requestJSON(t, mux, http.MethodPatch, "/api/me/settings", update, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("settings status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/profiles/1", nil, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("private guest profile status = %d, want 403", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/profiles/1", nil, login.Token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("Clocksmith")) {
		t.Fatalf("owner profile status = %d; body=%s", response.Code, response.Body.String())
	}
}

var _ user.Store = (*memoryUsers)(nil)
