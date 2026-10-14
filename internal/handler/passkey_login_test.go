package handler_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/internal/auth"
	"app/internal/user"

	"github.com/fxamacker/cbor/v2"
	"github.com/go-webauthn/webauthn/webauthn"
)

func TestPasskeyLoginIssuesSessionAndRejectsReplay(t *testing.T) {
	users := newMemoryUsers()
	passwordHash, err := auth.HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	account, err := users.Create(context.Background(), "", "Person", passwordHash, user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	account.WebAuthnHandle = make([]byte, 32)
	if _, err := rand.Read(account.WebAuthnHandle); err != nil {
		t.Fatal(err)
	}
	users.byID[account.ID] = account
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	credentialID := make([]byte, 32)
	if _, err := rand.Read(credentialID); err != nil {
		t.Fatal(err)
	}
	publicKey, err := cbor.Marshal(map[int]any{
		1: 2, 3: -7, -1: 1, -2: privateKey.X.FillBytes(make([]byte, 32)), -3: privateKey.Y.FillBytes(make([]byte, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(webauthn.Credential{ID: credentialID, PublicKey: publicKey, Flags: webauthn.CredentialFlags{UserPresent: true, UserVerified: true}})
	if err != nil {
		t.Fatal(err)
	}
	users.passkeys[account.ID] = []user.Passkey{{ID: 1, UserID: account.ID, CredentialID: credentialID, Data: stored}}
	mux := passkeyMux(t, users, true)
	begin := httpsBrowserJSON(t, mux, "/api/login/passkey/begin", map[string]string{"username": "Person"})
	if begin.Code != http.StatusOK || begin.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("begin status=%d body=%s", begin.Code, begin.Body.String())
	}
	var started struct {
		ChallengeID string `json:"challenge_id"`
		Options     struct {
			PublicKey struct {
				Challenge        string `json:"challenge"`
			UserVerification string `json:"userVerification"`
				AllowCredentials []any  `json:"allowCredentials"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	if err := json.Unmarshal(begin.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if started.ChallengeID == "" || started.Options.PublicKey.UserVerification != "required" || len(started.Options.PublicKey.AllowCredentials) != 8 {
		t.Fatalf("unexpected begin options: %s", begin.Body.String())
	}
	clientData, err := json.Marshal(map[string]string{"type": "webauthn.get", "challenge": started.Options.PublicKey.Challenge, "origin": "https://localhost"})
	if err != nil {
		t.Fatal(err)
	}
	rpHash := sha256.Sum256([]byte("localhost"))
	authenticatorData := make([]byte, 37)
	copy(authenticatorData, rpHash[:])
	authenticatorData[32] = 0x05 // user presence and verification
	binary.BigEndian.PutUint32(authenticatorData[33:], 1)
	clientHash := sha256.Sum256(clientData)
	signed := sha256.Sum256(append(authenticatorData, clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, privateKey, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	proof := map[string]any{"username": "Person", "challenge_id": started.ChallengeID, "credential": map[string]any{
		"id": encode(credentialID), "rawId": encode(credentialID), "type": "public-key",
		"response": map[string]string{"authenticatorData": encode(authenticatorData), "clientDataJSON": encode(clientData), "signature": encode(signature)},
	}}
	finish := httpsBrowserJSON(t, mux, "/api/login/passkey/finish", proof)
	if finish.Code != http.StatusOK {
		t.Fatalf("finish status=%d body=%s", finish.Code, finish.Body.String())
	}
	if responseCookie(t, finish, "timebank_session").Value == "" || responseCookie(t, finish, "timebank_csrf").Value == "" {
		t.Fatal("passkey login did not set session and CSRF cookies")
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(finish.Body.Bytes(), &session); err != nil || session.Token == "" {
		t.Fatalf("passkey login did not return token: %s", finish.Body.String())
	}
	if me := requestJSON(t, mux, http.MethodGet, "/api/me", nil, session.Token); me.Code != http.StatusOK {
		t.Fatalf("passkey session unusable: status=%d body=%s", me.Code, me.Body.String())
	}
	if replay := httpsBrowserJSON(t, mux, "/api/login/passkey/finish", proof); replay.Code != http.StatusUnauthorized {
		t.Fatalf("passkey challenge replay status=%d", replay.Code)
	}
	if users.passkeys[account.ID][0].TestedAt == nil {
		t.Fatal("successful assertion did not update the passkey")
	}
}

func TestPasskeyLoginUnknownUserHasGenericBeginAndInvalidFinish(t *testing.T) {
	mux := passkeyMux(t, newMemoryUsers(), true)
	begin := httpsBrowserJSON(t, mux, "/api/login/passkey/begin", map[string]string{"username": "Missing"})
	if begin.Code != http.StatusOK {
		t.Fatalf("unknown account begin status=%d body=%s", begin.Code, begin.Body.String())
	}
	var started struct {
		ChallengeID string `json:"challenge_id"`
	}
	if err := json.Unmarshal(begin.Body.Bytes(), &started); err != nil || started.ChallengeID == "" {
		t.Fatalf("unknown account begin malformed: %s", begin.Body.String())
	}
	finish := httpsBrowserJSON(t, mux, "/api/login/passkey/finish", map[string]any{
		"username": "Missing", "challenge_id": started.ChallengeID, "credential": map[string]any{},
	})
	if finish.Code != http.StatusUnauthorized {
		t.Fatalf("unknown account finish status=%d body=%s", finish.Code, finish.Body.String())
	}
}

func TestPasskeyLoginRequiresPostSameOriginAndHTTPS(t *testing.T) {
	mux := passkeyMux(t, newMemoryUsers(), true)
	for _, path := range []string{"/api/login/passkey/begin", "/api/login/passkey/finish"} {
		get := httptest.NewRecorder()
		mux.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "https://localhost"+path, nil))
		if get.Code != http.StatusMethodNotAllowed || get.Header().Get("Allow") != http.MethodPost {
			t.Fatalf("%s GET status=%d Allow=%q", path, get.Code, get.Header().Get("Allow"))
		}
		plain := httptest.NewRequest(http.MethodPost, "http://localhost"+path, nil)
		plain.Header.Set("X-TimeBank-Browser", "1")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, plain)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s HTTP status=%d", path, response.Code)
		}
		crossSite := httptest.NewRequest(http.MethodPost, "https://localhost"+path, nil)
		crossSite.Header.Set("X-TimeBank-Browser", "1")
		crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
		response = httptest.NewRecorder()
		mux.ServeHTTP(response, crossSite)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s cross-site status=%d", path, response.Code)
		}
	}
}

func TestCurrentLoginRequiresUsernameForPasswordToo(t *testing.T) {
	mux := passkeyMux(t, newMemoryUsers(), true)
	response := httpsBrowserJSON(t, mux, "/api/login", map[string]string{"email": "old@example.test", "password": "correct horse"})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("email login under current configuration status=%d body=%s", response.Code, response.Body.String())
	}
}
