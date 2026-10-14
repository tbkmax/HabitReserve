package user

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrChallengeExpired = errors.New("security challenge expired or used")
	ErrRecoveryInvalid  = errors.New("recovery proof invalid")
	ErrPendingLimit     = errors.New("too many pending registrations")
)

type PendingSignup struct {
	ID               string
	SkipPendingLimit bool
	ClientHash       []byte
	LoginName        string
	PasswordHash     string
	WebAuthnHandle   []byte
	InitialTimeBank  TimeBankInitial
	Ceremony         json.RawMessage
	ExpiresAt        time.Time
	Completed        bool
}

type Passkey struct {
	ID           int64           `json:"id"`
	UserID       int64           `json:"-"`
	CredentialID []byte          `json:"-"`
	Data         json.RawMessage `json:"-"`
	Initial      bool            `json:"-"`
	Name         string          `json:"name"`
	CreatedAt    time.Time       `json:"created_at"`
	LastUsedAt   *time.Time      `json:"last_used_at,omitempty"`
	TestedAt     *time.Time      `json:"tested_at,omitempty"`
}

type SecurityChallenge struct {
	ID          string
	UserID      int64
	Purpose     string
	Ceremony    json.RawMessage
	SessionHash []byte
	SecretHash  []byte
	ExpiresAt   time.Time
}

type SecurityStore interface {
	CreatePendingSignup(context.Context, PendingSignup) error
	PendingSignup(context.Context, string, []byte) (PendingSignup, error)
	CompletePendingSignup(context.Context, string, []byte, Passkey, [][]byte) (User, error)
	Passkeys(context.Context, int64) ([]Passkey, error)
	AddPasskey(context.Context, Passkey, [][]byte) error
	UpdatePasskey(context.Context, Passkey) error
	RemovePasskey(context.Context, int64, int64) error
	CreateSecurityChallenge(context.Context, SecurityChallenge) error
	TakeSecurityChallenge(context.Context, string, string, []byte) (SecurityChallenge, error)
	ConsumeStepUp(context.Context, int64, string, []byte, []byte, string) error
	ResetPasswordWithGrant(context.Context, string, []byte, string) error
	ResetPasswordWithCode(context.Context, string, []byte, string) error
	RedeemRecoveryCodeForPasskeyAdd(context.Context, int64, []byte, SecurityChallenge) error
	ReplaceRecoveryCodes(context.Context, int64, [][]byte) error
}
