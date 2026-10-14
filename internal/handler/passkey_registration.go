package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	appauth "app/internal/auth"
	"app/internal/user"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

type passkeyUser struct {
	handle      []byte
	name        string
	credentials []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u passkeyUser) WebAuthnName() string                       { return u.name }
func (u passkeyUser) WebAuthnDisplayName() string                { return u.name }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func (h *AuthHandler) PasskeyConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"signup_required": h.passkeySignupRequired, "available": h.webauthn != nil && requestIsHTTPS(r)})
}

func (h *AuthHandler) RegisterBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !requireBrowserMutation(w, r) {
		return
	}
	if !requestIsHTTPS(r) || h.webauthn == nil {
		writeError(w, http.StatusForbidden, "passkeys require HTTPS")
		return
	}
	client := directClientKey(r)
	if !h.abuse.allowAPI(w, r, h.abuse.config.Registration, client+":begin") || !h.abuse.allowAPI(w, r, h.abuse.config.RegistrationDaily, client+":begin") {
		return
	}
	var input credentials
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if err := validateUsername(input.Username); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validatePassword(input.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.Password != input.PasswordConfirmation {
		writeError(w, http.StatusBadRequest, "passwords do not match")
		return
	}
	if input.Email != "" {
		writeError(w, http.StatusBadRequest, "email is not used for new accounts")
		return
	}
	initial := user.TimeBankInitial{Mode: "idle"}
	if input.TimeBank != nil {
		initial = user.TimeBankInitial{BalanceSeconds: input.TimeBank.BalanceSeconds, BalanceMilliseconds: input.TimeBank.BalanceMilliseconds,
			Mode: input.TimeBank.Mode, ActivityMode: input.TimeBank.ActivityMode, ActivityElapsedSeconds: input.TimeBank.ActivityElapsedSeconds,
			ActivityMilliseconds: input.TimeBank.ActivityMilliseconds, Sessions: input.TimeBank.Sessions}
		if err := validateInitialTimeBank(initial); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if _, err := h.accounts.ByLoginName(r.Context(), input.Username); err == nil || errors.Is(err, user.ErrSuspended) {
		writeError(w, http.StatusConflict, "account username is already in use")
		return
	} else if !errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "could not start registration")
		return
	}
	hash, err := appauth.HashPassword(input.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start registration")
		return
	}
	handle := make([]byte, 32)
	if _, err := rand.Read(handle); err != nil {
		writeError(w, http.StatusInternalServerError, "could not start registration")
		return
	}
	options, session, err := h.webauthn.BeginRegistration(passkeyUser{handle: handle, name: input.Username}, webauthn.WithRegistrationOrigin(h.webauthn.Config.RPOrigins[0]))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start registration")
		return
	}
	id := uuid.NewString()
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start registration")
		return
	}
	clientHash := sha256.Sum256([]byte(client))
	pending := user.PendingSignup{ID: id, SkipPendingLimit: h.abuse.config.Disabled, ClientHash: clientHash[:], LoginName: input.Username, PasswordHash: hash, WebAuthnHandle: handle,
		InitialTimeBank: initial, Ceremony: sessionJSON, ExpiresAt: session.Expires}
	if err := h.security.CreatePendingSignup(r.Context(), pending); err != nil {
		if errors.Is(err, user.ErrPendingLimit) {
			writeError(w, http.StatusTooManyRequests, "too many pending registrations")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not start registration")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"pending_id": id, "options": options})
}

func (h *AuthHandler) RegisterFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !requireBrowserMutation(w, r) {
		return
	}
	if !requestIsHTTPS(r) || h.webauthn == nil {
		writeError(w, http.StatusForbidden, "passkeys require HTTPS")
		return
	}
	client := directClientKey(r)
	if !h.abuse.allowAPI(w, r, h.abuse.config.Registration, client+":finish") || !h.abuse.allowAPI(w, r, h.abuse.config.RegistrationDaily, client+":finish") {
		return
	}
	var input struct {
		PendingID  string          `json:"pending_id"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := uuid.Parse(input.PendingID); err != nil || len(input.Credential) == 0 {
		writeError(w, http.StatusBadRequest, "invalid registration response")
		return
	}
	clientHash := sha256.Sum256([]byte(client))
	pending, err := h.security.PendingSignup(r.Context(), input.PendingID, clientHash[:])
	if err != nil || pending.Completed || !pending.ExpiresAt.After(time.Now()) {
		writeError(w, http.StatusGone, "registration expired; start again")
		return
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(pending.Ceremony, &session); err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete registration")
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(input.Credential)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid passkey response")
		return
	}
	credential, err := h.webauthn.CreateCredential(passkeyUser{handle: pending.WebAuthnHandle, name: pending.LoginName}, session, parsed)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey verification failed")
		return
	}
	credentialJSON, err := json.Marshal(credential)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete registration")
		return
	}
	codes, hashes, err := newRecoveryCodes(10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete registration")
		return
	}
	created, err := h.security.CompletePendingSignup(r.Context(), input.PendingID, clientHash[:], user.Passkey{CredentialID: credential.ID, Data: credentialJSON, Name: "First passkey"}, hashes)
	if errors.Is(err, user.ErrDisplayNameExists) {
		writeError(w, http.StatusConflict, "account username is already in use")
		return
	}
	if errors.Is(err, user.ErrChallengeExpired) {
		writeError(w, http.StatusGone, "registration expired; start again")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete registration")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"user": created, "recovery_codes": codes})
}

func newRecoveryCodes(count int) ([]string, [][]byte, error) {
	codes := make([]string, 0, count)
	hashes := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		code, err := randomURLToken(16)
		if err != nil {
			return nil, nil, err
		}
		codes = append(codes, code)
		hash := sha256.Sum256([]byte(code))
		hashes = append(hashes, hash[:])
	}
	return codes, hashes, nil
}
