package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"app/internal/user"
)

const desktopRefreshTTL = 30 * 24 * time.Hour

var desktopChallengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43,128}$`)

type desktopAuthorizationCode struct {
	userID        int64
	authVersion   int64
	redirectURI   string
	codeChallenge string
	expiresAt     time.Time
}

type desktopAuthorizationCodes struct {
	mu    sync.Mutex
	codes map[string]desktopAuthorizationCode
	now   func() time.Time
}

func newDesktopAuthorizationCodes() *desktopAuthorizationCodes {
	return &desktopAuthorizationCodes{codes: make(map[string]desktopAuthorizationCode), now: time.Now}
}

func (c *desktopAuthorizationCodes) create(value desktopAuthorizationCode) (string, error) {
	code, err := randomURLToken(32)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, existing := range c.codes {
		if !existing.expiresAt.After(c.now()) {
			delete(c.codes, key)
		}
	}
	c.codes[code] = value
	return code, nil
}

func (c *desktopAuthorizationCodes) consume(code, redirectURI, verifier string) (int64, int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.codes[code]
	delete(c.codes, code)
	if !ok || !value.expiresAt.After(c.now()) || value.redirectURI != redirectURI {
		return 0, 0, false
	}
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	if challenge != value.codeChallenge {
		return 0, 0, false
	}
	return value.userID, value.authVersion, true
}

// DesktopAuthorize hands a one-time PKCE-protected code back to a loopback
// listener owned by the installed app. The browser session remains the source
// of identity, so the desktop app never receives the user's password.
func (h *AuthHandler) DesktopAuthorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if !h.abuse.allowPage(w, r, h.abuse.config.DesktopAuthorize, directClientKey(r)) {
		return
	}
	redirectURI := r.URL.Query().Get("redirect_uri")
	state := r.URL.Query().Get("state")
	challenge := r.URL.Query().Get("code_challenge")
	if !validDesktopRedirect(redirectURI) || len(state) < 32 || len(state) > 256 || !desktopChallengePattern.MatchString(challenge) || r.URL.Query().Get("code_challenge_method") != "S256" {
		http.Error(w, "invalid desktop authorization request", http.StatusBadRequest)
		return
	}
	// Require explicit credentials instead of silently reusing a browser account.
	// The marker lets the normal login form return here exactly once.
	if r.URL.Query().Get("desktop_login") != "1" {
		destination, _ := url.Parse(r.URL.RequestURI())
		query := destination.Query()
		query.Set("desktop_login", "1")
		destination.RawQuery = query.Encode()
		http.Redirect(w, r, "/login?next="+url.QueryEscape(destination.String()), http.StatusSeeOther)
		return
	}
	token, err := h.requestToken(r)
	if err != nil {
		next := r.URL.RequestURI()
		http.Redirect(w, r, "/login?next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	claims, err := h.tokens.Parse(token)
	if err != nil {
		next := r.URL.RequestURI()
		http.Redirect(w, r, "/login?next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	found, err := h.accounts.ByID(r.Context(), claims.UserID)
	if err != nil || found.AuthVersion != claims.Version {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	code, err := h.desktopAuth.create(desktopAuthorizationCode{
		userID: claims.UserID, authVersion: found.AuthVersion, redirectURI: redirectURI, codeChallenge: challenge, expiresAt: time.Now().Add(2 * time.Minute),
	})
	if err != nil {
		http.Error(w, "could not authorize desktop app", http.StatusInternalServerError)
		return
	}
	destination, _ := url.Parse(redirectURI)
	query := destination.Query()
	query.Set("code", code)
	query.Set("state", state)
	destination.RawQuery = query.Encode()
	http.Redirect(w, r, destination.String(), http.StatusSeeOther)
}

func (h *AuthHandler) DesktopToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.DesktopTokenIP, directClientKey(r)) {
		return
	}
	var input struct {
		GrantType    string `json:"grant_type"`
		Code         string `json:"code"`
		CodeVerifier string `json:"code_verifier"`
		RedirectURI  string `json:"redirect_uri"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	secret := input.Code
	if input.GrantType == "refresh_token" {
		secret = input.RefreshToken
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.DesktopTokenSecret, privateKey(input.GrantType+"\x00"+secret)) {
		return
	}
	var userID, sessionVersion int64
	switch input.GrantType {
	case "authorization_code":
		var ok bool
		var codeVersion int64
		userID, codeVersion, ok = h.desktopAuth.consume(input.Code, input.RedirectURI, input.CodeVerifier)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid or expired authorization code")
			return
		}
		found, err := h.accounts.ByID(r.Context(), userID)
		if err != nil || found.AuthVersion != codeVersion {
			writeError(w, http.StatusUnauthorized, "invalid or expired authorization code")
			return
		}
		sessionVersion = codeVersion
	case "refresh_token":
		if input.RefreshToken == "" {
			writeError(w, http.StatusBadRequest, "refresh_token is required")
			return
		}
		newRefresh, err := randomURLToken(32)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not refresh desktop session")
			return
		}
		session, err := h.desktopSessions.RotateDesktopSession(r.Context(), tokenHash(input.RefreshToken), tokenHash(newRefresh), time.Now().Add(desktopRefreshTTL))
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid or expired desktop session")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not refresh desktop session")
			return
		}
		userID = session.UserID
		h.writeDesktopTokens(w, r, userID, session.AuthVersion, newRefresh, false)
		return
	default:
		writeError(w, http.StatusBadRequest, "grant_type must be authorization_code or refresh_token")
		return
	}
	refreshToken, err := randomURLToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create desktop session")
		return
	}
	if err := h.desktopSessions.CreateDesktopSession(r.Context(), userID, sessionVersion, tokenHash(refreshToken), time.Now().Add(desktopRefreshTTL)); err != nil {
		if errors.Is(err, user.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid or expired authorization code")
		} else {
			writeError(w, http.StatusInternalServerError, "could not create desktop session")
		}
		return
	}
	h.writeDesktopTokens(w, r, userID, sessionVersion, refreshToken, true)
}

func (h *AuthHandler) writeDesktopTokens(w http.ResponseWriter, r *http.Request, userID, sessionVersion int64, refreshToken string, recordActivity bool) {
	found, err := h.accounts.ByID(r.Context(), userID)
	if err != nil || found.AuthVersion != sessionVersion {
		writeError(w, http.StatusUnauthorized, "account unavailable")
		return
	}
	accessToken, err := h.tokens.CreateVersion(userID, sessionVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create desktop session")
		return
	}
	if recordActivity {
		if err := h.accounts.RecordActivity(r.Context(), userID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not create desktop session")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": accessToken, "refresh_token": refreshToken,
		"token_type": "Bearer", "expires_in": int64(h.tokens.TTL() / time.Second),
	})
}

func (h *AuthHandler) DesktopLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.DesktopTokenIP, directClientKey(r)) {
		return
	}
	var input struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.abuse.allowAPI(w, r, h.abuse.config.DesktopTokenSecret, privateKey("logout\x00"+input.RefreshToken)) {
		return
	}
	if input.RefreshToken != "" {
		if err := h.desktopSessions.DeleteDesktopSession(r.Context(), tokenHash(input.RefreshToken)); err != nil {
			writeError(w, http.StatusInternalServerError, "could not log out desktop session")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func validDesktopRedirect(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "http" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "/callback" {
		return false
	}
	host, port, err := net.SplitHostPort(parsed.Host)
	if err != nil || port == "" {
		return false
	}
	return host == "127.0.0.1" || host == "::1"
}

func randomURLToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func tokenHash(token string) []byte {
	digest := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return digest[:]
}
