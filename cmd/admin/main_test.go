package main

import (
	"strings"
	"testing"

	"app/internal/config"
)

type trackedPool struct{ closed bool }

func (pool *trackedPool) Close() { pool.closed = true }

func TestEnsureAdministratorDisabledDoesNotRequireCredentialsOrStore(t *testing.T) {
	pool := &trackedPool{}
	ensureAdministrator(&config.Config{}, nil, pool)
	if !pool.closed {
		t.Fatal("admin initialization did not close the database pool")
	}
}

func TestValidateAdministratorCredentials(t *testing.T) {
	for _, test := range []struct {
		name     string
		email    string
		password string
		wantErr  string
	}{
		{name: "valid", email: "owner@example.test", password: "unique-password-long-enough"},
		{name: "missing email", password: "unique-password-long-enough", wantErr: "must be set together"},
		{name: "invalid email", email: "not-an-email", password: "unique-password-long-enough", wantErr: "valid email"},
		{name: "short password", email: "owner@example.test", password: "short", wantErr: "at least 16"},
		{name: "example placeholder", email: "owner@example.test", password: "replaceWithAtLeast12Characters", wantErr: "placeholder"},
		{name: "old compose placeholder", email: "owner@example.test", password: "development-admin-change-me", wantErr: "placeholder"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateAdministratorCredentials(&config.Config{AdminBootstrapEmail: test.email, AdminBootstrapPassword: test.password})
			if test.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if test.wantErr != "" && (err == nil || !strings.Contains(err.Error(), test.wantErr)) {
				t.Fatalf("error=%v, want text %q", err, test.wantErr)
			}
		})
	}
}

func TestNewRequestID(t *testing.T) {
	first, err := newRequestID()
	if err != nil {
		t.Fatal(err)
	}
	second, err := newRequestID()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 24 || first == second {
		t.Fatalf("unexpected request IDs %q and %q", first, second)
	}
}
