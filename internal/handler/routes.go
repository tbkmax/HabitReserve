package handler

import "net/http"

// NewMux creates and returns a fully configured ServeMux.
// This is the single place that knows about all routes.
func NewMux(authHandlers ...*AuthHandler) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/charts", Charts)
	mux.HandleFunc("/download", DownloadPage)
	mux.HandleFunc("/health", Health)
	mux.HandleFunc("/login", LoginPage)
	if len(authHandlers) == 0 || authHandlers[0] == nil {
		mux.HandleFunc("/register", RegisterPage)
	}
	mux.HandleFunc("/me", ProfilePage)
	mux.HandleFunc("/profile/", ProfilePage)
	mux.HandleFunc("/settings", SettingsPage)
	mux.HandleFunc("/friends", FriendsPage)
	mux.HandleFunc("/updates", AnnouncementsPage)
	mux.HandleFunc("/leaderboard", LeaderboardPage)
	if len(authHandlers) > 0 && authHandlers[0] != nil {
		auth := authHandlers[0]
		mux.HandleFunc("/register", auth.RegisterPage)
		mux.HandleFunc("/api/register", auth.Register)
		mux.HandleFunc("/api/login", auth.Login)
		mux.HandleFunc("/api/logout", auth.Logout)
		mux.HandleFunc("/desktop/authorize", auth.DesktopAuthorize)
		mux.HandleFunc("/api/desktop/token", auth.DesktopToken)
		mux.HandleFunc("/api/desktop/logout", auth.DesktopLogout)
		mux.Handle("/api/me", auth.Authenticate(http.HandlerFunc(auth.Me)))
		mux.Handle("/api/me/settings", auth.Authenticate(http.HandlerFunc(auth.Settings)))
		mux.Handle("/api/me/account", auth.Authenticate(http.HandlerFunc(auth.Account)))
		mux.Handle("/api/presence", auth.Authenticate(http.HandlerFunc(auth.Presence)))
		mux.Handle("/api/presence/leave", auth.Authenticate(http.HandlerFunc(auth.Presence)))
		mux.Handle("/api/time-bank", auth.Authenticate(http.HandlerFunc(auth.TimeBank)))
		mux.Handle("/api/time-bank/events", auth.Authenticate(http.HandlerFunc(auth.TimeBankEvents)))
		mux.Handle("/api/time-bank/v2", auth.Authenticate(http.HandlerFunc(auth.TimeBankV2)))
		mux.Handle("/api/time-bank/v2/events", auth.Authenticate(http.HandlerFunc(auth.TimeBankV2Events)))
		mux.Handle("/api/friends", auth.Authenticate(http.HandlerFunc(auth.Friends)))
		mux.Handle("/api/friends/", auth.Authenticate(http.HandlerFunc(auth.FriendAction)))
		mux.Handle("/api/friend-events", auth.Authenticate(http.HandlerFunc(auth.FriendEvents)))
		mux.Handle("/api/dms", auth.Authenticate(http.HandlerFunc(auth.DMConversations)))
		mux.Handle("/api/dms/", auth.Authenticate(http.HandlerFunc(auth.DirectMessages)))
		mux.Handle("/api/dm-events", auth.Authenticate(http.HandlerFunc(auth.DirectMessageEvents)))
		mux.Handle("/api/announcements", auth.Authenticate(http.HandlerFunc(auth.Announcements)))
		mux.Handle("/api/announcements/", auth.Authenticate(http.HandlerFunc(auth.Announcements)))
		mux.HandleFunc("/api/profiles/", auth.PublicProfile)
		mux.HandleFunc("/api/leaderboard", auth.Leaderboard)
		mux.HandleFunc("/api/ranking/events", auth.RankingEvents)
	}
	mux.Handle("/", TimeBankServer())

	return mux
}
