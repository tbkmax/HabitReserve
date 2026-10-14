package handler_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"app/internal/user"
)

func (m *memoryUsers) CreatePendingSignup(_ context.Context, p user.PendingSignup) error {
	count := 0
	for _, v := range m.pendingSignups {
		if bytes.Equal(v.ClientHash, p.ClientHash) && !v.Completed && v.ExpiresAt.After(time.Now()) {
			count++
		}
	}
	if count >= 3 && !p.SkipPendingLimit {
		return user.ErrPendingLimit
	}
	m.pendingSignups[p.ID] = p
	return nil
}

func TestPendingSignupLimitOverrideInMemoryStore(t *testing.T) {
	m := newMemoryUsers()
	clientHash := []byte("client")
	for i := 0; i < 3; i++ {
		if err := m.CreatePendingSignup(context.Background(), user.PendingSignup{ID: string(rune('a' + i)), ClientHash: clientHash, ExpiresAt: time.Now().Add(time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.CreatePendingSignup(context.Background(), user.PendingSignup{ID: "blocked", ClientHash: clientHash, ExpiresAt: time.Now().Add(time.Minute)}); err != user.ErrPendingLimit {
		t.Fatalf("ordinary pending limit error = %v", err)
	}
	if err := m.CreatePendingSignup(context.Background(), user.PendingSignup{ID: "local", ClientHash: clientHash, ExpiresAt: time.Now().Add(time.Minute), SkipPendingLimit: true}); err != nil {
		t.Fatalf("local pending signup was limited: %v", err)
	}
}
func (m *memoryUsers) PendingSignup(_ context.Context, id string, clientHash []byte) (user.PendingSignup, error) {
	v, ok := m.pendingSignups[id]
	if !ok || !bytes.Equal(v.ClientHash, clientHash) {
		return user.PendingSignup{}, user.ErrChallengeExpired
	}
	return v, nil
}
func (m *memoryUsers) CompletePendingSignup(ctx context.Context, id string, clientHash []byte, p user.Passkey, hashes [][]byte) (user.User, error) {
	v, err := m.PendingSignup(ctx, id, clientHash)
	if err != nil {
		return user.User{}, err
	}
	if v.Completed || !v.ExpiresAt.After(time.Now()) {
		return user.User{}, user.ErrChallengeExpired
	}
	created, err := m.Create(ctx, "", v.LoginName, v.PasswordHash, v.InitialTimeBank)
	if err != nil {
		return user.User{}, err
	}
	created.WebAuthnHandle = v.WebAuthnHandle
	m.byID[created.ID] = created
	p.UserID = created.ID
	p.ID = 1
	m.passkeys[created.ID] = []user.Passkey{p}
	m.recoveryCodes[created.ID] = map[string]bool{}
	for _, hash := range hashes {
		m.recoveryCodes[created.ID][hex.EncodeToString(hash)] = true
	}
	v.Completed = true
	m.pendingSignups[id] = v
	return created, nil
}
func (m *memoryUsers) Passkeys(_ context.Context, id int64) ([]user.Passkey, error) {
	return append([]user.Passkey(nil), m.passkeys[id]...), nil
}
func (m *memoryUsers) AddPasskey(_ context.Context, p user.Passkey, codeHashes [][]byte) error {
	if len(m.passkeys[p.UserID]) >= 8 {
		return user.ErrConflict
	}
	if p.Initial && (len(m.passkeys[p.UserID]) > 0 || len(codeHashes) != 10) {
		return user.ErrConflict
	}
	p.ID = int64(len(m.passkeys[p.UserID]) + 1)
	m.passkeys[p.UserID] = append(m.passkeys[p.UserID], p)
	if p.Initial {
		m.recoveryCodes[p.UserID] = map[string]bool{}
		for _, hash := range codeHashes {
			m.recoveryCodes[p.UserID][hex.EncodeToString(hash)] = true
		}
	}
	return nil
}
func (m *memoryUsers) UpdatePasskey(_ context.Context, p user.Passkey) error {
	for i, v := range m.passkeys[p.UserID] {
		if v.ID == p.ID {
			now := time.Now()
			p.TestedAt = &now
			m.passkeys[p.UserID][i] = p
			return nil
		}
	}
	return user.ErrNotFound
}
func (m *memoryUsers) RemovePasskey(_ context.Context, id, passkeyID int64) error {
	keys := m.passkeys[id]
	testedOther := false
	for _, v := range keys {
		if v.ID != passkeyID && v.TestedAt != nil {
			testedOther = true
		}
	}
	if !testedOther {
		return user.ErrForbidden
	}
	for i, v := range keys {
		if v.ID == passkeyID {
			m.passkeys[id] = append(keys[:i], keys[i+1:]...)
			return nil
		}
	}
	return user.ErrNotFound
}
func (m *memoryUsers) CreateSecurityChallenge(_ context.Context, c user.SecurityChallenge) error {
	m.securityChallenges[c.ID] = c
	return nil
}
func (m *memoryUsers) TakeSecurityChallenge(_ context.Context, id, purpose string, sessionHash []byte) (user.SecurityChallenge, error) {
	c, ok := m.securityChallenges[id]
	if !ok || c.Purpose != purpose || !c.ExpiresAt.After(time.Now()) || (len(c.SessionHash) > 0 && !bytes.Equal(c.SessionHash, sessionHash)) {
		return user.SecurityChallenge{}, user.ErrChallengeExpired
	}
	delete(m.securityChallenges, id)
	return c, nil
}
func (m *memoryUsers) ConsumeStepUp(_ context.Context, userID int64, id string, secretHash, sessionHash []byte, purpose string) error {
	c, ok := m.securityChallenges[id]
	if !ok || c.UserID != userID || c.Purpose != "stepup:"+purpose || !bytes.Equal(c.SecretHash, secretHash) || !bytes.Equal(c.SessionHash, sessionHash) || !c.ExpiresAt.After(time.Now()) {
		return user.ErrRecoveryInvalid
	}
	delete(m.securityChallenges, id)
	return nil
}
func (m *memoryUsers) resetPassword(id int64, hash string) {
	v := m.byID[id]
	v.PasswordHash = hash
	v.AuthVersion++
	m.byID[id] = v
	for token, s := range m.desktopSessions {
		if s.UserID == id {
			delete(m.desktopSessions, token)
		}
	}
	for key, c := range m.securityChallenges {
		if c.UserID == id {
			delete(m.securityChallenges, key)
		}
	}
}
func (m *memoryUsers) ResetPasswordWithGrant(_ context.Context, id string, secretHash []byte, passwordHash string) error {
	c, ok := m.securityChallenges[id]
	if !ok || c.Purpose != "password-reset-grant" || !bytes.Equal(c.SecretHash, secretHash) || !c.ExpiresAt.After(time.Now()) {
		return user.ErrRecoveryInvalid
	}
	delete(m.securityChallenges, id)
	m.resetPassword(c.UserID, passwordHash)
	return nil
}
func (m *memoryUsers) ResetPasswordWithCode(_ context.Context, name string, codeHash []byte, passwordHash string) error {
	for id, v := range m.byID {
		if strings.EqualFold(v.LoginName, name) && m.recoveryCodes[id][hex.EncodeToString(codeHash)] {
			delete(m.recoveryCodes[id], hex.EncodeToString(codeHash))
			m.resetPassword(id, passwordHash)
			return nil
		}
	}
	return user.ErrRecoveryInvalid
}
func (m *memoryUsers) RedeemRecoveryCodeForPasskeyAdd(_ context.Context, id int64, hash []byte, proof user.SecurityChallenge) error {
	key := hex.EncodeToString(hash)
	if !m.recoveryCodes[id][key] {
		return user.ErrRecoveryInvalid
	}
	delete(m.recoveryCodes[id], key)
	m.securityChallenges[proof.ID] = proof
	return nil
}
func (m *memoryUsers) ReplaceRecoveryCodes(_ context.Context, id int64, hashes [][]byte) error {
	m.recoveryCodes[id] = map[string]bool{}
	for _, hash := range hashes {
		m.recoveryCodes[id][hex.EncodeToString(hash)] = true
	}
	return nil
}
