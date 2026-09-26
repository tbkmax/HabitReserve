package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/accountcleanup"
	appauth "app/internal/auth"
	"app/internal/user"
)

const (
	maxJSONBody          = 1 << 20
	sessionCookieName    = "timebank_session"
	csrfCookieName       = "timebank_csrf"
	csrfHeaderName       = "X-CSRF-Token"
	browserRequestHeader = "X-TimeBank-Browser"
)

type credentialSource uint8

const (
	credentialNone credentialSource = iota
	credentialCookie
	credentialBearer
)

type AuthHandler struct {
	users          user.Store
	tokens         *appauth.TokenManager
	timeBankEvents *timeBankEventHub
	friendEvents   *friendEventHub
	rankingEvents  *rankingEventHub
	dmEvents       *directMessageEventHub
	desktopAuth    *desktopAuthorizationCodes
	abuse          *AbuseProtection
}

func (h *AuthHandler) RegisterPage(w http.ResponseWriter, r *http.Request) {
	notice := "Accounts inactive for 30 days may be automatically deleted. This period can be changed by an administrator."
	if reader, ok := h.users.(interface {
		AccountCleanupPolicy(context.Context) (accountcleanup.Policy, error)
	}); ok {
		if policy, err := reader.AccountCleanupPolicy(r.Context()); err == nil && policy.InactivityDays > 60 {
			notice = "Accounts may be automatically deleted after a period of inactivity set by the administrator."
		}
	}
	servePageWithReplacements(w, r, "register.html", "", map[string]string{"ACCOUNT_RETENTION_NOTICE": notice})
}

func NewAuthHandler(users user.Store, tokens *appauth.TokenManager, protections ...*AbuseProtection) *AuthHandler {
	protection := defaultAbuseProtection()
	if len(protections) > 0 && protections[0] != nil {
		protection = protections[0]
	}
	return &AuthHandler{users: users, tokens: tokens, timeBankEvents: newTimeBankEventHub(), friendEvents: newFriendEventHub(), rankingEvents: newRankingEventHub(), dmEvents: newDirectMessageEventHub(), desktopAuth: newDesktopAuthorizationCodes(), abuse: protection}
}

