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
	nextID int64
	byID   map[int64]user.User
}

func newMemoryUsers() *memoryUsers {
	return &memoryUsers{nextID: 1, byID: make(map[int64]user.User)}
}

func (m *memoryUsers) Create(_ context.Context, email, passwordHash string) (user.User, error) {
	for _, existing := range m.byID {
		if existing.Email == email {
			return user.User{}, user.ErrEmailExists
		}
	}
	created := user.User{ID: m.nextID, Email: email, PasswordHash: passwordHash, CreatedAt: time.Unix(1_000, 0).UTC()}
	m.byID[created.ID] = created
	m.nextID++
	return created, nil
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
	response := requestJSON(t, mux, http.MethodPost, "/register", registration, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if bytes.Contains(response.Body.Bytes(), []byte("password_hash")) || bytes.Contains(response.Body.Bytes(), []byte("correct horse")) {
		t.Fatalf("register response exposed password data: %s", response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodPost, "/login", map[string]string{
		"email": "person@example.com", "password": "correct horse",
	}, "")
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil || login.Token == "" {
		t.Fatalf("login token missing: %s", response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodGet, "/me", nil, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("me status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("person@example.com")) {
		t.Fatalf("me response missing user: %s", response.Body.String())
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
			response := requestJSON(t, mux, http.MethodPost, "/register", test.body, "")
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", response.Code, response.Body.String())
			}
		})
	}

	valid := map[string]string{"email": "duplicate@example.com", "password": "long-enough", "password_confirmation": "long-enough"}
	if response := requestJSON(t, mux, http.MethodPost, "/register", valid, ""); response.Code != http.StatusCreated {
		t.Fatalf("first register status = %d, want 201", response.Code)
	}
	if response := requestJSON(t, mux, http.MethodPost, "/register", valid, ""); response.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409; body=%s", response.Code, response.Body.String())
	}
}

func TestLoginAndMeRejectBadAuthentication(t *testing.T) {
	mux := authMux()
	valid := map[string]string{"email": "person@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	requestJSON(t, mux, http.MethodPost, "/register", valid, "")

	response := requestJSON(t, mux, http.MethodPost, "/login", map[string]string{
		"email": "person@example.com", "password": "wrong password",
	}, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-password status = %d, want 401", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/me", nil, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing-token status = %d, want 401", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("error content type = %q, want application/json", got)
	}
}

var _ user.Store = (*memoryUsers)(nil)
