package handler

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"app/internal/user"

	"github.com/google/uuid"
)

var stepUpPurposes = map[string]bool{
	"password-change": true, "username-change": true, "passkey-add": true,
	"passkey-remove": true, "codes-regenerate": true, "self-delete": true,
}

type proofInput struct {
	ProofID    string `json:"proof_id"`
	ProofToken string `json:"proof_token"`
}

func (h *AuthHandler) browserSecuritySession(w http.ResponseWriter, r *http.Request) (int64, []byte, bool) {
	if h.webauthn == nil || !requestIsHTTPS(r) {
		writeError(w, http.StatusForbidden, "passkeys require HTTPS")
		return 0, nil, false
	}
	if !requireBrowserMutation(w, r) {
		return 0, nil, false
	}
	token, source, err := h.requestCredential(r)
	if err != nil || source != credentialCookie {
		writeError(w, http.StatusForbidden, "browser session required")
		return 0, nil, false
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return 0, nil, false
	}
	hash := sha256.Sum256([]byte(token))
	return id, hash[:], true
}

func (h *AuthHandler) StepUpBegin(w http.ResponseWriter, r *http.Request) {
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
		Purpose string `json:"purpose"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !stepUpPurposes[input.Purpose] {
		writeError(w, http.StatusBadRequest, "invalid security purpose")
		return
	}
	challengeID, options, err := h.beginAssertion(r, id, "stepup-assert:"+input.Purpose, sessionHash)
	if err != nil {
		writeError(w, http.StatusPreconditionRequired, "enroll a passkey before this security action")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"challenge_id": challengeID, "options": options})
}

func (h *AuthHandler) StepUpFinish(w http.ResponseWriter, r *http.Request) {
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
		Purpose     string          `json:"purpose"`
		ChallengeID string          `json:"challenge_id"`
		Credential  json.RawMessage `json:"credential"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !stepUpPurposes[input.Purpose] {
		writeError(w, http.StatusBadRequest, "invalid security purpose")
		return
	}
	if _, err := h.finishAssertion(r, id, "stepup-assert:"+input.Purpose, sessionHash, input.ChallengeID, input.Credential); err != nil {
		writeError(w, http.StatusUnauthorized, "passkey check failed")
		return
	}
	h.issueStepUp(w, r, id, sessionHash, input.Purpose)
}

func (h *AuthHandler) RecoverManagement(w http.ResponseWriter, r *http.Request) {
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
		RecoveryCode string `json:"recovery_code"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	codeHash := sha256.Sum256([]byte(strings.TrimSpace(input.RecoveryCode)))
	secret, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete security check")
		return
	}
	secretHash := sha256.Sum256([]byte(secret))
	proofID := uuid.NewString()
	proof := user.SecurityChallenge{ID: proofID, UserID: id, Purpose: "stepup:passkey-add",
		SessionHash: sessionHash, SecretHash: secretHash[:], ExpiresAt: time.Now().Add(5 * time.Minute)}
	if err := h.security.RedeemRecoveryCodeForPasskeyAdd(r.Context(), id, codeHash[:], proof); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid recovery code")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"proof_id": proofID, "proof_token": secret})
}

func (h *AuthHandler) issueStepUp(w http.ResponseWriter, r *http.Request, id int64, sessionHash []byte, purpose string) {
	secret, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete security check")
		return
	}
	secretHash := sha256.Sum256([]byte(secret))
	proofID := uuid.NewString()
	err = h.security.CreateSecurityChallenge(r.Context(), user.SecurityChallenge{ID: proofID, UserID: id, Purpose: "stepup:" + purpose,
		SessionHash: sessionHash, SecretHash: secretHash[:], ExpiresAt: time.Now().Add(5 * time.Minute)})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not complete security check")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"proof_id": proofID, "proof_token": secret})
}

func (h *AuthHandler) consumeProof(r *http.Request, id int64, purpose string, proof proofInput) error {
	if proof.ProofID == "" || proof.ProofToken == "" {
		return user.ErrRecoveryInvalid
	}
	token, source, err := h.requestCredential(r)
	if err != nil || source != credentialCookie {
		return user.ErrRecoveryInvalid
	}
	sessionHash := sha256.Sum256([]byte(token))
	secretHash := sha256.Sum256([]byte(proof.ProofToken))
	return h.security.ConsumeStepUp(r.Context(), id, proof.ProofID, secretHash[:], sessionHash[:], purpose)
}
