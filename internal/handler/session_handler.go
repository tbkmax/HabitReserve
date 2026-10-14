package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	appauth "app/internal/auth"
	"app/internal/requestinfo"
	"app/internal/user"
)

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !requireBrowserMutation(w, r) {
		return
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.LoginIP, directClientKey(r)) {
		return
	}
	var input credentials
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Username = strings.TrimSpace(input.Username)
	legacyEmail := input.Email != "" && input.Username == ""
	if legacyEmail && h.passkeySignupRequired {
		writeError(w, http.StatusBadRequest, "enter an account username")
		return
	}
	if (input.Email == "") == (input.Username == "") {
		writeError(w, http.StatusBadRequest, "enter an account username or existing account email")
		return
	}
	identity := loginIdentity(input.Username, input.Email)
	if decision := h.abuse.guard.LoginAllowed(identity); !decision.Allowed {
		h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
		return
	}
	var found user.User
	var err error
	if legacyEmail {
		found, err = h.accounts.ByEmail(r.Context(), input.Email)
	} else {
		found, err = h.accounts.ByLoginName(r.Context(), input.Username)
	}
	if errors.Is(err, user.ErrNotFound) || errors.Is(err, user.ErrSuspended) {
		checkDummyPassword(input.Password)
		decision := h.abuse.guard.LoginFailed(identity)
		if !decision.Allowed {
			h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not log in")
		return
	}
	if !appauth.CheckPassword(found.PasswordHash, input.Password) {
		decision := h.abuse.guard.LoginFailed(identity)
		if !decision.Allowed {
			h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	h.abuse.guard.LoginSucceeded(identity)
	h.completeLogin(w, r, found)
}

func loginIdentity(username, email string) string {
	return privateKey(strings.ToLower(username) + "\x00" + email)
}

func (h *AuthHandler) completeLogin(w http.ResponseWriter, r *http.Request, found user.User) {
	token, err := h.tokens.CreateVersion(found.ID, found.AuthVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not log in")
		return
	}
	if err := h.accounts.RecordActivity(r.Context(), found.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not log in")
		return
	}
	h.setSessionCookies(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": found})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	token, source, tokenErr := h.requestCredential(r)
	if source == credentialCookie && !h.requireCSRF(w, r, token) {
		return
	}
	h.clearSessionCookies(w, r)
	if tokenErr == nil {
		if claims, err := h.tokens.Parse(token); err == nil {
			if found, lookupErr := h.accounts.ByID(r.Context(), claims.UserID); lookupErr == nil && found.AuthVersion == claims.Version {
				if err := h.presence.EndAllPresence(r.Context(), claims.UserID); err != nil && !errors.Is(err, user.ErrNotFound) {
					writeError(w, http.StatusInternalServerError, "could not log out")
					return
				}
				h.publishFriendPresence(r.Context(), claims.UserID, false)
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: requestIsHTTPS(r), SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: csrfCookieName, Value: "", Path: "/", MaxAge: -1,
		Secure: requestIsHTTPS(r), SameSite: http.SameSiteStrictMode,
	})
}

func (h *AuthHandler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, source, err := h.requestCredential(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		claims, err := h.tokens.Parse(token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		if source == credentialCookie && isUnsafeMethod(r.Method) && !h.requireCSRF(w, r, token) {
			return
		}
		found, err := h.accounts.ByID(r.Context(), claims.UserID)
		if err != nil {
			if errors.Is(err, user.ErrNotFound) || errors.Is(err, user.ErrSuspended) {
				writeError(w, http.StatusUnauthorized, "account unavailable")
				return
			}
			writeError(w, http.StatusInternalServerError, "could not authenticate user")
			return
		}
		if claims.Version != found.AuthVersion {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), userIDContextKey{}, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *AuthHandler) optionalUserID(r *http.Request) (int64, bool) {
	token, err := h.requestToken(r)
	if err != nil {
		return 0, false
	}
	claims, err := h.tokens.Parse(token)
	if err != nil {
		return 0, false
	}
	found, err := h.accounts.ByID(r.Context(), claims.UserID)
	if err != nil || found.AuthVersion != claims.Version {
		return 0, false
	}
	return claims.UserID, true
}

func (h *AuthHandler) requestToken(r *http.Request) (string, error) {
	token, _, err := h.requestCredential(r)
	return token, err
}

func (h *AuthHandler) requestCredential(r *http.Request) (string, credentialSource, error) {
	if r.Header.Get("Authorization") != "" {
		token, err := appauth.BearerToken(r.Header.Get("Authorization"))
		return token, credentialBearer, err
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", credentialNone, appauth.ErrInvalidToken
	}
	return cookie.Value, credentialCookie, nil
}

func (h *AuthHandler) setSessionCookies(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: token, Path: "/",
		MaxAge: int(h.tokens.TTL().Seconds()), HttpOnly: true,
		Secure: requestIsHTTPS(r), SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: csrfCookieName, Value: h.tokens.CSRFToken(token), Path: "/",
		MaxAge: int(h.tokens.TTL().Seconds()), Secure: requestIsHTTPS(r), SameSite: http.SameSiteStrictMode,
	})
}

func (h *AuthHandler) requireCSRF(w http.ResponseWriter, r *http.Request, sessionToken string) bool {
	w.Header().Add("Vary", "Sec-Fetch-Site")
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		writeError(w, http.StatusForbidden, "invalid CSRF token")
		return false
	}
	csrfCookie, err := r.Cookie(csrfCookieName)
	provided := strings.TrimSpace(r.Header.Get(csrfHeaderName))
	if err != nil || !h.tokens.ValidCSRFToken(sessionToken, csrfCookie.Value) || !h.tokens.ValidCSRFToken(sessionToken, provided) {
		writeError(w, http.StatusForbidden, "invalid CSRF token")
		return false
	}
	return true
}

func requireBrowserMutation(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Add("Vary", "Sec-Fetch-Site")
	if r.Header.Get(browserRequestHeader) != "1" || strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		writeError(w, http.StatusForbidden, "same-origin browser request required")
		return false
	}
	return true
}

func isUnsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func requestIsHTTPS(r *http.Request) bool {
	return requestinfo.IsHTTPS(r)
}

type userIDContextKey struct{}
