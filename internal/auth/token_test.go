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
