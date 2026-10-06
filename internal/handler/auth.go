package handler

import (
	"context"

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

// AuthHandler is the shared public API composition root. Endpoint methods are
// grouped by feature across the *_handler.go and *_api.go files in this package.
type accountCleanupPolicyReader interface {
	AccountCleanupPolicy(context.Context) (accountcleanup.Policy, error)
}

type AuthHandler struct {
	accounts        user.AccountStore
	presence        user.PresenceStore
	rankings        user.RankingStore
	timeBanks       user.TimeBankStore
	friends         user.FriendStore
	messages        user.DirectMessageStore
	announcements   user.AnnouncementStore
	desktopSessions user.DesktopSessionStore
	retentionPolicy accountCleanupPolicyReader
	tokens          *appauth.TokenManager
	timeBankEvents  *timeBankEventHub
	friendEvents    *friendEventHub
	rankingEvents   *rankingEventHub
	dmEvents        *directMessageEventHub
	desktopAuth     *desktopAuthorizationCodes
	abuse           *AbuseProtection
}

func NewAuthHandler(users user.Store, tokens *appauth.TokenManager, protections ...*AbuseProtection) *AuthHandler {
	protection := defaultAbuseProtection()
	if len(protections) > 0 && protections[0] != nil {
		protection = protections[0]
	}
	retentionPolicy, _ := users.(accountCleanupPolicyReader)
	return &AuthHandler{
		accounts: users, presence: users, rankings: users, timeBanks: users,
		friends: users, messages: users, announcements: users, desktopSessions: users,
		retentionPolicy: retentionPolicy, tokens: tokens,
		timeBankEvents: newTimeBankEventHub(), friendEvents: newFriendEventHub(),
		rankingEvents: newRankingEventHub(), dmEvents: newDirectMessageEventHub(),
		desktopAuth: newDesktopAuthorizationCodes(), abuse: protection,
	}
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
