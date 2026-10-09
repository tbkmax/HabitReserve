package admin

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/internal/abuse"
	appauth "app/internal/auth"
	"app/internal/requestinfo"
)

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	requestID := requestID()
	if decision := h.loginLimiter.Allow(h.loginPolicy, abuse.ClientIP(r)); !decision.Allowed {
		retryAfter := int(math.Ceil(decision.RetryAfter.Seconds()))
		if retryAfter < 1 {
			retryAfter = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
		w.Header().Set("Cache-Control", "no-store")
		h.auditLogin(r.Context(), nil, "", "failure", "rate limited", requestID)
		writeError(w, http.StatusTooManyRequests, "too many sign-in attempts; try again shortly")
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		h.auditLogin(r.Context(), nil, "", "failure", "invalid request body", requestID)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	administrator, err := h.sessionStore.AdministratorByEmail(r.Context(), input.Email)
	if errors.Is(err, ErrNotFound) {
		checkAdminDummyPassword(input.Password)
		h.auditLogin(r.Context(), nil, input.Email, "failure", "invalid credentials", requestID)
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if err == nil && !appauth.CheckPassword(administrator.PasswordHash, input.Password) {
		h.auditLogin(r.Context(), nil, input.Email, "failure", "invalid credentials", requestID)
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign in")
		return
	}
	if !Can(administrator.Role, CapSessionRead) {
		h.auditLogin(r.Context(), &administrator.ID, administrator.Email, "failure", "role denied", requestID)
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	token, err := randomToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign in")
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign in")
		return
	}
	expiresAt := time.Now().Add(h.sessionTTL)
	event := AuditEvent{ActorID: &administrator.ID, ActorLabel: administrator.Email, Action: "admin.login", TargetType: "admin_session", Result: "success", RequestID: requestID}
	if err := h.sessionStore.CreateSessionWithAudit(r.Context(), administrator.ID, hash(token), csrf, expiresAt, event); err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign in")
		return
	}
	h.setCookie(w, r, token, expiresAt)
	writeJSON(w, http.StatusOK, sessionResponse(administrator, csrf, expiresAt))
}

var (
	adminDummyPasswordOnce sync.Once
	adminDummyPasswordHash string
)

func checkAdminDummyPassword(password string) {
	adminDummyPasswordOnce.Do(func() {
		adminDummyPasswordHash, _ = appauth.HashPassword("dummy-admin-password-that-is-never-valid")
	})
	if adminDummyPasswordHash != "" {
		_ = appauth.CheckPassword(adminDummyPasswordHash, password)
	}
}

func (h *Handler) currentSession(w http.ResponseWriter, r *http.Request) {
	session, _ := r.Context().Value(sessionContextKey{}).(Session)
	writeJSON(w, http.StatusOK, sessionResponse(session.Administrator, session.CSRFToken, session.ExpiresAt))
}

func sessionResponse(administrator Administrator, csrf string, expiresAt time.Time) map[string]any {
	return map[string]any{"administrator": administrator, "csrf_token": csrf, "expires_at": expiresAt, "permissions": permissions(administrator.Role)}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if cookie, err := r.Cookie(adminCookieName); err == nil {
		event := AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "admin.logout", TargetType: "admin_session", Result: "success", RequestID: requestID()}
		if err := h.sessionStore.DeleteSessionWithAudit(r.Context(), hash(cookie.Value), event); err != nil {
			writeError(w, http.StatusInternalServerError, "could not sign out")
			return
		}
	}
	h.clearCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authenticateAPI(next http.Handler) http.Handler  { return h.authenticate(next, false) }
func (h *Handler) authenticatePage(next http.Handler) http.Handler { return h.authenticate(next, true) }

func (h *Handler) authenticate(next http.Handler, page bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(adminCookieName)
		if err != nil {
			h.unauthorized(w, r, page)
			return
		}
		session, err := h.sessionStore.SessionByToken(r.Context(), hash(cookie.Value))
		if err != nil {
			h.clearCookie(w, r)
			h.unauthorized(w, r, page)
			return
		}
		if time.Now().After(session.ExpiresAt) {
			h.clearCookie(w, r)
			h.unauthorized(w, r, page)
			return
		}
		ctx := context.WithValue(r.Context(), sessionContextKey{}, session)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := r.Context().Value(sessionContextKey{}).(Session)
		provided := r.Header.Get("X-Admin-CSRF")
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(session.CSRFToken)) != 1 {
			h.auditDenied(r, "csrf denied")
			writeError(w, http.StatusForbidden, "invalid CSRF token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) unauthorized(w http.ResponseWriter, r *http.Request, page bool) {
	if page {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	writeError(w, http.StatusUnauthorized, "admin session expired")
}

func (h *Handler) setCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: adminCookieName, Value: token, Path: "/", Expires: expires, HttpOnly: true, Secure: requestIsHTTPS(r), SameSite: http.SameSiteStrictMode})
}
func (h *Handler) clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: adminCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: requestIsHTTPS(r), SameSite: http.SameSiteStrictMode})
}

func (h *Handler) auditLogin(ctx context.Context, actorID *int64, label, result, reason, requestID string) {
	if err := h.auditStore.RecordAudit(ctx, AuditEvent{ActorID: actorID, ActorLabel: label, Action: "admin.login", TargetType: "admin_session", Result: result, Reason: reason, RequestID: requestID}); err != nil {
		slog.Error("could not record admin login audit", "request_id", requestID, "error", err)
	}
}

func (h *Handler) auditDeletionFailure(ctx context.Context, actor Administrator, targetID *int64, targetLabel, reason, requestID string) {
	if err := h.auditStore.RecordAudit(ctx, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "user.delete", TargetType: "user", TargetID: targetID, TargetLabel: targetLabel, Result: "failure", Reason: reason, RequestID: requestID}); err != nil {
		slog.Error("could not record failed admin deletion", "request_id", requestID, "error", err)
	}
}

func administratorFromContext(ctx context.Context) Administrator {
	return ctx.Value(sessionContextKey{}).(Session).Administrator
}

func (h *Handler) requireHTTPS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" || requestIsHTTPS(r) || (h.allowInsecureLocalHTTP && localBrowserHost(requestinfo.Host(r))) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusForbidden, "admin access requires HTTPS")
	})
}

func localBrowserHost(value string) bool {
	host := value
	if parsed, _, err := net.SplitHostPort(value); err == nil {
		host = parsed
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

func (h *Handler) requireCapability(capability Capability, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := administratorFromContext(r.Context())
		if !Can(actor.Role, capability) {
			h.auditDenied(r, "capability denied: "+string(capability))
			writeError(w, http.StatusForbidden, "permission denied")
			return
		}
		if sensitiveRead(capability) {
			event := AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: string(capability), TargetType: "admin_read", TargetLabel: r.URL.Path, Result: "success", RequestID: requestID()}
			if err := h.auditStore.RecordAudit(r.Context(), event); err != nil {
				writeError(w, http.StatusInternalServerError, "could not record access")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sensitiveRead(capability Capability) bool {
	switch capability {
	case CapUsersRead, CapUserDetailRead, CapDeletionPreview, CapAuditRead:
		return true
	}
	return false
}

func (h *Handler) auditDenied(r *http.Request, reason string) {
	actor := administratorFromContext(r.Context())
	event := AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "admin.access_denied", TargetType: "admin_route", TargetLabel: r.URL.Path, Result: "failure", Reason: reason, RequestID: requestID()}
	if err := h.auditStore.RecordAudit(r.Context(), event); err != nil {
		slog.Error("could not record denied admin access", "error", err)
	}
}
