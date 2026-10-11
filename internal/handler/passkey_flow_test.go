package handler_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"app/internal/abuse"
	"app/internal/auth"
	"app/internal/handler"
	"app/internal/user"
)

func passkeyMux(t *testing.T, users *memoryUsers, required bool) *http.ServeMux {
	t.Helper()
	h := handler.NewAuthHandler(users, auth.NewTokenManager("unit-test-secret", time.Hour), handler.NewAbuseProtection(relaxedAbuseConfig()))
	if err := h.ConfigurePasskeys("localhost", "https://localhost", required); err != nil {
		t.Fatal(err)
	}
	return handler.NewMux(h)
}

func TestPasskeySignupCeremonyPhasesHaveIndependentRegistrationLimits(t *testing.T) {
	users := newMemoryUsers()
	h := handler.NewAuthHandler(users, auth.NewTokenManager("unit-test-secret", time.Hour), handler.NewAbuseProtection(abuse.DefaultConfig()))
	if err := h.ConfigurePasskeys("localhost", "https://localhost", true); err != nil {
		t.Fatal(err)
	}
	mux := handler.NewMux(h)
	for _, name := range []string{"PersonOne", "PersonTwo"} {
		begin := httpsBrowserJSON(t, mux, "/api/register/begin", map[string]string{
			"username": name, "password": "correct horse", "password_confirmation": "correct horse",
		})
		if begin.Code != http.StatusOK {
			t.Fatalf("begin %s status=%d body=%s", name, begin.Code, begin.Body.String())
		}
		var value struct {
			PendingID string `json:"pending_id"`
		}
		if err := json.Unmarshal(begin.Body.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		finish := httpsBrowserJSON(t, mux, "/api/register/finish", map[string]any{
			"pending_id": value.PendingID, "credential": map[string]any{},
		})
		if finish.Code != http.StatusBadRequest {
			t.Fatalf("finish %s status=%d body=%s", name, finish.Code, finish.Body.String())
		}
	}
}

func httpsBrowserJSON(t *testing.T, mux http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "https://localhost"+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TimeBank-Browser", "1")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	return response
}

func TestPasskeySignupBeginsWithoutCreatingAccount(t *testing.T) {
	users := newMemoryUsers()
	mux := passkeyMux(t, users, true)
	legacy := httpsBrowserJSON(t, mux, "/api/register", map[string]string{"username": "Person", "email": "person@example.test", "password": "correct horse", "password_confirmation": "correct horse"})
	if legacy.Code != http.StatusConflict {
		t.Fatalf("legacy signup status=%d body=%s", legacy.Code, legacy.Body.String())
	}
	begin := httpsBrowserJSON(t, mux, "/api/register/begin", map[string]string{"username": "Person", "password": "correct horse", "password_confirmation": "correct horse"})
	if begin.Code != http.StatusOK {
		t.Fatalf("begin status=%d body=%s", begin.Code, begin.Body.String())
	}
	if len(users.byID) != 0 || len(users.pendingSignups) != 1 {
		t.Fatalf("begin created active account: accounts=%d pending=%d", len(users.byID), len(users.pendingSignups))
	}
	var output struct {
		PendingID string `json:"pending_id"`
		Options   struct {
			PublicKey struct {
				RP struct {
					ID string `json:"id"`
				} `json:"rp"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	if err := json.Unmarshal(begin.Body.Bytes(), &output); err != nil {
		t.Fatal(err)
	}
	pending := users.pendingSignups[output.PendingID]
	if output.Options.PublicKey.RP.ID != "localhost" || pending.LoginName != "Person" || !pending.ExpiresAt.After(time.Now()) || pending.PasswordHash == "correct horse" {
		t.Fatalf("invalid pending ceremony: %#v", pending)
	}
	badFinish := httpsBrowserJSON(t, mux, "/api/register/finish", map[string]any{"pending_id": output.PendingID, "credential": map[string]any{}})
	if badFinish.Code != http.StatusBadRequest || len(users.byID) != 0 {
		t.Fatalf("invalid finish status=%d accounts=%d", badFinish.Code, len(users.byID))
	}
	pending.ExpiresAt = time.Now().Add(-time.Second)
	users.pendingSignups[output.PendingID] = pending
	expired := httpsBrowserJSON(t, mux, "/api/register/finish", map[string]any{"pending_id": output.PendingID, "credential": map[string]any{}})
	if expired.Code != http.StatusGone {
		t.Fatalf("expired finish status=%d body=%s", expired.Code, expired.Body.String())
	}
}

func TestRecoveryCodeResetRevokesPublicAndDesktopSessions(t *testing.T) {
	users := newMemoryUsers()
	mux := passkeyMux(t, users, false)
	hash, err := auth.HashPassword("old password")
	if err != nil {
		t.Fatal(err)
	}
	created, err := users.Create(context.Background(), "legacy@example.test", "Legacy", hash, user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	login := httpsBrowserJSON(t, mux, "/api/login", map[string]string{"username": "Legacy", "password": "old password"})
	if login.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", login.Code, login.Body.String())
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	users.desktopSessions["test-refresh"] = user.DesktopSession{UserID: created.ID}
	code := "1234567890123456789012"
	codeHash := sha256.Sum256([]byte(code))
	users.recoveryCodes[created.ID] = map[string]bool{hex.EncodeToString(codeHash[:]): true}
	reset := map[string]string{"username": "Legacy", "recovery_code": code, "password": "new password", "password_confirmation": "new password"}
	response := httpsBrowserJSON(t, mux, "/api/recovery/reset", reset)
	if response.Code != http.StatusNoContent {
		t.Fatalf("reset status=%d body=%s", response.Code, response.Body.String())
	}
	if len(users.desktopSessions) != 0 {
		t.Fatal("desktop refresh session survived reset")
	}
	old := requestJSON(t, mux, http.MethodGet, "/api/me", nil, session.Token)
	if old.Code != http.StatusUnauthorized {
		t.Fatalf("old access token status=%d", old.Code)
	}
	users.presences[created.ID] = map[string]time.Time{"desktop": time.Now()}
	staleLogout := requestJSON(t, mux, http.MethodPost, "/api/logout", nil, session.Token)
	if staleLogout.Code != http.StatusNoContent || len(users.presences[created.ID]) != 1 {
		t.Fatalf("revoked token changed presence during logout: status=%d", staleLogout.Code)
	}
	reuse := httpsBrowserJSON(t, mux, "/api/recovery/reset", reset)
	if reuse.Code != http.StatusUnauthorized {
		t.Fatalf("reused code status=%d", reuse.Code)
	}
	newLogin := httpsBrowserJSON(t, mux, "/api/login", map[string]string{"username": "Legacy", "password": "new password"})
	if newLogin.Code != http.StatusOK {
		t.Fatalf("new login status=%d body=%s", newLogin.Code, newLogin.Body.String())
	}
}

func TestDesktopAuthorizationCodeIssuedBeforeResetCannotCreateSession(t *testing.T) {
	users := newMemoryUsers()
	mux := passkeyMux(t, users, false)
	hash, err := auth.HashPassword("old password")
	if err != nil {
		t.Fatal(err)
	}
	created, err := users.Create(context.Background(), "legacy@example.test", "Legacy", hash, user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	login := httpsBrowserJSON(t, mux, "/api/login", map[string]string{"username": "Legacy", "password": "old password"})
	if login.Code != http.StatusOK {
		t.Fatalf("login status=%d", login.Code)
	}
	verifier := strings.Repeat("v", 64)
	digest := sha256.Sum256([]byte(verifier))
	redirectURI := "http://127.0.0.1:45123/callback"
	path := "/desktop/authorize?" + url.Values{
		"redirect_uri": {redirectURI}, "state": {strings.Repeat("s", 32)},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}, "code_challenge_method": {"S256"},
	}.Encode()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.AddCookie(login.Result().Cookies()[0])
	first := httptest.NewRecorder()
	mux.ServeHTTP(first, request)
	next, err := url.Parse(first.Header().Get("Location"))
	if err != nil || next.Query().Get("next") == "" {
		t.Fatalf("unexpected authorization redirect: %s", first.Header().Get("Location"))
	}
	request = httptest.NewRequest(http.MethodGet, next.Query().Get("next"), nil)
	request.AddCookie(login.Result().Cookies()[0])
	second := httptest.NewRecorder()
	mux.ServeHTTP(second, request)
	destination, err := url.Parse(second.Header().Get("Location"))
	if err != nil || destination.Query().Get("code") == "" {
		t.Fatalf("authorization code missing: %s", second.Header().Get("Location"))
	}
	code := "1234567890123456789012"
	codeHash := sha256.Sum256([]byte(code))
	users.recoveryCodes[created.ID] = map[string]bool{hex.EncodeToString(codeHash[:]): true}
	newHash, err := auth.HashPassword("new password")
	if err != nil {
		t.Fatal(err)
	}
	if err := users.ResetPasswordWithCode(context.Background(), "Legacy", codeHash[:], newHash); err != nil {
		t.Fatal(err)
	}
	exchange := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", map[string]string{
		"grant_type": "authorization_code", "code": destination.Query().Get("code"),
		"code_verifier": verifier, "redirect_uri": redirectURI,
	}, "")
	if exchange.Code != http.StatusUnauthorized || len(users.desktopSessions) != 0 {
		t.Fatalf("stale desktop authorization created a session: status=%d sessions=%d", exchange.Code, len(users.desktopSessions))
	}
}

func TestRecoveryCodeGrantsOnePasskeyAddProof(t *testing.T) {
	users := newMemoryUsers()
	mux := passkeyMux(t, users, false)
	hash, err := auth.HashPassword("old password")
	if err != nil {
		t.Fatal(err)
	}
	created, err := users.Create(context.Background(), "legacy@example.test", "Legacy", hash, user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	login := httpsBrowserJSON(t, mux, "/api/login", map[string]string{"username": "Legacy", "password": "old password"})
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil || session.Token == "" {
		t.Fatalf("login failed: %s", login.Body.String())
	}
	regenerateProof := grantStepUp(t, users, session.Token, created.ID, "codes-regenerate")
	generated := requestCookieJSON(t, mux, http.MethodPost, "/api/me/security/recovery-codes", regenerateProof, session.Token)
	if generated.Code != http.StatusOK {
		t.Fatalf("code generation status=%d body=%s", generated.Code, generated.Body.String())
	}
	var generatedCodes struct {
		Codes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal(generated.Body.Bytes(), &generatedCodes); err != nil || len(generatedCodes.Codes) != 10 {
		t.Fatalf("recovery codes missing: %s", generated.Body.String())
	}
	code := generatedCodes.Codes[0]
	response := requestCookieJSON(t, mux, http.MethodPost, "/api/me/security/recover-management",
		map[string]string{"recovery_code": code}, session.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("management recovery status=%d body=%s", response.Code, response.Body.String())
	}
	var proof struct {
		ID    string `json:"proof_id"`
		Token string `json:"proof_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &proof); err != nil || proof.ID == "" || proof.Token == "" {
		t.Fatalf("management proof missing: %s", response.Body.String())
	}
	reuse := requestCookieJSON(t, mux, http.MethodPost, "/api/me/security/recover-management",
		map[string]string{"recovery_code": code}, session.Token)
	if reuse.Code != http.StatusUnauthorized {
		t.Fatalf("reused recovery code status=%d", reuse.Code)
	}
	secretHash := sha256.Sum256([]byte(proof.Token))
	sessionHash := sha256.Sum256([]byte(session.Token))
	if err := users.ConsumeStepUp(context.Background(), created.ID, proof.ID, secretHash[:], sessionHash[:], "passkey-add"); err != nil {
		t.Fatalf("passkey-add proof failed: %v", err)
	}
	if err := users.ConsumeStepUp(context.Background(), created.ID, proof.ID, secretHash[:], sessionHash[:], "passkey-add"); err == nil {
		t.Fatal("passkey-add proof could be reused")
	}
}
