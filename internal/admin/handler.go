package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/internal/abuse"
	"app/internal/accountcleanup"
	appauth "app/internal/auth"
)

const (
	adminCookieName = "timebank_admin_session"
	maxBody         = 1 << 20
)

type sessionContextKey struct{}

type Handler struct {
	store           Store
	sessionTTL      time.Duration
	deletionEnabled bool
	loginLimiter    *abuse.Guard
	loginPolicy     abuse.Limit
}

func NewHandler(store Store, sessionTTL time.Duration, deletionEnabled bool) *Handler {
	config := abuse.DefaultConfig()
	config.MaxEntries = 10_000
	policy := abuse.Limit{Name: "admin.login.ip", Requests: 5, Window: 5 * time.Minute, Burst: 5}
	return &Handler{store: store, sessionTTL: sessionTTL, deletionEnabled: deletionEnabled, loginLimiter: abuse.New(config), loginPolicy: policy}
}

func (h *Handler) Mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /api/session", h.login)
	mux.Handle("GET /api/session", h.authenticateAPI(http.HandlerFunc(h.currentSession)))
	mux.Handle("DELETE /api/session", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.logout))))
	mux.Handle("GET /api/users", h.authenticateAPI(http.HandlerFunc(h.users)))
	mux.Handle("GET /api/users/{id}/deletion-preview", h.authenticateAPI(http.HandlerFunc(h.deletionPreview)))
	mux.Handle("DELETE /api/users/{id}", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.deleteUser))))
	mux.Handle("GET /api/announcements", h.authenticateAPI(http.HandlerFunc(h.announcements)))
	mux.Handle("GET /api/account-cleanup/policy", h.authenticateAPI(http.HandlerFunc(h.accountPolicy)))
	mux.Handle("PUT /api/account-cleanup/policy", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.updateAccountPolicy))))
	mux.Handle("GET /api/account-cleanup/preview", h.authenticateAPI(http.HandlerFunc(h.accountCleanupPreview)))
	mux.Handle("GET /api/account-cleanup/whitelist", h.authenticateAPI(http.HandlerFunc(h.whitelist)))
	mux.Handle("POST /api/account-cleanup/whitelist", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.addWhitelist))))
	mux.Handle("DELETE /api/account-cleanup/whitelist/{id}", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.removeWhitelist))))
	mux.Handle("POST /api/announcements", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.createAnnouncement))))
	mux.Handle("POST /api/announcements/{id}/publish", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.publishAnnouncement))))
	mux.Handle("DELETE /api/announcements/{id}", h.authenticateAPI(h.requireCSRF(http.HandlerFunc(h.cancelAnnouncement))))
	for _, path := range []string{"/", "/overview", "/users", "/announcements", "/policies", "/jobs", "/audit"} {
		mux.Handle("GET "+path, h.authenticatePage(http.HandlerFunc(h.dashboardPage)))
	}
	mux.Handle("GET /admin-static/{name...}", adminStaticServer())
	return mux
}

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
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	administrator, err := h.store.AdministratorByEmail(r.Context(), input.Email)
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
	if err := h.store.CreateSession(r.Context(), administrator.ID, hash(token), csrf, expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign in")
		return
	}
	h.auditLogin(r.Context(), &administrator.ID, administrator.Email, "success", "", requestID)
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
	return map[string]any{"administrator": administrator, "csrf_token": csrf, "expires_at": expiresAt, "permissions": map[string]bool{"delete_users": administrator.CanDeleteUsers(), "manage_announcements": administrator.CanManageAnnouncements()}}
}

func (h *Handler) announcements(w http.ResponseWriter, r *http.Request) {
	values, err := h.store.Announcements(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load announcements")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcements": values})
}

