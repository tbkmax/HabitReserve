package auth

import (
	"errors"
	"testing"
	"time"
)

func TestTokenRoundTripAndExpiry(t *testing.T) {
	clock := time.Unix(1_000, 0)
	m := NewTokenManager("test-secret", time.Hour)
	m.now = func() time.Time { return clock }
	token, err := m.Create(42)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := m.Parse(token)
	if err != nil || claims.UserID != 42 {
		t.Fatalf("Parse() = (%+v, %v), want user 42", claims, err)
	}
	m.now = func() time.Time { return clock.Add(2 * time.Hour) }
	if _, err := m.Parse(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired token error = %v, want ErrInvalidToken", err)
	}
}

func TestCSRFTokenIsBoundToSession(t *testing.T) {
	m := NewTokenManager("test-secret", time.Hour)
	first := m.CSRFToken("session-one")
	second := m.CSRFToken("session-two")
	if first == "" || first == second {
		t.Fatalf("CSRF tokens are not session-bound: %q %q", first, second)
	}
	if !m.ValidCSRFToken("session-one", first) {
		t.Fatal("valid CSRF token was rejected")
	}
	if m.ValidCSRFToken("session-two", first) || m.ValidCSRFToken("session-one", second) || m.ValidCSRFToken("", first) {
		t.Fatal("mismatched CSRF token was accepted")
	}
}

func TestTokenCarriesAuthVersion(t *testing.T) {
	m := NewTokenManager("test-secret", time.Hour)
	token, err := m.CreateVersion(42, 7)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := m.Parse(token)
	if err != nil || claims.UserID != 42 || claims.Version != 7 {
		t.Fatalf("versioned claims = %+v, %v", claims, err)
	}
	if _, err := m.CreateVersion(42, 0); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("zero auth version error = %v", err)
	}
}