type credentials struct {
	Email                string `json:"email"`
	Username             string `json:"username"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	TimeBank             *struct {
		BalanceSeconds         int64                  `json:"balance_seconds"`
		Mode                   string                 `json:"mode"`
		ActivityMode           string                 `json:"activity_mode"`
		ActivityElapsedSeconds int64                  `json:"activity_elapsed_seconds"`
		Sessions               []user.TimeBankSession `json:"sessions,omitempty"`
	} `json:"time_bank,omitempty"`
}

var accentColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var presenceClientIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !requireBrowserMutation(w, r) {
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
			ActivityMode:           input.TimeBank.ActivityMode,
			ActivityElapsedSeconds: input.TimeBank.ActivityElapsedSeconds,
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
	created, err := h.users.Create(r.Context(), input.Email, input.Username, hash, initial)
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

func (h *AuthHandler) TimeBank(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		state, err := h.users.TimeBank(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load time bank")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"time_bank": state})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Action                     string     `json:"action"`
		ClientActionAt             *time.Time `json:"client_action_at,omitempty"`
		ExpectedVersion            *int64     `json:"expected_version,omitempty"`
		LegacyClientElapsedSeconds *int64     `json:"client_elapsed_seconds,omitempty"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if input.Action != "work" && input.Action != "play" && input.Action != "stop" && input.Action != "reset_activity" {
		writeError(w, http.StatusBadRequest, "action must be work, play, stop, or reset_activity")
		return
	}
	if input.ExpectedVersion != nil && *input.ExpectedVersion < 0 {
		writeError(w, http.StatusBadRequest, "expected version must not be negative")
		return
	}
	state, err := h.users.ApplyTimeBankAction(r.Context(), id, user.TimeBankAction{
		Name: input.Action, ClientActionAt: input.ClientActionAt, ExpectedVersion: input.ExpectedVersion,
	})
	if errors.Is(err, user.ErrTimeBankConflict) {
		writeError(w, http.StatusConflict, "time bank changed on another client; reload and try again")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update time bank")
		return
	}
	h.timeBankEvents.publish(id, state)
	h.publishFriendProgress(r.Context(), id, state)
	h.rankingEvents.publish()
	writeJSON(w, http.StatusOK, map[string]any{"time_bank": state})
}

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
	identity := privateKey(input.Email)
	if decision := h.abuse.guard.LoginAllowed(identity); !decision.Allowed {
		h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
		return
	}
	found, err := h.users.ByEmail(r.Context(), input.Email)
	if errors.Is(err, user.ErrNotFound) {
		checkDummyPassword(input.Password)
		decision := h.abuse.guard.LoginFailed(identity)
		if !decision.Allowed {
			h.abuse.denyAPI(w, r, "login.identity", decision.RetryAfter)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid email or password")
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
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	h.abuse.guard.LoginSucceeded(identity)
	token, err := h.tokens.Create(found.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not log in")
		return
	}
	if err := h.users.RecordActivity(r.Context(), found.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not log in")
		return
	}
	h.setSessionCookies(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": found})
}

func (h *AuthHandler) Presence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	clientID := r.URL.Query().Get("client_id")
	leaving := strings.HasSuffix(r.URL.Path, "/leave")
	if !leaving {
		var input struct {
			ClientID string `json:"client_id"`
		}
		if err := decodeJSON(w, r, &input); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		clientID = input.ClientID
	}
	if !presenceClientIDPattern.MatchString(clientID) {
		writeError(w, http.StatusBadRequest, "invalid presence client")
		return
	}
	var err error
	if leaving {
		err = h.users.EndPresence(r.Context(), id, clientID)
	} else {
		err = h.users.HeartbeatPresence(r.Context(), id, clientID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update presence")
		return
	}
	online := true
	if leaving {
		online, err = h.users.IsOnline(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not update presence")
			return
		}
	}
	h.publishFriendPresence(r.Context(), id, online)
	w.WriteHeader(http.StatusNoContent)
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
			if err := h.users.EndAllPresence(r.Context(), claims.UserID); err != nil && !errors.Is(err, user.ErrNotFound) {
				writeError(w, http.StatusInternalServerError, "could not log out")
				return
			}
			h.publishFriendPresence(r.Context(), claims.UserID, false)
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
		if _, err := h.users.ByID(r.Context(), claims.UserID); err != nil {
			if errors.Is(err, user.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "user no longer exists")
				return
			}
			writeError(w, http.StatusInternalServerError, "could not authenticate user")
			return
		}
		ctx := context.WithValue(r.Context(), userIDContextKey{}, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	found, err := h.users.ByID(r.Context(), id)
	if errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "user no longer exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load user")
		return
	}
	profile, err := h.users.ProfileByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	result := map[string]any{"user": found, "profile": profile}
	if r.URL.Query().Get("include") == "stats" {
		stats, err := h.users.TimeBankStats(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load profile activity")
			return
		}
		result["stats"] = stats
		ranking, err := h.users.Ranking(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load ranking")
			return
		}
		result["ranking"] = ranking
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *AuthHandler) Settings(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if r.Method == http.MethodGet {
		profile, err := h.users.ProfileByID(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load settings")
			return
		}
		found, err := h.users.ByID(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load account")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"profile": profile, "user": found})
		return
	}
	if r.Method != http.MethodPatch {
		w.Header().Set("Allow", "GET, PATCH")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		DisplayName         string          `json:"display_name"`
		Bio                 string          `json:"bio"`
		CountryCode         string          `json:"country_code"`
		AccentColor         string          `json:"accent_color"`
		BannerPreset        string          `json:"banner_preset"`
		Visibility          user.Visibility `json:"visibility"`
		AllowFriendRequests bool            `json:"allow_friend_requests"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.Bio = strings.TrimSpace(input.Bio)
	input.CountryCode = strings.ToUpper(strings.TrimSpace(input.CountryCode))
	input.AccentColor = strings.ToLower(strings.TrimSpace(input.AccentColor))
	input.BannerPreset = strings.ToLower(strings.TrimSpace(input.BannerPreset))
	if err := validateSettings(input.DisplayName, input.Bio, input.CountryCode, input.AccentColor, input.BannerPreset, input.Visibility); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	profile, err := h.users.UpdateSettings(r.Context(), id, user.SettingsUpdate{
		DisplayName:         input.DisplayName,
		Bio:                 input.Bio,
		CountryCode:         input.CountryCode,
		AccentColor:         input.AccentColor,
		BannerPreset:        input.BannerPreset,
		Visibility:          input.Visibility,
		AllowFriendRequests: input.AllowFriendRequests,
	})
	if errors.Is(err, user.ErrDisplayNameExists) {
		writeError(w, http.StatusConflict, "username is already in use")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": profile})
}

func (h *AuthHandler) Account(w http.ResponseWriter, r *http.Request) {
	id, ok := r.Context().Value(userIDContextKey{}).(int64)
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if r.Method == http.MethodDelete {
		h.deleteAccount(w, r, id)
		return
	}
	if r.Method != http.MethodPatch {
		w.Header().Set("Allow", "PATCH, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Email           string `json:"email"`
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	found, err := h.users.ByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user no longer exists")
		return
	}
	if !appauth.CheckPassword(found.PasswordHash, input.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if err := validateEmail(email); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	passwordHash := ""
	if input.NewPassword != "" {
		if err := validatePassword(input.NewPassword); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		passwordHash, err = appauth.HashPassword(input.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not update account")
			return
		}
	}
	updated, err := h.users.UpdateAccount(r.Context(), id, user.AccountUpdate{Email: email, PasswordHash: passwordHash})
	if errors.Is(err, user.ErrEmailExists) {
		writeError(w, http.StatusConflict, "email already exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (h *AuthHandler) deleteAccount(w http.ResponseWriter, r *http.Request, id int64) {
	var input struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input.Username = strings.TrimSpace(input.Username)
	if input.Username == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	if err := h.users.DeleteAccount(r.Context(), id, input.Username); err != nil {
		if errors.Is(err, user.ErrConfirmationMismatch) {
			writeError(w, http.StatusBadRequest, "username does not match")
			return
		}
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "user no longer exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not delete account")
		return
	}
	h.rankingEvents.publish()
	h.clearSessionCookies(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) PublicProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	idText := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/profiles/"), "/")
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	profile, err := h.users.ProfileByID(r.Context(), id)
	if errors.Is(err, user.ErrNotFound) {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	viewerID, signedIn := h.optionalUserID(r)
	isOwner := signedIn && viewerID == profile.UserID
	isFriend := false
	if signedIn && !isOwner {
		isFriend, err = h.users.AreFriends(r.Context(), viewerID, profile.UserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not check friendship")
			return
		}
	}
	if !isOwner && profile.Visibility != user.VisibilityPublic {
		allowed := false
		if profile.Visibility == user.VisibilityFriendsOnly && signedIn {
			allowed, err = h.users.AreFriends(r.Context(), viewerID, profile.UserID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not check profile access")
				return
			}
		}
		if !allowed {
			writeError(w, http.StatusForbidden, "this profile is not available to you")
			return
		}
	}
	stats, err := h.users.TimeBankStats(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load profile activity")
		return
	}
	ranking, err := h.users.Ranking(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load ranking")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profile": profile, "stats": stats, "ranking": ranking, "is_owner": isOwner,
		"is_friend": isFriend, "can_request_friend": signedIn && !isOwner && !isFriend && profile.AllowFriendRequests,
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
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

type userIDContextKey struct{}

func validateEmail(value string) error {
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || len(value) > 254 {
		return errors.New("enter a valid email address")
	}
	return nil
}

func validatePassword(value string) error {
	if len(value) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len([]byte(value)) > 72 {
		return errors.New("password must be at most 72 bytes")
	}
	return nil
}

func validateUsername(value string) error {
	length := utf8.RuneCountInString(value)
	if length < 2 || length > 40 {
		return errors.New("username must be between 2 and 40 characters")
	}
	return nil
}

func validateInitialTimeBank(value user.TimeBankInitial) error {
	const maximumSeconds = int64(10 * 365 * 24 * 60 * 60)
	if value.BalanceSeconds < -maximumSeconds || value.BalanceSeconds > maximumSeconds {
		return errors.New("local time bank balance is outside the supported range")
	}
	if value.ActivityElapsedSeconds < 0 || value.ActivityElapsedSeconds > maximumSeconds {
		return errors.New("local activity time is outside the supported range")
	}
	if value.Mode != "idle" && value.Mode != "working" && value.Mode != "playing" {
		return errors.New("local time bank mode is invalid")
	}
	if value.ActivityMode != "" && value.ActivityMode != "working" && value.ActivityMode != "playing" {
		return errors.New("local activity mode is invalid")
	}
	if value.Mode != "idle" && value.ActivityMode != value.Mode {
		return errors.New("local activity mode must match a running timer")
	}
	if len(value.Sessions) > 2000 {
		return errors.New("local time bank has too many sessions to import")
	}
	for _, session := range value.Sessions {
		if session.Mode != "working" && session.Mode != "playing" {
			return errors.New("local time bank session mode is invalid")
		}
		actualDuration := int64(session.EndedAt.Sub(session.StartedAt) / time.Second)
		if session.DurationSeconds <= 0 || session.DurationSeconds > maximumSeconds || session.StartedAt.IsZero() ||
			session.StartedAt.Before(time.Now().Add(-10*365*24*time.Hour)) || session.EndedAt.After(time.Now().Add(time.Minute)) ||
			actualDuration != session.DurationSeconds {
			return errors.New("local time bank session is invalid")
		}
	}
	return nil
}

func validateSettings(displayName, bio, countryCode, accentColor, bannerPreset string, visibility user.Visibility) error {
	if err := validateUsername(displayName); err != nil {
		return errors.New("display name must be between 2 and 40 characters")
	}
	if utf8.RuneCountInString(bio) > 280 {
		return errors.New("bio must be at most 280 characters")
	}
	if countryCode != "" && (len(countryCode) != 2 || countryCode[0] < 'A' || countryCode[0] > 'Z' || countryCode[1] < 'A' || countryCode[1] > 'Z') {
		return errors.New("country code must contain two letters")
	}
	if !accentColorPattern.MatchString(accentColor) {
		return errors.New("accent color must be a six-digit hex color")
	}
	if bannerPreset != "midnight" && bannerPreset != "sunset" && bannerPreset != "dusk" && bannerPreset != "breeze" {
		return errors.New("banner preset must be midnight, sunset, dusk, or breeze")
	}
	if visibility != user.VisibilityPublic && visibility != user.VisibilityPrivate && visibility != user.VisibilityFriendsOnly {
		return errors.New("visibility must be public, private, or friends_only")
	}
	return nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		return errors.New("Content-Type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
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

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
