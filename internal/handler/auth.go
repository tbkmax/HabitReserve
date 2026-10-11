package handler

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"app/internal/accountcleanup"
	appauth "app/internal/auth"
	"app/internal/user"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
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

// AuthHandler is the shared public API composition root. Endpoint methods are
// grouped by feature across the *_handler.go and *_api.go files in this package.
type accountCleanupPolicyReader interface {
	AccountCleanupPolicy(context.Context) (accountcleanup.Policy, error)
}

type AuthHandler struct {
	accounts              user.AccountStore
	security              user.SecurityStore
	webauthn              *webauthn.WebAuthn
	passkeySignupRequired bool
	presence              user.PresenceStore
	rankings              user.RankingStore
	timeBanks             user.TimeBankStore
	friends               user.FriendStore
	messages              user.DirectMessageStore
	announcements         user.AnnouncementStore
	desktopSessions       user.DesktopSessionStore
	retentionPolicy       accountCleanupPolicyReader
	tokens                *appauth.TokenManager
	timeBankEvents        *timeBankEventHub
	friendEvents          *friendEventHub
	rankingEvents         *rankingEventHub
	dmEvents              *directMessageEventHub
	desktopAuth           *desktopAuthorizationCodes
	abuse                 *AbuseProtection
}

func NewAuthHandler(users user.Store, tokens *appauth.TokenManager, protections ...*AbuseProtection) *AuthHandler {
	protection := defaultAbuseProtection()
	if len(protections) > 0 && protections[0] != nil {
		protection = protections[0]
	}
	retentionPolicy, _ := users.(accountCleanupPolicyReader)
	return &AuthHandler{
		accounts: users, security: users, presence: users, rankings: users, timeBanks: users,
		friends: users, messages: users, announcements: users, desktopSessions: users,
		retentionPolicy: retentionPolicy, tokens: tokens,
		timeBankEvents: newTimeBankEventHub(), friendEvents: newFriendEventHub(),
		rankingEvents: newRankingEventHub(), dmEvents: newDirectMessageEventHub(),
		desktopAuth: newDesktopAuthorizationCodes(), abuse: protection,
	}
}

func (h *AuthHandler) ConfigurePasskeys(rpID, origin string, signupRequired bool) error {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("WEBAUTHN_ORIGIN must be one HTTPS origin")
	}
	if strings.TrimSpace(rpID) != rpID || rpID == "" {
		return errors.New("WEBAUTHN_RP_ID must be an exact domain")
	}
	instance, err := webauthn.New(&webauthn.Config{
		RPID: rpID, RPDisplayName: "HabitReserve", RPOrigins: []string{origin},
		Timeouts: webauthn.TimeoutsConfig{
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute},
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: 2 * time.Minute},
		},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationRequired,
		},
	})
	if err != nil {
		return err
	}
	h.webauthn = instance
	h.passkeySignupRequired = signupRequired
	return nil
}

type credentials struct {
	Email                string `json:"email"`
	Username             string `json:"username"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	TimeBank             *struct {
		BalanceSeconds         int64                  `json:"balance_seconds"`
		BalanceMilliseconds    *int64                 `json:"balance_milliseconds,omitempty"`
		Mode                   string                 `json:"mode"`
		ActivityMode           string                 `json:"activity_mode"`
		ActivityElapsedSeconds int64                  `json:"activity_elapsed_seconds"`
		ActivityMilliseconds   *int64                 `json:"activity_elapsed_milliseconds,omitempty"`
		Sessions               []user.TimeBankSession `json:"sessions,omitempty"`
	} `json:"time_bank,omitempty"`
}
