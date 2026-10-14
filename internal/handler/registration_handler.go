package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	appauth "app/internal/auth"
	"app/internal/user"
)

func (h *AuthHandler) RegisterPage(w http.ResponseWriter, r *http.Request) {
	notice := "An administrator controls automatic deletion of inactive accounts."
	if h.retentionPolicy != nil {
		if policy, err := h.retentionPolicy.AccountCleanupPolicy(r.Context()); err == nil {
			switch {
			case !policy.Enabled:
				notice = "Automatic deletion of inactive accounts is currently off. An administrator can change this setting."
			case policy.InactivityDays > 0:
				notice = fmt.Sprintf("Accounts inactive for <strong class=\"auth-retention-days\">%d days</strong> may be automatically deleted. An administrator can change this period.", policy.InactivityDays)
			}
		}
	}
	servePageWithReplacements(w, r, "register.html", "", map[string]string{"ACCOUNT_RETENTION_NOTICE": notice})
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !requireBrowserMutation(w, r) {
		return
	}
	if h.passkeySignupRequired {
		writeError(w, http.StatusConflict, "passkey registration is required; use /api/register/begin")
		return
	}
	client := directClientKey(r)
	if !h.abuse.allowAPI(w, r, h.abuse.config.Registration, client) || !h.abuse.allowAPI(w, r, h.abuse.config.RegistrationDaily, client) {
		return
	}
	var input credentials
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Username = strings.TrimSpace(input.Username)
	if err := validateEmail(input.Email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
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
	initial := user.TimeBankInitial{Mode: "idle"}
	if input.TimeBank != nil {
		initial = user.TimeBankInitial{
			BalanceSeconds: input.TimeBank.BalanceSeconds, Mode: input.TimeBank.Mode,
			BalanceMilliseconds:    input.TimeBank.BalanceMilliseconds,
			ActivityMode:           input.TimeBank.ActivityMode,
			ActivityElapsedSeconds: input.TimeBank.ActivityElapsedSeconds,
			ActivityMilliseconds:   input.TimeBank.ActivityMilliseconds,
			Sessions:               input.TimeBank.Sessions,
		}
		if err := validateInitialTimeBank(initial); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	hash, err := appauth.HashPassword(input.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not register user")
		return
	}
	created, err := h.accounts.Create(r.Context(), input.Email, input.Username, hash, initial)
	if errors.Is(err, user.ErrEmailExists) {
		writeError(w, http.StatusConflict, "email already exists")
		return
	}
	if errors.Is(err, user.ErrDisplayNameExists) {
		writeError(w, http.StatusConflict, "username is already in use")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not register user")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": created})
}
