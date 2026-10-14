package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	appauth "app/internal/auth"
	"app/internal/user"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

func (h *AuthHandler) passkeyIdentity(r *http.Request, id int64) (passkeyUser, []user.Passkey, error) {
	found, err := h.accounts.ByID(r.Context(), id)
	if err != nil {
		return passkeyUser{}, nil, err
	}
	keys, err := h.security.Passkeys(r.Context(), id)
	if err != nil {
		return passkeyUser{}, nil, err
	}
	credentials := make([]webauthn.Credential, 0, len(keys))
	for _, key := range keys {
		var credential webauthn.Credential
		if err := json.Unmarshal(key.Data, &credential); err != nil {
			return passkeyUser{}, nil, err
		}
		credentials = append(credentials, credential)
	}
	return passkeyUser{handle: found.WebAuthnHandle, name: found.LoginName, credentials: credentials}, keys, nil
}

func (h *AuthHandler) beginAssertion(r *http.Request, id int64, purpose string, sessionHash []byte) (string, *protocol.CredentialAssertion, error) {
	identity, _, err := h.passkeyIdentity(r, id)
	if err != nil {
		return "", nil, err
	}
	if len(identity.credentials) == 0 {
		return "", nil, user.ErrNotFound
	}
	options, session, err := h.webauthn.BeginLogin(identity, webauthn.WithLoginOrigin(h.webauthn.Config.RPOrigins[0]), webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", nil, err
	}
	ceremony, err := json.Marshal(session)
	if err != nil {
		return "", nil, err
	}
	challengeID := uuid.NewString()
	err = h.security.CreateSecurityChallenge(r.Context(), user.SecurityChallenge{ID: challengeID, UserID: id, Purpose: purpose, Ceremony: ceremony, SessionHash: sessionHash, ExpiresAt: session.Expires})
	return challengeID, options, err
}

func (h *AuthHandler) finishAssertion(r *http.Request, id int64, purpose string, sessionHash []byte, challengeID string, response json.RawMessage) (int64, error) {
	challenge, err := h.security.TakeSecurityChallenge(r.Context(), challengeID, purpose, sessionHash)
	if err != nil {
		logPasskeyAssertionFailure(purpose, "challenge", err)
		return 0, user.ErrRecoveryInvalid
	}
	if challenge.UserID != id {
		logPasskeyAssertionFailure(purpose, "account", nil)
		return 0, user.ErrRecoveryInvalid
	}
	identity, keys, err := h.passkeyIdentity(r, id)
	if err != nil {
		logPasskeyAssertionFailure(purpose, "credential_load", err)
		return 0, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(challenge.Ceremony, &session); err != nil {
		logPasskeyAssertionFailure(purpose, "session_decode", err)
		return 0, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		logPasskeyAssertionFailure(purpose, "response_parse", err)
		return 0, user.ErrRecoveryInvalid
	}
	credential, err := h.webauthn.ValidateLogin(identity, session, parsed)
	if err != nil {
		logPasskeyAssertionFailure(purpose, "verification", err)
		return 0, user.ErrRecoveryInvalid
	}
	for _, key := range keys {
		if bytes.Equal(key.CredentialID, credential.ID) {
			data, err := json.Marshal(credential)
			if err != nil {
				logPasskeyAssertionFailure(purpose, "credential_encode", err)
				return 0, err
			}
			key.Data = data
			if err := h.security.UpdatePasskey(r.Context(), key); err != nil {
				logPasskeyAssertionFailure(purpose, "credential_update", err)
				return 0, err
			}
			return key.ID, nil
		}
	}
	logPasskeyAssertionFailure(purpose, "credential_match", nil)
	return 0, user.ErrRecoveryInvalid
}

// Keep proof and credential bytes out of logs. WebAuthn's protocol error
// details are fixed verification descriptions, useful for diagnosing a failed
// assertion without exposing the response to a browser or an operator.
func logPasskeyAssertionFailure(purpose, stage string, err error) {
	if errors.Is(err, user.ErrChallengeExpired) {
		slog.Warn("passkey assertion failed", "purpose", purpose, "stage", stage, "error_type", "expired_or_used")
		return
	}
	var protocolErr *protocol.Error
	if errors.As(err, &protocolErr) {
		reason := protocolErr.Details
		if protocolErr.Type == "verification_error" && reason == "Error validating the authenticator response" {
			switch {
			case strings.HasPrefix(protocolErr.DevInfo, "RP Hash mismatch"):
				reason = "rp_id_mismatch"
			case strings.HasPrefix(protocolErr.DevInfo, "User presence required"):
				reason = "user_presence_missing"
			case strings.HasPrefix(protocolErr.DevInfo, "User verification required"):
				reason = "user_verification_missing"
			}
		}
		slog.Warn("passkey assertion failed", "purpose", purpose, "stage", stage,
			"error_type", protocolErr.Type, "reason", reason)
		return
	}
	if err != nil {
		slog.Warn("passkey assertion failed", "purpose", purpose, "stage", stage, "error_type", "internal")
		return
	}
	slog.Warn("passkey assertion failed", "purpose", purpose, "stage", stage)
}

func (h *AuthHandler) RecoveryBegin(w http.ResponseWriter, r *http.Request) {
	h.publicAssertionBegin(w, r, "password-recovery")
}

func (h *AuthHandler) publicAssertionBegin(w http.ResponseWriter, r *http.Request, purpose string) {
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
	if !h.abuse.allowAPI(w, r, h.abuse.config.LoginIP, directClientKey(r)) {
		return
	}
	var input struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if err := validateUsername(input.Username); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id := uuid.NewString()
	found, err := h.accounts.ByLoginName(r.Context(), input.Username)
	if err == nil {
		if actualID, options, beginErr := h.beginAssertion(r, found.ID, purpose, nil); beginErr == nil {
			padRecoveryOptions(options)
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, map[string]any{"challenge_id": actualID, "options": options})
			return
		}
	}
	// Return the same response shape for missing and password-only accounts.
	handle := make([]byte, 32)
	credentialID := make([]byte, 32)
	_, _ = rand.Read(handle)
	_, _ = rand.Read(credentialID)
	dummy := passkeyUser{handle: handle, name: "account", credentials: []webauthn.Credential{{ID: credentialID}}}
	options, _, err := h.webauthn.BeginLogin(dummy, webauthn.WithLoginOrigin(h.webauthn.Config.RPOrigins[0]), webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start passkey check")
		return
	}
	padRecoveryOptions(options)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"challenge_id": id, "options": options})
}

