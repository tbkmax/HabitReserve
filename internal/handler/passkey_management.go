package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	appauth "app/internal/auth"
	"app/internal/user"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

func (h *AuthHandler) Passkeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	keys, err := h.security.Passkeys(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load passkeys")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": keys})
}

func (h *AuthHandler) PasskeyAddBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id, sessionHash, ok := h.browserSecuritySession(w, r)
	if !ok {
		return
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.LoginIP, directClientKey(r)) {
		return
	}
	var input struct {
		CurrentPassword string `json:"current_password"`
		proofInput
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	identity, keys, err := h.passkeyIdentity(r, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start passkey setup")
		return
	}
	if len(keys) == 0 {
		found, err := h.accounts.ByID(r.Context(), id)
		if err != nil || !appauth.CheckPassword(found.PasswordHash, input.CurrentPassword) {
			writeError(w, http.StatusUnauthorized, "current password is incorrect")
			return
		}
	} else if err := h.consumeProof(r, id, "passkey-add", input.proofInput); err != nil {
		writeError(w, http.StatusForbidden, "recent passkey check or recovery code required")
		return
	}
	exclusions := make([]protocol.CredentialDescriptor, 0, len(identity.credentials))
	for _, credential := range identity.credentials {
		exclusions = append(exclusions, credential.Descriptor())
	}
	options, session, err := h.webauthn.BeginRegistration(identity, webauthn.WithRegistrationOrigin(h.webauthn.Config.RPOrigins[0]), webauthn.WithExclusions(exclusions))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start passkey setup")
		return
	}
	data, err := json.Marshal(session)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start passkey setup")
		return
	}
	challengeID := uuid.NewString()
	purpose := "passkey-add-ceremony"
	if len(keys) == 0 {
		purpose = "passkey-add-ceremony-initial"
	}
	err = h.security.CreateSecurityChallenge(r.Context(), user.SecurityChallenge{ID: challengeID, UserID: id, Purpose: purpose, Ceremony: data, SessionHash: sessionHash, ExpiresAt: session.Expires})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start passkey setup")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"challenge_id": challengeID, "options": options, "initial": len(keys) == 0})
}

func (h *AuthHandler) PasskeyAddFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id, sessionHash, ok := h.browserSecuritySession(w, r)
	if !ok {
		return
	}
	var input struct {
		ChallengeID string          `json:"challenge_id"`
		Name        string          `json:"name"`
		Initial     bool            `json:"initial"`
		Credential  json.RawMessage `json:"credential"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if len([]rune(input.Name)) > 80 {
		writeError(w, http.StatusBadRequest, "passkey name is too long")
		return
	}
	purpose := "passkey-add-ceremony"
	if input.Initial {
		purpose = "passkey-add-ceremony-initial"
	}
	challenge, err := h.security.TakeSecurityChallenge(r.Context(), input.ChallengeID, purpose, sessionHash)
	if err != nil || challenge.UserID != id {
		writeError(w, http.StatusGone, "passkey setup expired; start again")
		return
	}
	identity, existing, err := h.passkeyIdentity(r, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not finish passkey setup")
		return
	}
	if input.Initial && len(existing) != 0 {
		writeError(w, http.StatusConflict, "passkey setup changed; start again")
		return
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(challenge.Ceremony, &session); err != nil {
		writeError(w, http.StatusInternalServerError, "could not finish passkey setup")
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(input.Credential)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid passkey response")
		return
	}
	credential, err := h.webauthn.CreateCredential(identity, session, parsed)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey verification failed")
		return
	}
	data, err := json.Marshal(credential)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not finish passkey setup")
		return
	}
	var codes []string
	var codeHashes [][]byte
	if input.Initial {
		codes, codeHashes, err = newRecoveryCodes(10)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not finish passkey setup")
			return
		}
	}
	if err := h.security.AddPasskey(r.Context(), user.Passkey{UserID: id, CredentialID: credential.ID, Data: data, Name: input.Name, Initial: input.Initial}, codeHashes); err != nil {
		writeError(w, http.StatusConflict, "passkey could not be saved")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"recovery_codes": codes})
}

func (h *AuthHandler) PasskeyRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id, _, ok := h.browserSecuritySession(w, r)
	if !ok {
		return
	}
	var input struct {
		PasskeyID int64 `json:"passkey_id"`
		proofInput
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.PasskeyID < 1 {
		writeError(w, http.StatusBadRequest, "passkey_id is required")
		return
	}
	if err := h.consumeProof(r, id, "passkey-remove", input.proofInput); err != nil {
		writeError(w, http.StatusForbidden, "recent passkey check required")
		return
	}
	if err := h.security.RemovePasskey(r.Context(), id, input.PasskeyID); err != nil {
		if err == user.ErrForbidden {
			writeError(w, http.StatusConflict, "enroll and test another passkey first")
			return
		}
		writeError(w, http.StatusNotFound, "passkey not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) RegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id, _, ok := h.browserSecuritySession(w, r)
	if !ok {
		return
	}
	var input proofInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.consumeProof(r, id, "codes-regenerate", input); err != nil {
		writeError(w, http.StatusForbidden, "recent passkey check required")
		return
	}
	codes, hashes, err := newRecoveryCodes(10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not regenerate codes")
		return
	}
	if err := h.security.ReplaceRecoveryCodes(r.Context(), id, hashes); err != nil {
		writeError(w, http.StatusInternalServerError, "could not regenerate codes")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}