func (h *Handler) accountPolicy(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.AccountPolicy(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account cleanup policy")
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) updateAccountPolicy(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanDeleteUsers() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	var input accountcleanup.Policy
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.InactivityDays < 30 || input.InactivityDays > 3650 {
		writeError(w, http.StatusBadRequest, "inactivity period must be between 30 and 3650 days")
		return
	}
	if err := h.store.UpdateAccountPolicy(r.Context(), actor, input, requestID()); err != nil {
		if errors.Is(err, ErrForbidden) {
			writeError(w, http.StatusForbidden, "permission denied")
		} else {
			writeError(w, http.StatusInternalServerError, "could not update account cleanup policy")
		}
		return
	}
	value, err := h.store.AccountPolicy(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account cleanup policy")
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) accountCleanupPreview(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.AccountCleanupPreview(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not preview account cleanup")
		return
	}
	writeJSON(w, http.StatusOK, value)
}
func (h *Handler) whitelist(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.Whitelist(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load account whitelist")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": value})
}

func (h *Handler) addWhitelist(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanDeleteUsers() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	var input struct {
		UserID int64  `json:"user_id"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.UserID < 1 || strings.TrimSpace(input.Reason) == "" {
		writeError(w, http.StatusBadRequest, "user_id and reason are required")
		return
	}
	err := h.store.AddWhitelist(r.Context(), actor, input.UserID, input.Reason, requestID())
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, ErrProtectedUser):
		writeError(w, http.StatusForbidden, "demo accounts are always protected")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) removeWhitelist(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanDeleteUsers() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	err = h.store.RemoveWhitelist(r.Context(), actor, id, requestID())
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "whitelist entry not found")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "could not remove whitelist entry")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) createAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanManageAnnouncements() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	var input struct {
		Body         string     `json:"body"`
		Status       string     `json:"status"`
		PublishAt    *time.Time `json:"publish_at"`
		ExpiresAt    *time.Time `json:"expires_at"`
		Confirmation string     `json:"confirmation"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Body = strings.TrimSpace(input.Body)
	if len([]rune(input.Body)) < 1 || len([]rune(input.Body)) > 2000 {
		writeError(w, http.StatusBadRequest, "message must be between 1 and 2000 characters")
		return
	}
	if input.Status != "draft" && input.Status != "scheduled" && input.Status != "published" {
		writeError(w, http.StatusBadRequest, "status must be draft, scheduled, or published")
		return
	}
	now := time.Now()
	if input.Status == "scheduled" && (input.PublishAt == nil || !input.PublishAt.After(now)) {
		writeError(w, http.StatusBadRequest, "scheduled announcements require a future publish time")
		return
	}
	if input.Status != "scheduled" {
		input.PublishAt = nil
	}
	if input.Status == "published" && input.Confirmation != "PUBLISH TO ALL" {
		writeError(w, http.StatusBadRequest, "type PUBLISH TO ALL to confirm")
		return
	}
	if input.ExpiresAt != nil {
		start := now
		if input.PublishAt != nil {
			start = *input.PublishAt
		}
		if !input.ExpiresAt.After(start) {
			writeError(w, http.StatusBadRequest, "expiry must be after publication")
			return
		}
	}
	reqID := requestID()
	value, err := h.store.CreateAnnouncement(r.Context(), actor, AnnouncementInput{Body: input.Body, Status: input.Status, PublishAt: input.PublishAt, ExpiresAt: input.ExpiresAt}, reqID)
	if errors.Is(err, ErrForbidden) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if err != nil {
		slog.Error("could not create system announcement", "request_id", reqID, "error", err)
		writeError(w, http.StatusInternalServerError, "could not create announcement")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"announcement": value})
}

func (h *Handler) cancelAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanManageAnnouncements() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid announcement id")
		return
	}
	err = h.store.CancelAnnouncement(r.Context(), actor, id, requestID())
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "announcement not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not cancel announcement")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