// Pad the browser-facing allow list, while the stored ceremony keeps only the
// real credential IDs. This keeps begin responses the same shape for unknown
// usernames and accounts with one or several passkeys.
func padRecoveryOptions(options *protocol.CredentialAssertion) {
	for len(options.Response.AllowedCredentials) < 8 {
		id := make([]byte, 32)
		if _, err := rand.Read(id); err != nil {
			return
		}
		options.Response.AllowedCredentials = append(options.Response.AllowedCredentials,
			protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: id})
	}
}

func (h *AuthHandler) RecoveryFinish(w http.ResponseWriter, r *http.Request) {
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
	if !h.abuse.allowAPI(w, r, h.abuse.config.LoginIP, directClientKey(r)) {
		return
	}
	var input struct {
		Username    string          `json:"username"`
		ChallengeID string          `json:"challenge_id"`
		Credential  json.RawMessage `json:"credential"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	found, err := h.accounts.ByLoginName(r.Context(), strings.TrimSpace(input.Username))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid recovery proof")
		return
	}
	if _, err = h.finishAssertion(r, found.ID, "password-recovery", nil, input.ChallengeID, input.Credential); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid recovery proof")
		return
	}
	secret, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete recovery")
		return
	}
	hash := sha256.Sum256([]byte(secret))
	id := uuid.NewString()
	if err := h.security.CreateSecurityChallenge(r.Context(), user.SecurityChallenge{ID: id, UserID: found.ID, Purpose: "password-reset-grant", SecretHash: hash[:], ExpiresAt: time.Now().Add(5 * time.Minute)}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete recovery")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"grant_id": id, "reset_token": secret})
}

func (h *AuthHandler) RecoveryReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !requireBrowserMutation(w, r) {
		return
	}
	if !requestIsHTTPS(r) {
		writeError(w, http.StatusForbidden, "recovery requires HTTPS")
		return
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.LoginIP, directClientKey(r)) {
		return
	}
	var input struct {
		Username             string `json:"username"`
		RecoveryCode         string `json:"recovery_code"`
		GrantID              string `json:"grant_id"`
		ResetToken           string `json:"reset_token"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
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
	if (input.RecoveryCode == "") == (input.ResetToken == "") {
		writeError(w, http.StatusBadRequest, "provide one recovery proof")
		return
	}
	hash, err := appauth.HashPassword(input.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not reset password")
		return
	}
	if input.RecoveryCode != "" {
		codeHash := sha256.Sum256([]byte(strings.TrimSpace(input.RecoveryCode)))
		err = h.security.ResetPasswordWithCode(r.Context(), strings.TrimSpace(input.Username), codeHash[:], hash)
	} else {
		secretHash := sha256.Sum256([]byte(input.ResetToken))
		err = h.security.ResetPasswordWithGrant(r.Context(), input.GrantID, secretHash[:], hash)
	}
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid recovery proof")
		return
	}
	h.clearSessionCookies(w, r)
	w.WriteHeader(http.StatusNoContent)
}
