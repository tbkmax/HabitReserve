package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/internal/accountcleanup"
	"app/internal/auth"
	"app/internal/handler"
)

type registrationPolicyStore struct {
	*memoryUsers
	policy accountcleanup.Policy
	err    error
}

func (s *registrationPolicyStore) AccountCleanupPolicy(context.Context) (accountcleanup.Policy, error) {
	return s.policy, s.err
}

func TestRegistrationPageUsesCurrentAdminPolicy(t *testing.T) {
	store := &registrationPolicyStore{memoryUsers: newMemoryUsers(), policy: accountcleanup.Policy{Enabled: true, InactivityDays: 30}}
	authHandler := handler.NewAuthHandler(store, auth.NewTokenManager("unit-test-secret", time.Hour))
	mux := handler.NewMux(authHandler)
	icon := httptest.NewRecorder()
	mux.ServeHTTP(icon, httptest.NewRequest(http.MethodGet, "/static/icons/habitreserve.svg", nil))
	if icon.Code != http.StatusOK || !strings.HasPrefix(icon.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("favicon asset status=%d content-type=%q", icon.Code, icon.Header().Get("Content-Type"))
	}
	page := func() string {
		t.Helper()
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/register", nil))
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store, max-age=0" {
			t.Fatalf("registration page status=%d cache=%q", response.Code, response.Header().Get("Cache-Control"))
		}
		for _, link := range []string{
			`rel="icon" href="/static/icons/habitreserve.svg"`,
			`rel="apple-touch-icon" href="/static/icons/habitreserve-192.png"`,
			`rel="manifest" href="/static/icons/site.webmanifest"`,
		} {
			if !strings.Contains(response.Body.String(), link) {
				t.Fatalf("registration page missing icon link %q", link)
			}
		}
		return response.Body.String()
	}
	if body := page(); !strings.Contains(body, `<strong class="auth-retention-days">30 days</strong>`) {
		t.Fatal("registration page did not show the current 30-day policy")
	}
	store.policy.InactivityDays = 45
	if body := page(); !strings.Contains(body, `<strong class="auth-retention-days">45 days</strong>`) || strings.Contains(body, ">30 days</strong>") {
		t.Fatal("registration page did not refresh after a 45-day policy change")
	}
	store.policy.InactivityDays = 90
	if body := page(); !strings.Contains(body, `<strong class="auth-retention-days">90 days</strong>`) {
		t.Fatal("registration page hid the exact policy above 60 days")
	}
	store.policy.Enabled = false
	if body := page(); !strings.Contains(body, "currently off") || strings.Contains(body, ">90 days</strong>") {
		t.Fatal("registration page did not reflect a disabled policy")
	}
	store.err = errors.New("policy unavailable")
	if body := page(); !strings.Contains(body, "An administrator controls automatic deletion") || strings.Contains(body, ">90 days</strong>") {
		t.Fatal("registration page claimed a stale threshold when the policy was unavailable")
	}
}