func (h *Handler) publishAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor := administratorFromContext(r.Context())
	if !actor.CanManageAnnouncements() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid announcement id")
		return
	}
	var input struct {
		Confirmation string `json:"confirmation"`
	}
	if err := decodeJSON(w, r, &input); err != nil || input.Confirmation != "PUBLISH TO ALL" {
		writeError(w, http.StatusBadRequest, "type PUBLISH TO ALL to confirm")
		return
	}
	err = h.store.PublishAnnouncement(r.Context(), actor, id, requestID())
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "draft announcement not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not publish announcement")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "published"})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(adminCookieName); err == nil {
		_ = h.store.DeleteSession(r.Context(), hash(cookie.Value))
	}
	h.clearCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) users(w http.ResponseWriter, r *http.Request) {
	page := positiveInt(r.URL.Query().Get("page"), 1)
	pageSize := positiveInt(r.URL.Query().Get("page_size"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	sort := r.URL.Query().Get("sort")
	if sort != "id" && sort != "created" && sort != "status" {
		sort = "created"
	}
	direction := strings.ToLower(r.URL.Query().Get("direction"))
	if direction != "asc" && direction != "desc" {
		direction = "desc"
	}
	result, err := h.store.Users(r.Context(), r.URL.Query().Get("search"), page, pageSize, sort, direction)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load users")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) deletionPreview(w http.ResponseWriter, r *http.Request) {
	administrator := administratorFromContext(r.Context())
	if !administrator.CanDeleteUsers() {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	preview, err := h.store.DeletionPreview(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not preview deletion")
		return
	}
	preview.DeletionEnabled = h.deletionEnabled
	writeJSON(w, http.StatusOK, preview)
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	administrator := administratorFromContext(r.Context())
	requestID := requestID()
	if !administrator.CanDeleteUsers() {
		h.auditDeletionFailure(r.Context(), administrator, nil, "", "permission denied", requestID)
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if !h.deletionEnabled {
		h.auditDeletionFailure(r.Context(), administrator, nil, "", "disabled by deployment policy", requestID)
		writeError(w, http.StatusServiceUnavailable, "permanent deletion is disabled by deployment policy")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		h.auditDeletionFailure(r.Context(), administrator, nil, "", "invalid user id", requestID)
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	var input struct {
		Username string `json:"username"`
		Reason   string `json:"reason"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		h.auditDeletionFailure(r.Context(), administrator, &id, "", "invalid request body", requestID)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Username == "" || len(input.Reason) < 8 || len(input.Reason) > 500 || input.Password == "" {
		h.auditDeletionFailure(r.Context(), administrator, &id, input.Username, "validation failed", requestID)
		writeError(w, http.StatusBadRequest, "username, administrator password, and a reason of 8 to 500 characters are required")
		return
	}
	if !appauth.CheckPassword(administrator.PasswordHash, input.Password) {
		h.auditDeletionFailure(r.Context(), administrator, &id, input.Username, input.Reason, requestID)
		writeError(w, http.StatusUnauthorized, "administrator password is incorrect")
		return
	}
	err = h.store.DeleteUser(r.Context(), administrator, id, input.Username, input.Reason, requestID)
	if err != nil {
		h.auditDeletionFailure(r.Context(), administrator, &id, input.Username, input.Reason, requestID)
	}
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, ErrConfirmation):
		writeError(w, http.StatusBadRequest, "username does not match")
	case errors.Is(err, ErrProtectedUser):
		writeError(w, http.StatusForbidden, "protected demo accounts cannot be deleted")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "permission denied")
	case err != nil:
		slog.Error("admin deletion failed", "request_id", requestID, "error", err)
		writeError(w, http.StatusInternalServerError, "could not delete user")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"status": "completed", "request_id": requestID})
	}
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
		session, err := h.store.SessionByToken(r.Context(), hash(cookie.Value))
		if err != nil {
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
	if err := h.store.RecordAudit(ctx, AuditEvent{ActorID: actorID, ActorLabel: label, Action: "admin.login", TargetType: "admin_session", Result: result, Reason: reason, RequestID: requestID}); err != nil {
		slog.Error("could not record admin login audit", "request_id", requestID, "error", err)
	}
}

func (h *Handler) auditDeletionFailure(ctx context.Context, actor Administrator, targetID *int64, targetLabel, reason, requestID string) {
	if err := h.store.RecordAudit(ctx, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "user.delete", TargetType: "user", TargetID: targetID, TargetLabel: targetLabel, Result: "failure", Reason: reason, RequestID: requestID}); err != nil {
		slog.Error("could not record failed admin deletion", "request_id", requestID, "error", err)
	}
}

func administratorFromContext(ctx context.Context) Administrator {
	return ctx.Value(sessionContextKey{}).(Session).Administrator
}
func positiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}
func hash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}
func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
func requestID() string {
	value, err := randomToken()
	if err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return value[:24]
}
func requestIsHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return errors.New("request body must be valid JSON")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
