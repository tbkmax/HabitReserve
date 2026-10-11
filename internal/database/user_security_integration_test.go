package database

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"app/internal/user"

	"github.com/google/uuid"
)

// Run with TEST_DATABASE_URL pointing at an isolated PostgreSQL database.
func TestSecurityStorePostgresTransactions(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := NewUserStore(pool)
	name := "Passkey-" + uuid.NewString()[:8]
	pendingID := uuid.NewString()
	clientHash := sha256.Sum256([]byte(uuid.NewString()))
	handle := make([]byte, 32)
	credentialID := make([]byte, 32)
	if _, err := rand.Read(handle); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(credentialID); err != nil {
		t.Fatal(err)
	}
	balance := int64(12345)
	pending := user.PendingSignup{ID: pendingID, ClientHash: clientHash[:], LoginName: name,
		PasswordHash: "test-only-hash", WebAuthnHandle: handle,
		InitialTimeBank: user.TimeBankInitial{Mode: "idle", BalanceMilliseconds: &balance},
		Ceremony:        []byte(`{}`), ExpiresAt: time.Now().Add(5 * time.Minute)}
	if err := store.CreatePendingSignup(ctx, pending); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM pending_signups WHERE id=$1`, pendingID)
	if _, err := store.ByLoginName(ctx, name); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("pending signup created an active account: %v", err)
	}
	codeHash := sha256.Sum256([]byte(uuid.NewString()))
	created, err := store.CompletePendingSignup(ctx, pendingID, clientHash[:],
		user.Passkey{CredentialID: credentialID, Data: []byte(`{}`), Name: "Test passkey"}, [][]byte{codeHash[:]})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, created.ID)
	if created.Email != "" || created.LoginName != name || created.AuthVersion != 1 {
		t.Fatalf("unexpected created account: %#v", created)
	}
	var importedBalance, passkeys, codes int64
	if err := pool.QueryRow(ctx, `SELECT balance_milliseconds FROM time_bank_states WHERE user_id=$1`, created.ID).Scan(&importedBalance); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_passkeys WHERE user_id=$1`, created.ID).Scan(&passkeys); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM user_recovery_codes WHERE user_id=$1`, created.ID).Scan(&codes); err != nil {
		t.Fatal(err)
	}
	if importedBalance != balance || passkeys != 1 || codes != 1 {
		t.Fatalf("signup transaction incomplete: balance=%d passkeys=%d codes=%d", importedBalance, passkeys, codes)
	}
	if _, err := store.CompletePendingSignup(ctx, pendingID, clientHash[:], user.Passkey{}, nil); !errors.Is(err, user.ErrChallengeExpired) {
		t.Fatalf("signup replay was accepted: %v", err)
	}
	oldDesktopHash := sha256.Sum256([]byte(uuid.NewString()))
	if err := store.CreateDesktopSession(ctx, created.ID, created.AuthVersion, oldDesktopHash[:], time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	challengeID := uuid.NewString()
	if err := store.CreateSecurityChallenge(ctx, user.SecurityChallenge{ID: challengeID, UserID: created.ID,
		Purpose: "test", ExpiresAt: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	var outcomes [2]error
	var group sync.WaitGroup
	for i := range outcomes {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			outcomes[i] = store.ResetPasswordWithCode(ctx, name, codeHash[:], "new-test-only-hash")
		}(i)
	}
	group.Wait()
	if !((outcomes[0] == nil && errors.Is(outcomes[1], user.ErrRecoveryInvalid)) ||
		(outcomes[1] == nil && errors.Is(outcomes[0], user.ErrRecoveryInvalid))) {
		t.Fatalf("concurrent recovery results: %v, %v", outcomes[0], outcomes[1])
	}
	var version, sessions, challenges int64
	var passwordHash string
	if err := pool.QueryRow(ctx, `SELECT auth_version,password_hash FROM users WHERE id=$1`, created.ID).Scan(&version, &passwordHash); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM desktop_sessions WHERE user_id=$1`, created.ID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM security_challenges WHERE user_id=$1`, created.ID).Scan(&challenges); err != nil {
		t.Fatal(err)
	}
	if version != 2 || passwordHash != "new-test-only-hash" || sessions != 0 || challenges != 0 {
		t.Fatalf("reset transaction incomplete: version=%d password=%q sessions=%d challenges=%d", version, passwordHash, sessions, challenges)
	}
	if err := store.CreateDesktopSession(ctx, created.ID, 1, oldDesktopHash[:], time.Now().Add(time.Hour)); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("old desktop authorization created a session: %v", err)
	}
	codeBytes := make([]byte, 16)
	if _, err := rand.Read(codeBytes); err != nil {
		t.Fatal(err)
	}
	newCode := base64.RawURLEncoding.EncodeToString(codeBytes)
	newCodeHash := sha256.Sum256([]byte(newCode))
	if err := store.ReplaceRecoveryCodes(ctx, created.ID, [][]byte{newCodeHash[:]}); err != nil {
		t.Fatal(err)
	}
	proofSecret := sha256.Sum256([]byte(uuid.NewString()))
	sessionHash := sha256.Sum256([]byte(uuid.NewString()))
	proof := user.SecurityChallenge{ID: uuid.NewString(), UserID: created.ID,
		Purpose: "stepup:passkey-add", SessionHash: sessionHash[:], SecretHash: proofSecret[:],
		ExpiresAt: time.Now().Add(5 * time.Minute)}
	if err := store.RedeemRecoveryCodeForPasskeyAdd(ctx, created.ID, newCodeHash[:], proof); err != nil {
		t.Fatalf("new recovery code could not authorize passkey replacement: %v", err)
	}
	if err := store.RedeemRecoveryCodeForPasskeyAdd(ctx, created.ID, newCodeHash[:], proof); !errors.Is(err, user.ErrRecoveryInvalid) {
		t.Fatalf("reused passkey replacement code was accepted: %v", err)
	}
	if err := store.ConsumeStepUp(ctx, created.ID, proof.ID, proofSecret[:], sessionHash[:], "passkey-add"); err != nil {
		t.Fatalf("replacement proof could not be used: %v", err)
	}
	if err := pool.QueryRow(ctx, `DELETE FROM users WHERE id=$1 RETURNING id`, created.ID).Scan(new(int64)); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"user_passkeys", "user_recovery_codes", "security_challenges", "user_security_events"} {
		var count int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE user_id=$1`, created.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s survived account deletion", table)
		}
	}
}
