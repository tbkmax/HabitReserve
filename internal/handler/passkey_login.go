package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"app/internal/user"
)

// PasskeyLoginBegin starts an account-bound WebAuthn assertion. The shared
// assertion helper returns the same response shape for unknown usernames.
func (h *AuthHandler) PasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	h.publicAssertionBegin(w, r, "passkey-login")
}

func (h *AuthHandler) PasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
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
	input.Username = strings.TrimSpace(input.Username)
	if err := validateUsername(input.Username); err != nil || input.ChallengeID == "" || len(input.Credential) == 0 {
		writeError(w, http.StatusBadRequest, "username, challenge, and passkey response are required")
		return
	}
	identity := loginIdentity(input.Username, "")
	if decision := h.abuse.guard.LoginAllowed(identity); !decision.Allowed {
		h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
		return
	}
	found, err := h.accounts.ByLoginName(r.Context(), input.Username)
	if err == nil {
		_, err = h.finishAssertion(r, found.ID, "passkey-login", nil, input.ChallengeID, input.Credential)
	}
	if err != nil {
		if decision := h.abuse.guard.LoginFailed(identity); !decision.Allowed {
			h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid passkey login")
		return
	}
	// Re-read the account after the assertion in case it was suspended or its
	// authorization version changed while the browser was using the passkey.
	found, err = h.accounts.ByID(r.Context(), found.ID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) || errors.Is(err, user.ErrSuspended) {
			writeError(w, http.StatusUnauthorized, "invalid passkey login")
		} else {
			writeError(w, http.StatusInternalServerError, "could not log in")
		}
		return
	}
	h.abuse.guard.LoginSucceeded(identity)
	w.Header().Set("Cache-Control", "no-store")
	h.completeLogin(w, r, found)
}
