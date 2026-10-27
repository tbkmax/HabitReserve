package handler_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/internal/abuse"
	"app/internal/auth"
	"app/internal/handler"
	"app/internal/requestinfo"
	"app/internal/user"
)

type memoryUsers struct {
	nextID                 int64
	byID                   map[int64]user.User
	suspended              map[int64]bool
	profiles               map[int64]user.Profile
	timeBanks              map[int64]user.TimeBankState
	timeBankReceipts       map[string]user.TimeBankV2Result
	timeBankReceiptActions map[string]user.TimeBankV2Action
	lastSeen               map[int64]time.Time
	presences              map[int64]map[string]time.Time
	friendships            map[[2]int64]memoryFriendship
	messages               []user.DirectMessage
	announcements          []user.SystemAnnouncement
	desktopSessions        map[string]user.DesktopSession
	pendingSignups         map[string]user.PendingSignup
	passkeys               map[int64][]user.Passkey
	securityChallenges     map[string]user.SecurityChallenge
	recoveryCodes          map[int64]map[string]bool
}

type memoryFriendship struct {
	requestedBy int64
	accepted    bool
}

func newMemoryUsers() *memoryUsers {
	return &memoryUsers{nextID: 1, byID: make(map[int64]user.User), suspended: make(map[int64]bool), profiles: make(map[int64]user.Profile), timeBanks: make(map[int64]user.TimeBankState), timeBankReceipts: make(map[string]user.TimeBankV2Result), timeBankReceiptActions: make(map[string]user.TimeBankV2Action), lastSeen: make(map[int64]time.Time), presences: make(map[int64]map[string]time.Time), friendships: make(map[[2]int64]memoryFriendship), desktopSessions: make(map[string]user.DesktopSession), pendingSignups: make(map[string]user.PendingSignup), passkeys: make(map[int64][]user.Passkey), securityChallenges: make(map[string]user.SecurityChallenge), recoveryCodes: make(map[int64]map[string]bool)}
}

func (m *memoryUsers) Create(_ context.Context, email, username, passwordHash string, initial user.TimeBankInitial) (user.User, error) {
	for _, existing := range m.byID {
		if email != "" && existing.Email == email {
			return user.User{}, user.ErrEmailExists
		}
	}
	created := user.User{ID: m.nextID, Email: email, LoginName: username, PasswordHash: passwordHash, AuthVersion: 1, CreatedAt: time.Unix(1_000, 0).UTC()}
	for _, profile := range m.profiles {
		if strings.EqualFold(profile.DisplayName, username) {
			return user.User{}, user.ErrDisplayNameExists
		}
	}
	m.byID[created.ID] = created
	m.profiles[created.ID] = user.Profile{
		UserID: created.ID, DisplayName: username, AccentColor: "#a0c3ec",
		BannerPreset: "midnight", Visibility: user.VisibilityPublic, AllowFriendRequests: true, JoinedAt: created.CreatedAt, UpdatedAt: created.CreatedAt,
	}
	m.timeBanks[created.ID] = user.TimeBankState{BalanceSeconds: initial.BalanceSeconds, Mode: initial.Mode,
		ActivityMode: initial.ActivityMode, ActivityElapsedSeconds: initial.ActivityElapsedSeconds,
		AnchorAt: time.Now().UTC(), Version: 1}
	m.lastSeen[created.ID] = created.CreatedAt
	m.nextID++
	return created, nil
}

func (m *memoryUsers) ByLoginName(_ context.Context, loginName string) (user.User, error) {
	for _, value := range m.byID {
		if strings.EqualFold(value.LoginName, loginName) {
			if m.suspended[value.ID] {
				return user.User{}, user.ErrSuspended
			}
			return value, nil
		}
	}
	return user.User{}, user.ErrNotFound
}

func (m *memoryUsers) RecordActivity(_ context.Context, id int64) error {
	if _, ok := m.byID[id]; !ok {
		return user.ErrNotFound
	}
	m.lastSeen[id] = time.Now().UTC()
	return nil
}

func (m *memoryUsers) HeartbeatPresence(_ context.Context, id int64, clientID string) error {
	if _, ok := m.byID[id]; !ok {
		return user.ErrNotFound
	}
	if m.presences[id] == nil {
		m.presences[id] = make(map[string]time.Time)
	}
	now := time.Now().UTC()
	m.lastSeen[id] = now
	m.presences[id][clientID] = now
	return nil
}

func (m *memoryUsers) EndPresence(_ context.Context, id int64, clientID string) error {
	if _, ok := m.byID[id]; !ok {
		return user.ErrNotFound
	}
	delete(m.presences[id], clientID)
	m.lastSeen[id] = time.Now().UTC()
	return nil
}

func (m *memoryUsers) EndAllPresence(_ context.Context, id int64) error {
	if _, ok := m.byID[id]; !ok {
		return user.ErrNotFound
	}
	delete(m.presences, id)
	m.lastSeen[id] = time.Now().UTC()
	return nil
}

func (m *memoryUsers) IsOnline(_ context.Context, id int64) (bool, error) {
	if _, ok := m.byID[id]; !ok {
		return false, user.ErrNotFound
	}
	for _, heartbeat := range m.presences[id] {
		if time.Since(heartbeat) <= 2*time.Minute {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryUsers) TimeBank(_ context.Context, id int64) (user.TimeBankState, error) {
	state, ok := m.timeBanks[id]
	if !ok {
		return user.TimeBankState{}, user.ErrNotFound
	}
	return state, nil
}

func (m *memoryUsers) TimeBankV2(ctx context.Context, id int64) (user.TimeBankV2State, error) {
	state, err := m.TimeBank(ctx, id)
	if err != nil {
		return user.TimeBankV2State{}, err
	}
	return user.TimeBankV2State{
		BalanceMilliseconds:  state.BalanceSeconds * 1000,
		ActivityMilliseconds: state.ActivityElapsedSeconds * 1000,
		Mode:                 state.Mode, ActivityMode: state.ActivityMode,
		BoundaryAt: state.AnchorAt, Version: state.Version, SampledAt: time.Now().UTC(),
	}, nil
}

func (m *memoryUsers) ApplyTimeBankActionV2(ctx context.Context, id int64, action user.TimeBankV2Action) (user.TimeBankV2Result, error) {
	receiptKey := strconv.FormatInt(id, 10) + ":" + action.ID
	if receipt, ok := m.timeBankReceipts[receiptKey]; ok {
		original := m.timeBankReceiptActions[receiptKey]
		if original.Name != action.Name || original.ExpectedVersion == nil || action.ExpectedVersion == nil ||
			*original.ExpectedVersion != *action.ExpectedVersion ||
			(original.ClientActionAt == nil) != (action.ClientActionAt == nil) ||
			(original.ClientActionAt != nil && !original.ClientActionAt.Equal(*action.ClientActionAt)) {
			return user.TimeBankV2Result{}, user.ErrTimeBankConflict
		}
		if receipt.ActionID == action.ID {
			return receipt, nil
		}
	}
	state, err := m.ApplyTimeBankAction(ctx, id, user.TimeBankAction{
		Name: action.Name, ClientActionAt: action.ClientActionAt, ExpectedVersion: action.ExpectedVersion,
	})
	if err != nil {
		return user.TimeBankV2Result{}, err
	}
	v2, err := m.TimeBankV2(ctx, id)
	if err != nil {
		return user.TimeBankV2Result{}, err
	}
	result := user.TimeBankV2Result{
		State: v2, ActionID: action.ID, ReceivedAt: state.ServerNow, AcceptedAt: state.AnchorAt,
	}
	m.timeBankReceipts[receiptKey] = result
	m.timeBankReceiptActions[receiptKey] = action
	return result, nil
}

func (m *memoryUsers) ApplyTimeBankAction(_ context.Context, id int64, action user.TimeBankAction) (user.TimeBankState, error) {
	state, ok := m.timeBanks[id]
	if !ok {
		return user.TimeBankState{}, user.ErrNotFound
	}
	if action.ExpectedVersion != nil && state.Version != *action.ExpectedVersion {
		return user.TimeBankState{}, user.ErrTimeBankConflict
	}
	now := time.Now().UTC()
	actionAt := now
	if action.ClientActionAt != nil && !action.ClientActionAt.Before(state.AnchorAt) && !action.ClientActionAt.After(now) {
		actionAt = action.ClientActionAt.UTC()
	}
	elapsed := int64(actionAt.Sub(state.AnchorAt) / time.Second)
	if elapsed > 0 && state.Mode != "idle" {
		if state.Mode == "working" {
			state.BalanceSeconds += elapsed
		} else if state.Mode == "playing" {
			state.BalanceSeconds -= elapsed
		}
		state.ActivityElapsedSeconds += elapsed
	}
	switch action.Name {
	case "work":
		state.Mode, state.ActivityMode = "working", "working"
	case "play":
		state.Mode, state.ActivityMode = "playing", "playing"
	case "stop":
		state.Mode = "idle"
	case "reset_activity":
		state.Mode, state.ActivityMode, state.ActivityElapsedSeconds = "idle", "", 0
	}
	state.Version++
	state.AnchorAt, state.ServerNow = actionAt, now
	m.timeBanks[id] = state
	return state, nil
}

func (m *memoryUsers) TimeBankStats(_ context.Context, id int64) (user.TimeBankStats, error) {
	if _, ok := m.timeBanks[id]; !ok {
		return user.TimeBankStats{}, user.ErrNotFound
	}
	return user.TimeBankStats{History: []user.BalancePoint{}}, nil
}

func memoryPair(firstID, secondID int64) [2]int64 {
	if firstID < secondID {
		return [2]int64{firstID, secondID}
	}
	return [2]int64{secondID, firstID}
}

func (m *memoryUsers) Friends(_ context.Context, id int64, query string) ([]user.Friend, error) {
	values := make([]user.Friend, 0)
	for otherID, profile := range m.profiles {
		if otherID == id || (query != "" && !strings.Contains(strings.ToLower(profile.DisplayName), strings.ToLower(query))) {
			continue
		}
		relation, exists := m.friendships[memoryPair(id, otherID)]
		if query == "" && !exists {
			continue
		}
		status := "none"
		if exists && relation.accepted {
			status = "friend"
		} else if exists && relation.requestedBy == id {
			status = "outgoing"
		} else if exists {
			status = "incoming"
		}
		state := m.timeBanks[otherID]
		lastSeen := m.lastSeen[otherID]
		days := int64(time.Since(lastSeen) / (24 * time.Hour))
		if days < 0 {
			days = 0
		}
		if days > 7 {
			days = 8
		}
		online, _ := m.IsOnline(context.Background(), otherID)
		values = append(values, user.Friend{UserID: otherID, Rank: 1, DisplayName: profile.DisplayName, AccentColor: profile.AccentColor, Relationship: status, BalanceSeconds: state.BalanceSeconds, Mode: state.Mode, AnchorAt: state.AnchorAt, AllowFriendRequests: profile.AllowFriendRequests, Visibility: profile.Visibility, Online: status == "friend" && online, LastSeenDays: days})
	}
	return values, nil
}

func (m *memoryUsers) RequestFriend(_ context.Context, requesterID, addresseeID int64) error {
	if requesterID == addresseeID {
		return user.ErrForbidden
	}
	if _, ok := m.byID[addresseeID]; !ok {
		return user.ErrNotFound
	}
	if !m.profiles[addresseeID].AllowFriendRequests {
		return user.ErrForbidden
	}
	pair := memoryPair(requesterID, addresseeID)
	if _, exists := m.friendships[pair]; exists {
		return user.ErrConflict
	}
	m.friendships[pair] = memoryFriendship{requestedBy: requesterID}
	return nil
}

func (m *memoryUsers) AcceptFriend(_ context.Context, addresseeID, requesterID int64) error {
	pair := memoryPair(addresseeID, requesterID)
	relation, ok := m.friendships[pair]
	if !ok || relation.accepted || relation.requestedBy != requesterID {
		return user.ErrNotFound
	}
	relation.accepted = true
	m.friendships[pair] = relation
	return nil
}

func (m *memoryUsers) DeleteFriend(_ context.Context, id, otherID int64) error {
	pair := memoryPair(id, otherID)
	if _, ok := m.friendships[pair]; !ok {
		return user.ErrNotFound
	}
	delete(m.friendships, pair)
	return nil
}

func (m *memoryUsers) FriendIDs(_ context.Context, id int64) ([]int64, error) {
	values := make([]int64, 0)
	for pair, relation := range m.friendships {
		if !relation.accepted {
			continue
		}
		if pair[0] == id {
			values = append(values, pair[1])
		} else if pair[1] == id {
			values = append(values, pair[0])
		}
	}
	return values, nil
}

func (m *memoryUsers) AreFriends(_ context.Context, firstID, secondID int64) (bool, error) {
	relation, ok := m.friendships[memoryPair(firstID, secondID)]
	return ok && relation.accepted, nil
}

func (m *memoryUsers) CanDirectMessage(_ context.Context, senderID, recipientID int64) (bool, error) {
	profile, ok := m.profiles[recipientID]
	if !ok {
		return false, user.ErrNotFound
	}
	sender, ok := m.byID[senderID]
	if !ok || sender.IsDemo {
		return false, nil
	}
	friends, _ := m.AreFriends(context.Background(), senderID, recipientID)
	return senderID != recipientID && (profile.Visibility == user.VisibilityPublic || profile.Visibility == user.VisibilityFriendsOnly && friends), nil
}

func (m *memoryUsers) DMConversations(_ context.Context, id int64) ([]user.DMConversation, error) {
	byUser := make(map[int64]user.DMConversation)
	for _, message := range m.messages {
		if message.SenderID != id && message.RecipientID != id {
			continue
		}
		otherID := message.SenderID
		if otherID == id {
			otherID = message.RecipientID
		}
		conversation := byUser[otherID]
		profile := m.profiles[otherID]
		conversation.UserID = otherID
		conversation.DisplayName = profile.DisplayName
		conversation.AccentColor = profile.AccentColor
		conversation.Visibility = profile.Visibility
		conversation.LastMessage = message.Body
		conversation.LastMessageAt = message.CreatedAt
		if message.RecipientID == id && message.ReadAt == nil {
			conversation.UnreadCount++
		}
		byUser[otherID] = conversation
	}
	values := make([]user.DMConversation, 0, len(byUser))
	for _, conversation := range byUser {
		values = append(values, conversation)
	}
	sort.Slice(values, func(i, j int) bool { return values[i].LastMessageAt.After(values[j].LastMessageAt) })
	return values, nil
}

func (m *memoryUsers) DirectMessages(_ context.Context, id, otherID int64, _ int64, _ int) ([]user.DirectMessage, error) {
	values := make([]user.DirectMessage, 0)
	for _, message := range m.messages {
		if message.SenderID == id && message.RecipientID == otherID || message.SenderID == otherID && message.RecipientID == id {
			values = append(values, message)
		}
	}
	return values, nil
}

func (m *memoryUsers) CreateDirectMessage(ctx context.Context, senderID, recipientID int64, body string) (user.DirectMessage, error) {
	allowed, err := m.CanDirectMessage(ctx, senderID, recipientID)
	if err != nil {
		return user.DirectMessage{}, err
	}
	if !allowed {
		return user.DirectMessage{}, user.ErrForbidden
	}
	message := user.DirectMessage{ID: int64(len(m.messages) + 1), SenderID: senderID, RecipientID: recipientID, Body: body, CreatedAt: time.Now().UTC()}
	m.messages = append(m.messages, message)
	return message, nil
}

func (m *memoryUsers) MarkDirectMessagesRead(_ context.Context, recipientID, senderID, upToMessageID int64) (user.DirectMessageReadReceipt, error) {
	now := time.Now().UTC()
	var receipt user.DirectMessageReadReceipt
	for index := range m.messages {
		message := &m.messages[index]
		if message.RecipientID == recipientID && message.SenderID == senderID && message.ID <= upToMessageID {
			if message.ReadAt == nil {
				message.ReadAt = &now
			}
			if message.ID > receipt.UpToMessageID {
				receipt = user.DirectMessageReadReceipt{ReaderID: recipientID, UpToMessageID: message.ID, ReadAt: *message.ReadAt}
			}
		}
	}
	if receipt.UpToMessageID == 0 {
		return user.DirectMessageReadReceipt{}, user.ErrNotFound
	}
	return receipt, nil
}

func (m *memoryUsers) SystemAnnouncements(_ context.Context, _ int64, beforeID int64, limit int) ([]user.SystemAnnouncement, error) {
	values := make([]user.SystemAnnouncement, 0)
	for _, announcement := range m.announcements {
		if (beforeID == 0 || announcement.ID < beforeID) && len(values) < limit {
			values = append(values, announcement)
		}
	}
	return values, nil
}

func (m *memoryUsers) MarkSystemAnnouncementsRead(_ context.Context, _ int64, upToID int64) error {
	now := time.Now().UTC()
	for index := range m.announcements {
		if m.announcements[index].ID <= upToID {
			m.announcements[index].ReadAt = &now
		}
	}
	return nil
}

func (m *memoryUsers) SystemAnnouncementUnreadCount(_ context.Context, _ int64) (int64, error) {
	var count int64
	for _, announcement := range m.announcements {
		if announcement.ReadAt == nil {
			count++
		}
	}
	return count, nil
}

func (m *memoryUsers) StopAllTimeBanks(_ context.Context) error {
	for id, state := range m.timeBanks {
		if state.Mode == "working" || state.Mode == "playing" {
			state.Mode = "idle"
			state.Version++
			m.timeBanks[id] = state
		}
	}
	return nil
}

func (m *memoryUsers) CreateDesktopSession(_ context.Context, userID, version int64, tokenHash []byte, expiresAt time.Time) error {
	account, exists := m.byID[userID]
	if !exists || m.suspended[userID] || account.AuthVersion != version {
		return user.ErrNotFound
	}
	m.desktopSessions[string(tokenHash)] = user.DesktopSession{UserID: userID, AuthVersion: version, ExpiresAt: expiresAt}
	return nil
}

func (m *memoryUsers) RotateDesktopSession(_ context.Context, oldTokenHash, newTokenHash []byte, expiresAt time.Time) (user.DesktopSession, error) {
	session, ok := m.desktopSessions[string(oldTokenHash)]
	if !ok || !session.ExpiresAt.After(time.Now()) || m.suspended[session.UserID] ||
		m.byID[session.UserID].AuthVersion != session.AuthVersion {
		return user.DesktopSession{}, user.ErrNotFound
	}
	delete(m.desktopSessions, string(oldTokenHash))
	session.ExpiresAt = expiresAt
	m.desktopSessions[string(newTokenHash)] = session
	return session, nil
}

func (m *memoryUsers) DeleteDesktopSession(_ context.Context, tokenHash []byte) error {
	delete(m.desktopSessions, string(tokenHash))
	return nil
}

func (m *memoryUsers) ProfileByID(_ context.Context, id int64) (user.Profile, error) {
	profile, ok := m.profiles[id]
	if !ok {
		return user.Profile{}, user.ErrNotFound
	}
	return profile, nil
}

func (m *memoryUsers) UpdateSettings(_ context.Context, id int64, update user.SettingsUpdate) (user.Profile, error) {
	profile, ok := m.profiles[id]
	if !ok {
		return user.Profile{}, user.ErrNotFound
	}
	for otherID, existing := range m.profiles {
		if otherID != id && strings.EqualFold(existing.DisplayName, update.DisplayName) {
			return user.Profile{}, user.ErrDisplayNameExists
		}
	}
	profile.DisplayName = update.DisplayName
	profile.Bio = update.Bio
	profile.CountryCode = update.CountryCode
	profile.AccentColor = update.AccentColor
	profile.BannerPreset = update.BannerPreset
	profile.Visibility = update.Visibility
	profile.AllowFriendRequests = update.AllowFriendRequests
	m.profiles[id] = profile
	return profile, nil
}

func (m *memoryUsers) UpdateAccount(_ context.Context, id int64, update user.AccountUpdate) (user.User, error) {
	value, ok := m.byID[id]
	if !ok {
		return user.User{}, user.ErrNotFound
	}
	for otherID, existing := range m.byID {
		if otherID != id && update.Email != "" && existing.Email == update.Email {
			return user.User{}, user.ErrEmailExists
		}
		if otherID != id && strings.EqualFold(existing.LoginName, update.LoginName) {
			return user.User{}, user.ErrDisplayNameExists
		}
	}
	value.Email = update.Email
	value.LoginName = update.LoginName
	value.AuthVersion++
	if update.PasswordHash != "" {
		value.PasswordHash = update.PasswordHash
	}
	m.byID[id] = value
	for token, s := range m.desktopSessions {
		if s.UserID == id {
			delete(m.desktopSessions, token)
		}
	}
	return value, nil
}

func (m *memoryUsers) DeleteAccount(_ context.Context, id int64, confirmedDisplayName string) error {
	_, ok := m.profiles[id]
	if !ok {
		return user.ErrNotFound
	}
	if !m.byID[id].CanSelfDelete {
		return user.ErrForbidden
	}
	if m.byID[id].LoginName != confirmedDisplayName {
		return user.ErrConfirmationMismatch
	}
	delete(m.byID, id)
	delete(m.profiles, id)
	delete(m.timeBanks, id)
	for pair := range m.friendships {
		if pair[0] == id || pair[1] == id {
			delete(m.friendships, pair)
		}
	}
	keptMessages := m.messages[:0]
	for _, message := range m.messages {
		if message.SenderID != id && message.RecipientID != id {
			keptMessages = append(keptMessages, message)
		}
	}
	m.messages = keptMessages
	return nil
}

func (m *memoryUsers) Ranking(_ context.Context, id int64) (user.Ranking, error) {
	if _, ok := m.byID[id]; !ok {
		return user.Ranking{}, user.ErrNotFound
	}
	state := m.timeBanks[id]
	return user.Ranking{Rank: 1, ScoreSeconds: state.BalanceSeconds}, nil
}

func (m *memoryUsers) Leaderboard(_ context.Context, _, _ string, page, pageSize int) (user.LeaderboardPage, error) {
	entries := make([]user.LeaderboardEntry, 0, len(m.byID))
	for id := int64(1); id < m.nextID; id++ {
		profile, ok := m.profiles[id]
		if !ok {
			continue
		}
		state := m.timeBanks[id]
		entries = append(entries, user.LeaderboardEntry{UserID: id, DisplayName: profile.DisplayName, AccentColor: profile.AccentColor, Visibility: profile.Visibility, Rank: int64(len(entries) + 1), TotalSeconds: state.BalanceSeconds})
	}
	total := int64(len(entries))
	start := (page - 1) * pageSize
	end := start + pageSize
	if start > len(entries) {
		start = len(entries)
	}
	if end > len(entries) {
		end = len(entries)
	}
	return user.LeaderboardPage{Entries: entries[start:end], Page: page, PageSize: pageSize, TotalUsers: total, TotalPages: int((total + int64(pageSize) - 1) / int64(pageSize))}, nil
}

func (m *memoryUsers) ByEmail(_ context.Context, email string) (user.User, error) {
	for _, existing := range m.byID {
		if existing.Email == email {
			if m.suspended[existing.ID] {
				return user.User{}, user.ErrSuspended
			}
			return existing, nil
		}
	}
	return user.User{}, user.ErrNotFound
}

func (m *memoryUsers) ByID(_ context.Context, id int64) (user.User, error) {
	found, ok := m.byID[id]
	if !ok {
		return user.User{}, user.ErrNotFound
	}
	if m.suspended[id] {
		return user.User{}, user.ErrSuspended
	}
	return found, nil
}

func authMux() *http.ServeMux {
	mux, _ := authMuxWithHandler()
	return mux
}

func authMuxWithHandler() (*http.ServeMux, *handler.AuthHandler) {
	users := newMemoryUsers()
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	authHandler := handler.NewAuthHandler(users, tokens, handler.NewAbuseProtection(relaxedAbuseConfig()))
	return handler.NewMux(authHandler), authHandler
}

func relaxedAbuseConfig() abuse.Config {
	config := abuse.DefaultConfig()
	for _, policy := range []*abuse.Limit{
		&config.Registration, &config.RegistrationDaily, &config.LoginIP, &config.DesktopAuthorize,
		&config.DesktopTokenIP, &config.DesktopTokenSecret, &config.FriendSearch, &config.MessageSender,
		&config.MessagePair, &config.MessageHistory, &config.MessageRead, &config.MessageTyping,
		&config.MessageList, &config.MessageEvents,
	} {
		policy.Requests = 10_000
		policy.Burst = 10_000
	}
	config.LoginFailures.Threshold = 10_000
	return config
}

func muxWithAbuse(users *memoryUsers, config abuse.Config) *http.ServeMux {
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	return handler.NewMux(handler.NewAuthHandler(users, tokens, handler.NewAbuseProtection(config)))
}

func requestJSON(t *testing.T, mux http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	if path == "/api/register" {
		if values, ok := body.(map[string]string); ok {
			if _, exists := values["username"]; !exists {
				copy := make(map[string]string, len(values)+1)
				for key, value := range values {
					copy[key] = value
				}
				copy["username"] = strings.SplitN(copy["email"], "@", 2)[0]
				body = copy
			}
		}
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	requestPath := strings.SplitN(path, "?", 2)[0]
	if requestPath == "/api/register" || requestPath == "/api/login" {
		req.Header.Set("X-TimeBank-Browser", "1")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	return response
}

func requestCookieJSON(t *testing.T, mux http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "https://localhost"+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TimeBank-Browser", "1")
	csrf := auth.NewTokenManager("unit-test-secret", time.Hour).CSRFToken(token)
	req.Header.Set("X-CSRF-Token", csrf)
	req.AddCookie(&http.Cookie{Name: "timebank_session", Value: token})
	req.AddCookie(&http.Cookie{Name: "timebank_csrf", Value: csrf})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	return response
}

func grantStepUp(t *testing.T, users *memoryUsers, token string, id int64, purpose string) map[string]string {
	t.Helper()
	proofID := "00000000-0000-4000-8000-000000000001"
	secret := "one-time-security-proof"
	sessionHash := sha256.Sum256([]byte(token))
	secretHash := sha256.Sum256([]byte(secret))
	err := users.CreateSecurityChallenge(context.Background(), user.SecurityChallenge{
		ID: proofID, UserID: id, Purpose: "stepup:" + purpose, SessionHash: sessionHash[:], SecretHash: secretHash[:], ExpiresAt: time.Now().Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"proof_id": proofID, "proof_token": secret}
}

func responseCookie(t *testing.T, response *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("response did not set cookie %q: %+v", name, response.Result().Cookies())
	return nil
}

func TestLoginAndRegistrationRequireSameOriginBrowserRequests(t *testing.T) {
	mux := authMux()
	registration, _ := json.Marshal(map[string]string{
		"username": "Person", "email": "person@example.test", "password": "correct horse", "password_confirmation": "correct horse",
	})

	missingMarker := httptest.NewRequest(http.MethodPost, "/api/register", bytes.NewReader(registration))
	missingMarker.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, missingMarker)
	if response.Code != http.StatusForbidden {
		t.Fatalf("registration without browser marker status=%d body=%s", response.Code, response.Body.String())
	}

	crossSite := httptest.NewRequest(http.MethodPost, "/api/register", bytes.NewReader(registration))
	crossSite.Header.Set("Content-Type", "application/json")
	crossSite.Header.Set("X-TimeBank-Browser", "1")
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, crossSite)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-site registration status=%d body=%s", response.Code, response.Body.String())
	}

	wrongContentType := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"email":"person@example.test","password":"correct horse"}`))
	wrongContentType.Header.Set("Content-Type", "text/plain")
	wrongContentType.Header.Set("X-TimeBank-Browser", "1")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, wrongContentType)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Content-Type must be application/json") {
		t.Fatalf("login content-type status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestRegistrationRateLimitReturnsJSONAndRetryAfter(t *testing.T) {
	config := relaxedAbuseConfig()
	config.Registration = abuse.Limit{Name: "registration.test", Requests: 1, Window: time.Hour, Burst: 1}
	mux := muxWithAbuse(newMemoryUsers(), config)

	first := requestJSON(t, mux, http.MethodPost, "/api/register", map[string]string{
		"username": "First", "email": "first@example.test", "password": "correct horse", "password_confirmation": "correct horse",
	}, "")
	if first.Code != http.StatusCreated {
		t.Fatalf("first registration status=%d body=%s", first.Code, first.Body.String())
	}
	second := requestJSON(t, mux, http.MethodPost, "/api/register", map[string]string{
		"username": "Second", "email": "second@example.test", "password": "correct horse", "password_confirmation": "correct horse",
	}, "")
	if second.Code != http.StatusTooManyRequests || second.Header().Get("Retry-After") == "" || second.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("rate-limited registration = %d headers=%v body=%s", second.Code, second.Header(), second.Body.String())
	}
	if second.Body.String() != "{\"error\":\"too many requests; try again later\"}\n" {
		t.Fatalf("unexpected rate-limit body %q", second.Body.String())
	}
}

func TestLoginProgressiveCooldownDoesNotRevealAccountExistence(t *testing.T) {
	for _, test := range []struct {
		name  string
		email string
	}{
		{name: "known account", email: "known@example.test"},
		{name: "unknown account", email: "missing@example.test"},
	} {
		t.Run(test.name, func(t *testing.T) {
			users := newMemoryUsers()
			hash, err := auth.HashPassword("correct horse")
			if err != nil {
				t.Fatal(err)
			}
			_, _ = users.Create(context.Background(), "known@example.test", "Known", hash, user.TimeBankInitial{Mode: "idle"})
			config := relaxedAbuseConfig()
			config.LoginFailures = abuse.LoginPolicy{Threshold: 2, BaseDelay: time.Minute, MaxDelay: 5 * time.Minute, ResetAfter: time.Hour}
			mux := muxWithAbuse(users, config)

			first := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": test.email, "password": "wrong password"}, "")
			second := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": test.email, "password": "wrong password"}, "")
			if first.Code != http.StatusUnauthorized || first.Body.String() != "{\"error\":\"invalid username or password\"}\n" {
				t.Fatalf("first failure = %d/%q", first.Code, first.Body.String())
			}
			if second.Code != http.StatusTooManyRequests || second.Header().Get("Retry-After") == "" || second.Body.String() != "{\"error\":\"too many requests; try again later\"}\n" {
				t.Fatalf("second failure = %d headers=%v body=%q", second.Code, second.Header(), second.Body.String())
			}
		})
	}
}

func TestSuccessfulLoginClearsFailureCount(t *testing.T) {
	users := newMemoryUsers()
	hash, _ := auth.HashPassword("correct horse")
	_, _ = users.Create(context.Background(), "known@example.test", "Known", hash, user.TimeBankInitial{Mode: "idle"})
	config := relaxedAbuseConfig()
	config.LoginFailures = abuse.LoginPolicy{Threshold: 2, BaseDelay: time.Minute, MaxDelay: 5 * time.Minute, ResetAfter: time.Hour}
	mux := muxWithAbuse(users, config)

	if response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "known@example.test", "password": "wrong password"}, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("first failure status=%d", response.Code)
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "known@example.test", "password": "correct horse"}, ""); response.Code != http.StatusOK {
		t.Fatalf("successful login status=%d body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "known@example.test", "password": "wrong password"}, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("failure after reset status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDesktopAuthorizeRateLimitUsesDesignedHTMLPage(t *testing.T) {
	config := relaxedAbuseConfig()
	config.DesktopAuthorize = abuse.Limit{Name: "desktop.authorize.test", Requests: 1, Window: time.Hour, Burst: 1}
	mux := muxWithAbuse(newMemoryUsers(), config)

	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/desktop/authorize", nil))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/desktop/authorize", nil))
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Content-Type") != "text/html; charset=utf-8" || response.Header().Get("Retry-After") == "" {
		t.Fatalf("desktop authorize limit = %d headers=%v", response.Code, response.Header())
	}
	for _, fragment := range []string{"Request paused · 429", "Please wait a moment", "/static/css/rate-limited.css", "Return to login"} {
		if !strings.Contains(response.Body.String(), fragment) {
			t.Errorf("rate-limit page missing %q", fragment)
		}
	}
}

func TestDesktopTokenGrantsAreRateLimited(t *testing.T) {
	for _, grant := range []map[string]string{
		{"grant_type": "authorization_code", "code": "invalid", "code_verifier": "invalid", "redirect_uri": "http://127.0.0.1:4567/callback"},
		{"grant_type": "refresh_token", "refresh_token": "invalid"},
	} {
		config := relaxedAbuseConfig()
		config.DesktopTokenIP = abuse.Limit{Name: "desktop.token.test", Requests: 1, Window: time.Hour, Burst: 1}
		mux := muxWithAbuse(newMemoryUsers(), config)
		first := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", grant, "")
		second := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", grant, "")
		if first.Code != http.StatusUnauthorized {
			t.Fatalf("first %s grant status=%d body=%s", grant["grant_type"], first.Code, first.Body.String())
		}
		if second.Code != http.StatusTooManyRequests || second.Header().Get("Retry-After") == "" {
			t.Fatalf("second %s grant status=%d headers=%v body=%s", grant["grant_type"], second.Code, second.Header(), second.Body.String())
		}
	}
}

func TestAuthenticatedSearchAndMessageLimits(t *testing.T) {
	users := newMemoryUsers()
	hash, _ := auth.HashPassword("correct horse")
	first, _ := users.Create(context.Background(), "first@example.test", "First", hash, user.TimeBankInitial{Mode: "idle"})
	second, _ := users.Create(context.Background(), "second@example.test", "Second", hash, user.TimeBankInitial{Mode: "idle"})
	config := relaxedAbuseConfig()
	config.FriendSearch = abuse.Limit{Name: "search.test", Requests: 1, Window: time.Hour, Burst: 1}
	config.MessageSender = abuse.Limit{Name: "message.test", Requests: 1, Window: time.Hour, Burst: 1}
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	token, _ := tokens.Create(first.ID)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens, handler.NewAbuseProtection(config)))

	if response := requestJSON(t, mux, http.MethodGet, "/api/friends?q=Second", nil, token); response.Code != http.StatusOK {
		t.Fatalf("first search status=%d body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/friends?q=Second", nil, token); response.Code != http.StatusTooManyRequests {
		t.Fatalf("second search status=%d body=%s", response.Code, response.Body.String())
	}
	path := "/api/dms/" + strconv.FormatInt(second.ID, 10)
	if response := requestJSON(t, mux, http.MethodPost, path, map[string]string{"body": "hello"}, token); response.Code != http.StatusCreated {
		t.Fatalf("first message status=%d body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodPost, path, map[string]string{"body": "again"}, token); response.Code != http.StatusTooManyRequests {
		t.Fatalf("second message status=%d body=%s", response.Code, response.Body.String())
	}
}

type streamRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

func (r *streamRecorder) Flush() {
	r.ResponseRecorder.Flush()
	select {
	case r.flushed <- struct{}{}:
	default:
	}
}

func TestRegisterLoginAndMe(t *testing.T) {
	mux := authMux()
	registration := map[string]string{
		"username": "Person", "email": "Person@Example.com", "password": "correct horse", "password_confirmation": "correct horse",
	}
	response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if bytes.Contains(response.Body.Bytes(), []byte("password_hash")) || bytes.Contains(response.Body.Bytes(), []byte("correct horse")) {
		t.Fatalf("register response exposed password data: %s", response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "person@example.com", "password": "correct horse",
	}, "")
	if response.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	sessionCookie := responseCookie(t, response, "timebank_session")
	csrfCookie := responseCookie(t, response, "timebank_csrf")
	if len(cookies) != 2 || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || csrfCookie.HttpOnly || csrfCookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("login did not set protected session and CSRF cookies: %+v", cookies)
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil || login.Token == "" {
		t.Fatalf("login token missing: %s", response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("me status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("person@example.com")) {
		t.Fatalf("me response missing user: %s", response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/me?include=stats", nil, login.Token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"ranking":`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"rank":1`)) {
		t.Fatalf("profile response missing ranking: status=%d body=%s", response.Code, response.Body.String())
	}

	cookieRequest := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	cookieRequest.AddCookie(sessionCookie)
	cookieResponse := httptest.NewRecorder()
	mux.ServeHTTP(cookieResponse, cookieRequest)
	if cookieResponse.Code != http.StatusOK {
		t.Fatalf("cookie-authenticated me status = %d, want 200", cookieResponse.Code)
	}
}

func TestSuspensionRevokesPublicAndDesktopAccess(t *testing.T) {
	users := newMemoryUsers()
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens, handler.NewAbuseProtection(relaxedAbuseConfig())))
	registration := map[string]string{"username": "Person", "email": "person@example.test", "password": "correct horse", "password_confirmation": "correct horse"}
	response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "person@example.test", "password": "correct horse"}, "")
	if response.Code != http.StatusOK {
		t.Fatalf("login: %d %s", response.Code, response.Body.String())
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	users.suspended[1] = true
	response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, login.Token)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("existing token after suspension: %d", response.Code)
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "person@example.test", "password": "correct horse"}, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("login after suspension: %d", response.Code)
	}
	users.suspended[1] = false
	response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("token after restore: %d", response.Code)
	}
}

func TestSecureCookiesRequireTrustedHTTPSProxy(t *testing.T) {
	base := authMux()
	registration := map[string]string{
		"username": "Proxy Person", "email": "proxy@example.test", "password": "correct horse", "password_confirmation": "correct horse",
	}
	if response := requestJSON(t, base, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", response.Code, response.Body.String())
	}
	resolver, err := requestinfo.New("172.30.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	proxied := resolver.Middleware(base)
	loginBody, _ := json.Marshal(map[string]string{"email": "proxy@example.test", "password": "correct horse"})

	trusted := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(loginBody))
	trusted.RemoteAddr = "172.30.0.2:4567"
	trusted.Header.Set("Content-Type", "application/json")
	trusted.Header.Set("X-TimeBank-Browser", "1")
	trusted.Header.Set("X-Forwarded-Proto", "https")
	trustedResponse := httptest.NewRecorder()
	proxied.ServeHTTP(trustedResponse, trusted)
	if trustedResponse.Code != http.StatusOK {
		t.Fatalf("trusted login status=%d body=%s", trustedResponse.Code, trustedResponse.Body.String())
	}
	if !responseCookie(t, trustedResponse, "timebank_session").Secure || !responseCookie(t, trustedResponse, "timebank_csrf").Secure {
		t.Fatal("trusted HTTPS proxy did not produce Secure cookies")
	}

	untrusted := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(loginBody))
	untrusted.RemoteAddr = "198.51.100.25:4567"
	untrusted.Header.Set("Content-Type", "application/json")
	untrusted.Header.Set("X-TimeBank-Browser", "1")
	untrusted.Header.Set("X-Forwarded-Proto", "https")
	untrustedResponse := httptest.NewRecorder()
	proxied.ServeHTTP(untrustedResponse, untrusted)
	if untrustedResponse.Code != http.StatusOK {
		t.Fatalf("untrusted login status=%d body=%s", untrustedResponse.Code, untrustedResponse.Body.String())
	}
	if responseCookie(t, untrustedResponse, "timebank_session").Secure || responseCookie(t, untrustedResponse, "timebank_csrf").Secure {
		t.Fatal("untrusted X-Forwarded-Proto produced Secure cookies")
	}
}

func TestTrustedProxyClientIPIntegratesWithLoginRateLimit(t *testing.T) {
	config := relaxedAbuseConfig()
	config.LoginIP = abuse.Limit{Name: "login.proxy-test", Requests: 1, Window: time.Hour, Burst: 1}
	base := muxWithAbuse(newMemoryUsers(), config)
	resolver, err := requestinfo.New("172.30.0.2/32")
	if err != nil {
		t.Fatal(err)
	}
	proxied := resolver.Middleware(base)

	login := func(remote, forwarded, email string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"email": email, "password": "wrong password"})
		request := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewReader(body))
		request.RemoteAddr = remote
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-TimeBank-Browser", "1")
		request.Header.Set("X-Forwarded-For", forwarded)
		response := httptest.NewRecorder()
		proxied.ServeHTTP(response, request)
		return response
	}

	if response := login("172.30.0.2:4000", "203.0.113.1", "one@example.test"); response.Code != http.StatusUnauthorized {
		t.Fatalf("first proxied client status=%d body=%s", response.Code, response.Body.String())
	}
	if response := login("172.30.0.2:4001", "203.0.113.2", "two@example.test"); response.Code != http.StatusUnauthorized {
		t.Fatalf("second proxied client status=%d body=%s", response.Code, response.Body.String())
	}
	if response := login("172.30.0.2:4002", "203.0.113.1", "three@example.test"); response.Code != http.StatusTooManyRequests {
		t.Fatalf("repeated proxied client status=%d body=%s", response.Code, response.Body.String())
	}
	if response := login("198.51.100.5:5000", "203.0.113.10", "four@example.test"); response.Code != http.StatusUnauthorized {
		t.Fatalf("first direct client status=%d body=%s", response.Code, response.Body.String())
	}
	if response := login("198.51.100.5:5001", "203.0.113.11", "five@example.test"); response.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofing direct client status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestCookieMutationsRequireSessionBoundCSRFToken(t *testing.T) {
	mux := authMux()
	registration := map[string]string{
		"username": "CSRF Person", "email": "csrf@example.test", "password": "correct horse", "password_confirmation": "correct horse",
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", response.Code, response.Body.String())
	}
	login := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "csrf@example.test", "password": "correct horse"}, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", login.Code, login.Body.String())
	}
	sessionCookie := responseCookie(t, login, "timebank_session")
	csrfCookie := responseCookie(t, login, "timebank_csrf")

	request := func(csrfHeader string, includeCSRFCookie bool, fetchSite string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"action": "work"})
		req := httptest.NewRequest(http.MethodPost, "/api/time-bank", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(sessionCookie)
		if includeCSRFCookie {
			req.AddCookie(csrfCookie)
		}
		if csrfHeader != "" {
			req.Header.Set("X-CSRF-Token", csrfHeader)
		}
		if fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", fetchSite)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}

	if response := request("", true, "same-origin"); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF header status=%d body=%s", response.Code, response.Body.String())
	}
	if response := request(csrfCookie.Value, false, "same-origin"); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF cookie status=%d body=%s", response.Code, response.Body.String())
	}
	if response := request("invalid", true, "same-origin"); response.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF token status=%d body=%s", response.Code, response.Body.String())
	}
	if response := request(csrfCookie.Value, true, "cross-site"); response.Code != http.StatusForbidden {
		t.Fatalf("cross-site mutation status=%d body=%s", response.Code, response.Body.String())
	}
	if response := request(csrfCookie.Value, true, "same-origin"); response.Code != http.StatusOK {
		t.Fatalf("valid CSRF mutation status=%d body=%s", response.Code, response.Body.String())
	}

	malformed := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	malformed.Header.Set("Authorization", "not-bearer")
	malformed.AddCookie(sessionCookie)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, malformed)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("malformed Authorization fell back to cookie: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestCookieLogoutRequiresCSRFAndClearsBothCookies(t *testing.T) {
	mux := authMux()
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", map[string]string{
		"username": "Logout", "email": "logout@example.test", "password": "correct horse", "password_confirmation": "correct horse",
	}, ""); response.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", response.Code, response.Body.String())
	}
	login := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "logout@example.test", "password": "correct horse"}, "")
	sessionCookie := responseCookie(t, login, "timebank_session")
	csrfCookie := responseCookie(t, login, "timebank_csrf")

	withoutToken := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	withoutToken.AddCookie(sessionCookie)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, withoutToken)
	if response.Code != http.StatusForbidden {
		t.Fatalf("logout without CSRF status=%d body=%s", response.Code, response.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	request.AddCookie(sessionCookie)
	request.AddCookie(csrfCookie)
	request.Header.Set("X-CSRF-Token", csrfCookie.Value)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d body=%s", response.Code, response.Body.String())
	}
	for _, name := range []string{"timebank_session", "timebank_csrf"} {
		if cookie := responseCookie(t, response, name); cookie.MaxAge >= 0 {
			t.Fatalf("logout did not clear %s: %+v", name, cookie)
		}
	}
}

func TestDesktopBrowserLoginAndRefreshRotation(t *testing.T) {
	mux := authMux()
	registration := map[string]string{"email": "desktop@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusCreated {
		t.Fatalf("register status = %d; body=%s", response.Code, response.Body.String())
	}
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "desktop@example.com", "password": "correct horse"}, "")
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d; body=%s", loginResponse.Code, loginResponse.Body.String())
	}
	verifier := strings.Repeat("v", 64)
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	redirectURI := "http://127.0.0.1:45123/callback"
	authorizePath := "/desktop/authorize?" + url.Values{
		"redirect_uri": {redirectURI}, "state": {strings.Repeat("s", 32)},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}.Encode()
	authorizeRequest := httptest.NewRequest(http.MethodGet, authorizePath, nil)
	authorizeRequest.AddCookie(loginResponse.Result().Cookies()[0])
	authorizeResponse := httptest.NewRecorder()
	mux.ServeHTTP(authorizeResponse, authorizeRequest)
	if authorizeResponse.Code != http.StatusSeeOther {
		t.Fatalf("authorize status = %d; body=%s", authorizeResponse.Code, authorizeResponse.Body.String())
	}
	loginDestination, err := url.Parse(authorizeResponse.Header().Get("Location"))
	if err != nil || loginDestination.Path != "/login" {
		t.Fatalf("desktop authorization did not require browser login: %q", authorizeResponse.Header().Get("Location"))
	}
	authorizeAgain := httptest.NewRequest(http.MethodGet, loginDestination.Query().Get("next"), nil)
	authorizeAgain.AddCookie(loginResponse.Result().Cookies()[0])
	authorizeResponse = httptest.NewRecorder()
	mux.ServeHTTP(authorizeResponse, authorizeAgain)
	destination, err := url.Parse(authorizeResponse.Header().Get("Location"))
	if err != nil || destination.Query().Get("code") == "" {
		t.Fatalf("authorization redirect missing code: %q", authorizeResponse.Header().Get("Location"))
	}
	exchange := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", map[string]string{
		"grant_type": "authorization_code", "code": destination.Query().Get("code"),
		"code_verifier": verifier, "redirect_uri": redirectURI,
	}, "")
	if exchange.Code != http.StatusOK {
		t.Fatalf("exchange status = %d; body=%s", exchange.Code, exchange.Body.String())
	}
	var first struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(exchange.Body.Bytes(), &first); err != nil || first.AccessToken == "" || first.RefreshToken == "" {
		t.Fatalf("desktop tokens missing: %s", exchange.Body.String())
	}
	if replay := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", map[string]string{
		"grant_type": "authorization_code", "code": destination.Query().Get("code"),
		"code_verifier": verifier, "redirect_uri": redirectURI,
	}, ""); replay.Code != http.StatusUnauthorized {
		t.Fatalf("authorization code replay status = %d, want 401", replay.Code)
	}
	refresh := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", map[string]string{
		"grant_type": "refresh_token", "refresh_token": first.RefreshToken,
	}, "")
	if refresh.Code != http.StatusOK || strings.Contains(refresh.Body.String(), first.RefreshToken) {
		t.Fatalf("refresh did not rotate token: status=%d body=%s", refresh.Code, refresh.Body.String())
	}
	if replay := requestJSON(t, mux, http.MethodPost, "/api/desktop/token", map[string]string{
		"grant_type": "refresh_token", "refresh_token": first.RefreshToken,
	}, ""); replay.Code != http.StatusUnauthorized {
		t.Fatalf("refresh token replay status = %d, want 401", replay.Code)
	}
}

func TestLoginAndPresenceRecordActivity(t *testing.T) {
	users := newMemoryUsers()
	hash, err := auth.HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	created, _ := users.Create(context.Background(), "present@example.com", "Present", hash, user.TimeBankInitial{Mode: "idle"})
	users.lastSeen[created.ID] = time.Now().Add(-24 * time.Hour)
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))

	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": created.Email, "password": "correct horse"}, "")
	if loginResponse.Code != http.StatusOK || time.Since(users.lastSeen[created.ID]) > time.Second {
		t.Fatalf("login did not record recent activity: status=%d last_seen=%s", loginResponse.Code, users.lastSeen[created.ID])
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	users.lastSeen[created.ID] = time.Now().Add(-24 * time.Hour)
	const clientID = "test-client-0001"
	response := requestJSON(t, mux, http.MethodPost, "/api/presence", map[string]string{"client_id": clientID}, login.Token)
	if response.Code != http.StatusNoContent || time.Since(users.lastSeen[created.ID]) > time.Second {
		t.Fatalf("presence did not record recent activity: status=%d last_seen=%s", response.Code, users.lastSeen[created.ID])
	}
	if _, ok := users.presences[created.ID][clientID]; !ok {
		t.Fatal("presence heartbeat did not create its client session")
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/presence/leave?client_id="+clientID, nil, login.Token)
	if response.Code != http.StatusNoContent || len(users.presences[created.ID]) != 0 {
		t.Fatalf("presence leave status=%d sessions=%v", response.Code, users.presences[created.ID])
	}
	_ = users.HeartbeatPresence(context.Background(), created.ID, clientID)
	_ = users.HeartbeatPresence(context.Background(), created.ID, "test-client-0002")
	response = requestJSON(t, mux, http.MethodPost, "/api/presence/leave?client_id="+clientID, nil, login.Token)
	online, _ := users.IsOnline(context.Background(), created.ID)
	if response.Code != http.StatusNoContent || !online {
		t.Fatalf("closing one of two tabs status=%d online=%v", response.Code, online)
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/logout", nil, login.Token)
	if response.Code != http.StatusNoContent || len(users.presences[created.ID]) != 0 {
		t.Fatalf("logout status=%d sessions=%v", response.Code, users.presences[created.ID])
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/presence", nil, login.Token); response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("presence GET status=%d allow=%q", response.Code, response.Header().Get("Allow"))
	}
}

func TestAccountPasswordChangeRequiresPasskeyProofAndRevokesToken(t *testing.T) {
	users := newMemoryUsers()
	mux := muxWithAbuse(users, relaxedAbuseConfig())
	registration := map[string]string{"email": "before@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	requestJSON(t, mux, http.MethodPost, "/api/register", registration, "")
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "before@example.com", "password": "correct horse"}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}

	settings := map[string]any{"display_name": "Clocksmith", "bio": "", "country_code": "", "accent_color": "#a0c3ec", "banner_preset": "midnight", "visibility": "public", "allow_friend_requests": false}
	response := requestJSON(t, mux, http.MethodPatch, "/api/me/settings", settings, login.Token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"allow_friend_requests":false`)) {
		t.Fatalf("settings status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPatch, "/api/me/account", map[string]string{"current_password": "wrong password", "new_password": "new password"}, login.Token)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong current password status=%d", response.Code)
	}
	response = requestJSON(t, mux, http.MethodPatch, "/api/me/account", map[string]string{"current_password": "correct horse", "new_password": "new password"}, login.Token)
	if response.Code != http.StatusForbidden {
		t.Fatalf("password change without proof status=%d", response.Code)
	}
	proof := grantStepUp(t, users, login.Token, 1, "password-change")
	response = requestCookieJSON(t, mux, http.MethodPatch, "/api/me/account", map[string]string{"current_password": "correct horse", "new_password": "new password", "proof_id": proof["proof_id"], "proof_token": proof["proof_token"]}, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("account update status=%d body=%s", response.Code, response.Body.String())
	}
	if response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, login.Token); response.Code != http.StatusUnauthorized {
		t.Fatalf("old token status=%d", response.Code)
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"username": "before", "password": "new password"}, "")
	if response.Code != http.StatusOK {
		t.Fatalf("new login status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestAccountDeletionRequiresPermissionAndExactUsername(t *testing.T) {
	users := newMemoryUsers()
	mux := muxWithAbuse(users, relaxedAbuseConfig())
	registration := map[string]string{"username": "Person", "email": "delete-me@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", response.Code, response.Body.String())
	}
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "delete-me@example.com", "password": "correct horse"}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/me/settings", nil, login.Token); response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"can_self_delete":false`)) {
		t.Fatalf("default permission status=%d body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodDelete, "/api/me/account", map[string]string{"username": "Person"}, login.Token); response.Code != http.StatusForbidden {
		t.Fatalf("default deletion status=%d body=%s", response.Code, response.Body.String())
	}
	for _, path := range []string{"/api/me/account", "/api/me/settings"} {
		if response := requestJSON(t, mux, http.MethodPatch, path, map[string]bool{"can_self_delete": true}, login.Token); response.Code != http.StatusBadRequest {
			t.Fatalf("public permission change %s status=%d body=%s", path, response.Code, response.Body.String())
		}
	}
	for id, account := range users.byID {
		account.CanSelfDelete = true
		users.byID[id] = account
	}

	if response := requestJSON(t, mux, http.MethodDelete, "/api/me/account", map[string]string{}, login.Token); response.Code != http.StatusBadRequest {
		t.Fatalf("missing username status=%d body=%s", response.Code, response.Body.String())
	}
	proof := grantStepUp(t, users, login.Token, 1, "self-delete")
	if response := requestCookieJSON(t, mux, http.MethodDelete, "/api/me/account", map[string]string{"username": "person", "proof_id": proof["proof_id"], "proof_token": proof["proof_token"]}, login.Token); response.Code != http.StatusBadRequest {
		t.Fatalf("case-mismatched username status=%d body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodDelete, "/api/me/account", map[string]string{"username": "Person", "unexpected": "field"}, login.Token); response.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status=%d body=%s", response.Code, response.Body.String())
	}

	proof = grantStepUp(t, users, login.Token, 1, "self-delete")
	response := requestCookieJSON(t, mux, http.MethodDelete, "/api/me/account", map[string]string{"username": "Person", "proof_id": proof["proof_id"], "proof_token": proof["proof_token"]}, login.Token)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 2 || responseCookie(t, response, "timebank_session").MaxAge >= 0 || responseCookie(t, response, "timebank_csrf").MaxAge >= 0 {
		t.Fatalf("delete did not clear session and CSRF cookies: %+v", cookies)
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/me", nil, login.Token); response.Code != http.StatusUnauthorized {
		t.Fatalf("deleted account remained accessible: status=%d body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/friends", nil, login.Token); response.Code != http.StatusUnauthorized {
		t.Fatalf("deleted account token remained authorized: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestAccountEndpointAdvertisesSupportedMethods(t *testing.T) {
	mux := authMux()
	requestJSON(t, mux, http.MethodPost, "/api/register", map[string]string{"email": "methods@example.com", "password": "correct horse", "password_confirmation": "correct horse"}, "")
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": "methods@example.com", "password": "correct horse"}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	response := requestJSON(t, mux, http.MethodPut, "/api/me/account", nil, login.Token)
	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "PATCH, DELETE" {
		t.Fatalf("method response status=%d allow=%q body=%s", response.Code, response.Header().Get("Allow"), response.Body.String())
	}
}

func TestLeaderboardIsPublicAndPaged(t *testing.T) {
	mux := authMux()
	requestJSON(t, mux, http.MethodPost, "/api/register", map[string]string{"username": "Person", "email": "ranked@example.com", "password": "correct horse", "password_confirmation": "correct horse"}, "")
	request := httptest.NewRequest(http.MethodGet, "/api/leaderboard?metric=total&page=1", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"page_size":50`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"display_name":"Person"`)) {
		t.Fatalf("leaderboard status=%d body=%s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/api/leaderboard?metric=invalid", nil)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid metric status=%d", response.Code)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/leaderboard?direction=sideways", nil)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid direction status=%d", response.Code)
	}
}

func TestFriendRequestAcceptAndDelete(t *testing.T) {
	users := newMemoryUsers()
	first, _ := users.Create(context.Background(), "first@example.com", "First", "hash", user.TimeBankInitial{Mode: "idle"})
	second, _ := users.Create(context.Background(), "second@example.com", "Second", "hash", user.TimeBankInitial{Mode: "idle"})
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	firstToken, _ := tokens.Create(first.ID)
	secondToken, _ := tokens.Create(second.ID)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))

	response := requestJSON(t, mux, http.MethodPost, "/api/friends/2", nil, firstToken)
	if response.Code != http.StatusCreated {
		t.Fatalf("request status=%d body=%s", response.Code, response.Body.String())
	}

	response = requestJSON(t, mux, http.MethodPost, "/api/friends/1/accept", nil, secondToken)
	if response.Code != http.StatusOK {
		t.Fatalf("accept status=%d body=%s", response.Code, response.Body.String())
	}

	request := httptest.NewRequest(http.MethodGet, "/api/friends", nil)
	request.Header.Set("Authorization", "Bearer "+firstToken)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"relationship":"friend"`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"rank":1`)) {
		t.Fatalf("friends status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodDelete, "/api/friends/2", nil)
	request.Header.Set("Authorization", "Bearer "+firstToken)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFriendsReportRecentAndCappedPresence(t *testing.T) {
	users := newMemoryUsers()
	viewer, _ := users.Create(context.Background(), "viewer@example.com", "Viewer", "hash", user.TimeBankInitial{Mode: "idle"})
	friend, _ := users.Create(context.Background(), "friend@example.com", "Friend", "hash", user.TimeBankInitial{Mode: "idle"})
	users.friendships[memoryPair(viewer.ID, friend.ID)] = memoryFriendship{requestedBy: viewer.ID, accepted: true}
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	token, _ := tokens.Create(viewer.ID)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))

	users.lastSeen[friend.ID] = time.Now().Add(-8 * 24 * time.Hour)
	users.presences[friend.ID] = map[string]time.Time{"old-client-00001": time.Now().Add(-3 * time.Minute)}
	response := requestJSON(t, mux, http.MethodGet, "/api/friends", nil, token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"online":false`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"last_seen_days":8`)) {
		t.Fatalf("offline presence status=%d body=%s", response.Code, response.Body.String())
	}

	users.lastSeen[friend.ID] = time.Now().Add(-time.Minute)
	users.presences[friend.ID]["old-client-00001"] = time.Now().Add(-time.Minute)
	response = requestJSON(t, mux, http.MethodGet, "/api/friends", nil, token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"online":true`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"last_seen_days":0`)) {
		t.Fatalf("online presence status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFriendsOnlyProfileRequiresAcceptedFriend(t *testing.T) {
	users := newMemoryUsers()
	viewer, _ := users.Create(context.Background(), "viewer@example.com", "Viewer", "hash", user.TimeBankInitial{Mode: "idle"})
	owner, _ := users.Create(context.Background(), "owner@example.com", "Owner", "hash", user.TimeBankInitial{Mode: "idle"})
	profile := users.profiles[owner.ID]
	profile.Visibility = user.VisibilityFriendsOnly
	users.profiles[owner.ID] = profile
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	viewerToken, _ := tokens.Create(viewer.ID)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))

	request := httptest.NewRequest(http.MethodGet, "/api/profiles/2", nil)
	request.Header.Set("Authorization", "Bearer "+viewerToken)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-friend status=%d, want 403", response.Code)
	}

	_ = users.RequestFriend(context.Background(), viewer.ID, owner.ID)
	_ = users.AcceptFriend(context.Background(), owner.ID, viewer.ID)
	request = httptest.NewRequest(http.MethodGet, "/api/profiles/2", nil)
	request.Header.Set("Authorization", "Bearer "+viewerToken)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("friend status=%d body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`"is_friend":true`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"can_request_friend":false`)) {
		t.Fatalf("friend profile did not report relationship state: %s", response.Body.String())
	}
}

func TestRegistrationImportsLocalTimeBankAndActionsRequireAuthentication(t *testing.T) {
	mux := authMux()
	registration := map[string]any{
		"username": "Timer", "email": "timer@example.com", "password": "correct horse", "password_confirmation": "correct horse",
		"time_bank": map[string]any{
			"balance_seconds": 125, "mode": "idle", "activity_mode": "working", "activity_elapsed_seconds": 300,
		},
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "timer@example.com", "password": "correct horse",
	}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil || login.Token == "" {
		t.Fatalf("login failed: %s", loginResponse.Body.String())
	}
	response := requestJSON(t, mux, http.MethodGet, "/api/time-bank", nil, login.Token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"balance_seconds":125`)) {
		t.Fatalf("imported HabitReserve missing: status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/time-bank", map[string]string{"action": "play"}, login.Token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"mode":"playing"`)) {
		t.Fatalf("play action failed: status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/time-bank", map[string]any{
		"action": "stop", "expected_version": 1, "client_action_at": time.Now().UTC(),
	}, login.Token)
	if response.Code != http.StatusConflict {
		t.Fatalf("stale timer action status=%d, want 409; body=%s", response.Code, response.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/time-bank", nil, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated HabitReserve status = %d, want 401", response.Code)
	}
}

func TestRegistrationValidatesPreciseGuestTimer(t *testing.T) {
	mux := authMux()
	endedAt := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
	startedAt := endedAt.Add(-600 * time.Millisecond)
	registration := map[string]any{
		"username": "Precise Timer", "email": "precise@example.com", "password": "correct horse", "password_confirmation": "correct horse",
		"time_bank": map[string]any{
			"balance_seconds": 0, "balance_milliseconds": -600,
			"mode": "idle", "activity_mode": "playing",
			"activity_elapsed_seconds": 0, "activity_elapsed_milliseconds": 600,
			"sessions": []map[string]any{{
				"mode": "playing", "started_at": startedAt, "ended_at": endedAt,
				"duration_seconds": 0, "duration_milliseconds": 600,
			}},
		},
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusCreated {
		t.Fatalf("precise guest register status=%d body=%s", response.Code, response.Body.String())
	}
	invalid := registration["time_bank"].(map[string]any)
	invalid["balance_milliseconds"] = -1600
	registration["email"] = "invalid-precise@example.com"
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", registration, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("inconsistent precise balance status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestTimeBankV2ContractAndIdempotentAction(t *testing.T) {
	users := newMemoryUsers()
	account, err := users.Create(context.Background(), "v2@example.com", "Timer V2", "hash", user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	token, err := tokens.Create(account.ID)
	if err != nil {
		t.Fatal(err)
	}
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))
	get := requestJSON(t, mux, http.MethodGet, "/api/time-bank/v2", nil, token)
	if get.Code != http.StatusOK || !bytes.Contains(get.Body.Bytes(), []byte(`"balance_ms_at_boundary":0`)) ||
		!bytes.Contains(get.Body.Bytes(), []byte(`"boundary_at"`)) {
		t.Fatalf("v2 GET status=%d body=%s", get.Code, get.Body.String())
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/time-bank/v2", map[string]any{
		"action": "work", "expected_version": 1,
	}, token); response.Code != http.StatusBadRequest {
		t.Fatalf("missing action ID status=%d", response.Code)
	}
	input := map[string]any{
		"action": "work", "action_id": "550e8400-e29b-41d4-a716-446655440000", "expected_version": 1,
	}
	first := requestJSON(t, mux, http.MethodPost, "/api/time-bank/v2", input, token)
	if first.Code != http.StatusOK || !bytes.Contains(first.Body.Bytes(), []byte(`"version":2`)) {
		t.Fatalf("v2 action status=%d body=%s", first.Code, first.Body.String())
	}
	replay := requestJSON(t, mux, http.MethodPost, "/api/time-bank/v2", input, token)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("v2 replay status=%d body=%s", replay.Code, replay.Body.String())
	}
	if changed := requestJSON(t, mux, http.MethodPost, "/api/time-bank/v2", map[string]any{
		"action": "work", "action_id": input["action_id"], "expected_version": 2,
	}, token); changed.Code != http.StatusConflict {
		t.Fatalf("same action ID with changed command status=%d", changed.Code)
	}
	conflict := requestJSON(t, mux, http.MethodPost, "/api/time-bank/v2", map[string]any{
		"action": "stop", "action_id": "550e8400-e29b-41d4-a716-446655440001", "expected_version": 1,
	}, token)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("v2 stale version status=%d", conflict.Code)
	}
	if response := requestJSON(t, mux, http.MethodGet, "/api/time-bank/v2", nil, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("v2 unauthenticated status=%d", response.Code)
	}
	if response := requestJSON(t, mux, http.MethodPut, "/api/time-bank/v2", nil, token); response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("v2 method status=%d allow=%q", response.Code, response.Header().Get("Allow"))
	}
}

func TestTimeBankEventStreamSendsInitialState(t *testing.T) {
	mux := authMux()
	registration := map[string]string{
		"email": "stream@example.com", "password": "correct horse", "password_confirmation": "correct horse",
	}
	requestJSON(t, mux, http.MethodPost, "/api/register", registration, "")
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "stream@example.com", "password": "correct horse",
	}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/api/time-bank/events", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	recorder := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() { mux.ServeHTTP(recorder, req); close(done) }()
	select {
	case <-recorder.flushed:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("timed out waiting for initial event")
	}
	cancel()
	<-done
	if got := recorder.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("content type = %q, want text/event-stream", got)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("event: state")) {
		t.Fatalf("initial state event missing: %s", recorder.Body.String())
	}
}

func TestTimeBankEventStreamClosesDuringShutdown(t *testing.T) {
	mux, authHandler := authMuxWithHandler()
	registration := map[string]string{
		"email": "shutdown@example.com", "password": "correct horse", "password_confirmation": "correct horse",
	}
	requestJSON(t, mux, http.MethodPost, "/api/register", registration, "")
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "shutdown@example.com", "password": "correct horse",
	}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil || login.Token == "" {
		t.Fatalf("login failed: %s", loginResponse.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/time-bank/events", nil)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	recorder := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() { mux.ServeHTTP(recorder, req); close(done) }()
	select {
	case <-recorder.flushed:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for initial event")
	}

	authHandler.CloseEventStreams()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("event stream did not close during shutdown")
	}
	// Closing twice must be safe if shutdown cleanup is called more than once.
	authHandler.CloseEventStreams()
}

func TestTimeBankV2EventStreamSendsBoundaryAndCloses(t *testing.T) {
	users := newMemoryUsers()
	account, _ := users.Create(context.Background(), "v2-stream@example.com", "V2 Stream", "hash", user.TimeBankInitial{Mode: "idle"})
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	token, _ := tokens.Create(account.ID)
	authHandler := handler.NewAuthHandler(users, tokens)
	mux := handler.NewMux(authHandler)
	req := httptest.NewRequest(http.MethodGet, "/api/time-bank/v2/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() { mux.ServeHTTP(recorder, req); close(done) }()
	select {
	case <-recorder.flushed:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for V2 timer state")
	}
	authHandler.CloseEventStreams()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("V2 timer event stream did not close")
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte(`"balance_ms_at_boundary":0`)) {
		t.Fatalf("V2 initial boundary missing: %s", recorder.Body.String())
	}
}

func TestRegisterValidationAndDuplicateEmail(t *testing.T) {
	mux := authMux()
	missingUsername := map[string]string{"email": "missing-username@example.com", "password": "long-enough", "password_confirmation": "long-enough"}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register?strict=1", missingUsername, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("missing username status = %d, want 400; body=%s", response.Code, response.Body.String())
	}
	tests := []struct {
		name string
		body map[string]string
	}{
		{"invalid email", map[string]string{"email": "not-an-email", "password": "long-enough", "password_confirmation": "long-enough"}},
		{"short password", map[string]string{"email": "a@example.com", "password": "short", "password_confirmation": "short"}},
		{"mismatch", map[string]string{"email": "a@example.com", "password": "long-enough", "password_confirmation": "different-one"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := requestJSON(t, mux, http.MethodPost, "/api/register", test.body, "")
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", response.Code, response.Body.String())
			}
		})
	}

	valid := map[string]string{"username": "Person", "email": "duplicate@example.com", "password": "long-enough", "password_confirmation": "long-enough"}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", valid, ""); response.Code != http.StatusCreated {
		t.Fatalf("first register status = %d, want 201", response.Code)
	}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", valid, ""); response.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409; body=%s", response.Code, response.Body.String())
	}
	duplicateUsername := map[string]string{"username": "Person", "email": "another@example.com", "password": "long-enough", "password_confirmation": "long-enough"}
	if response := requestJSON(t, mux, http.MethodPost, "/api/register", duplicateUsername, ""); response.Code != http.StatusConflict {
		t.Fatalf("duplicate username status = %d, want 409; body=%s", response.Code, response.Body.String())
	}
}

func TestLoginAndMeRejectBadAuthentication(t *testing.T) {
	mux := authMux()
	valid := map[string]string{"email": "person@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	requestJSON(t, mux, http.MethodPost, "/api/register", valid, "")

	response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "person@example.com", "password": "wrong password",
	}, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-password status = %d, want 401", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/me", nil, "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("missing-token status = %d, want 401", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("error content type = %q, want application/json", got)
	}
}

func TestProfileSettingsAndPrivacy(t *testing.T) {
	mux := authMux()
	valid := map[string]string{"email": "person@example.com", "password": "correct horse", "password_confirmation": "correct horse"}
	requestJSON(t, mux, http.MethodPost, "/api/register", valid, "")
	loginResponse := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{
		"email": "person@example.com", "password": "correct horse",
	}, "")
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}

	update := map[string]string{
		"display_name": "Clocksmith", "bio": "Making time visible.", "country_code": "US",
		"accent_color": "#ff7a17", "visibility": "private",
		"banner_preset": "sunset",
	}
	invalidUpdate := make(map[string]string, len(update))
	for key, value := range update {
		invalidUpdate[key] = value
	}
	invalidUpdate["banner_preset"] = "unknown"
	if response := requestJSON(t, mux, http.MethodPatch, "/api/me/settings", invalidUpdate, login.Token); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid banner status = %d, want 400", response.Code)
	}
	response := requestJSON(t, mux, http.MethodPatch, "/api/me/settings", update, login.Token)
	if response.Code != http.StatusOK {
		t.Fatalf("settings status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/profiles/1", nil, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("private guest profile status = %d, want 403", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/profiles/1", nil, login.Token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("Clocksmith")) {
		t.Fatalf("owner profile status = %d; body=%s", response.Code, response.Body.String())
	}
}

func TestDirectMessagesRespectRecipientVisibilityAndTrackReads(t *testing.T) {
	mux := authMux()
	register := func(email string) string {
		credentials := map[string]string{"email": email, "password": "correct horse", "password_confirmation": "correct horse"}
		if response := requestJSON(t, mux, http.MethodPost, "/api/register", credentials, ""); response.Code != http.StatusCreated {
			t.Fatalf("register %s: %d %s", email, response.Code, response.Body.String())
		}
		response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": email, "password": "correct horse"}, "")
		var result struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Token
	}
	firstToken := register("sender@example.com")
	secondToken := register("recipient@example.com")

	response := requestJSON(t, mux, http.MethodPost, "/api/dms/2", map[string]string{"body": "Hello there"}, firstToken)
	if response.Code != http.StatusCreated || !bytes.Contains(response.Body.Bytes(), []byte(`"is_mine":true`)) {
		t.Fatalf("public DM status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms/1", nil, secondToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"is_mine":false`)) {
		t.Fatalf("recipient message direction status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms", nil, secondToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"unread_count":1`)) {
		t.Fatalf("recipient unread conversation status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/dms/1/read", map[string]int64{"up_to_message_id": 1}, secondToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"up_to_message_id":1`)) {
		t.Fatalf("read status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms/2", nil, firstToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"read_at"`)) || !bytes.Contains(response.Body.Bytes(), []byte(`"current_user_id":1`)) {
		t.Fatalf("history missing receipt: status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms", nil, secondToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"unread_count":0`)) {
		t.Fatalf("read conversation count status=%d body=%s", response.Code, response.Body.String())
	}

	privateSettings := map[string]any{"display_name": "Recipient", "bio": "", "country_code": "", "accent_color": "#a0c3ec", "banner_preset": "midnight", "visibility": "private", "allow_friend_requests": true}
	if response = requestJSON(t, mux, http.MethodPatch, "/api/me/settings", privateSettings, secondToken); response.Code != http.StatusOK {
		t.Fatalf("private settings status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/dms/2", map[string]string{"body": "Blocked"}, firstToken)
	if response.Code != http.StatusForbidden {
		t.Fatalf("private DM status=%d, want 403; body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms/2", nil, firstToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("Hello there")) {
		t.Fatalf("existing history unavailable: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDemoAccountCannotSendDirectMessages(t *testing.T) {
	users := newMemoryUsers()
	demo, err := users.Create(context.Background(), "demo@example.com", "Demo", "hash", user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	demo.IsDemo = true
	users.byID[demo.ID] = demo
	recipient, err := users.Create(context.Background(), "recipient@example.com", "Recipient", "hash", user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	demoToken, _ := tokens.Create(demo.ID)
	recipientToken, _ := tokens.Create(recipient.ID)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens, handler.NewAbuseProtection(relaxedAbuseConfig())))
	demoPath := "/api/dms/" + strconv.FormatInt(demo.ID, 10)
	recipientPath := "/api/dms/" + strconv.FormatInt(recipient.ID, 10)

	response := requestJSON(t, mux, http.MethodGet, "/api/friends?q=Recipient", nil, demoToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"can_send_messages":false`)) {
		t.Fatalf("demo friends status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/friends?q=Demo", nil, recipientToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"can_send_messages":true`)) {
		t.Fatalf("regular friends status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, recipientPath, nil, demoToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"can_message":false`)) {
		t.Fatalf("demo conversation status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, recipientPath, map[string]string{"body": "demo message"}, demoToken)
	if response.Code != http.StatusForbidden || len(users.messages) != 0 {
		t.Fatalf("demo send status=%d messages=%d body=%s", response.Code, len(users.messages), response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, recipientPath+"/typing", map[string]bool{"active": true}, demoToken)
	if response.Code != http.StatusForbidden {
		t.Fatalf("demo typing status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, demoPath, map[string]string{"body": "hello demo"}, recipientToken)
	if response.Code != http.StatusCreated || len(users.messages) != 1 {
		t.Fatalf("incoming demo message status=%d messages=%d body=%s", response.Code, len(users.messages), response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, recipientPath, nil, demoToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("hello demo")) || !bytes.Contains(response.Body.Bytes(), []byte(`"can_message":false`)) {
		t.Fatalf("demo history status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, recipientPath+"/read", map[string]int64{"up_to_message_id": 1}, demoToken)
	if response.Code != http.StatusOK {
		t.Fatalf("demo read receipt status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestSystemAnnouncementsHaveDedicatedReadOnlyFeed(t *testing.T) {
	users := newMemoryUsers()
	account, err := users.Create(context.Background(), "reader@example.com", "Reader", "hash", user.TimeBankInitial{Mode: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	users.announcements = []user.SystemAnnouncement{{ID: 1, Body: "Planned maintenance tonight.", CreatedAt: time.Now().UTC()}}
	tokens := auth.NewTokenManager("unit-test-secret", time.Hour)
	token, _ := tokens.Create(account.ID)
	mux := handler.NewMux(handler.NewAuthHandler(users, tokens))

	response := requestJSON(t, mux, http.MethodGet, "/api/friends", nil, token)
	if response.Code != http.StatusOK || bytes.Contains(response.Body.Bytes(), []byte("Announcement")) {
		t.Fatalf("announcements leaked into friends: status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms", nil, token)
	if response.Code != http.StatusOK || bytes.Contains(response.Body.Bytes(), []byte("Planned maintenance tonight.")) {
		t.Fatalf("announcements leaked into direct messages: status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/dms/-1", nil, token)
	if response.Code != http.StatusNotFound {
		t.Fatalf("legacy announcement DM status=%d, want 404", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/announcements", nil, token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("Planned maintenance tonight.")) || !bytes.Contains(response.Body.Bytes(), []byte(`"unread_count":1`)) {
		t.Fatalf("announcement history status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/announcements", map[string]string{"body": "reply"}, token)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("public announcement write status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/announcements/read", map[string]int64{"up_to_announcement_id": 0}, token)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid announcement read status=%d body=%s", response.Code, response.Body.String())
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/announcements/read", map[string]int64{"up_to_announcement_id": 1}, token)
	if response.Code != http.StatusNoContent || users.announcements[0].ReadAt == nil {
		t.Fatalf("announcement read status=%d", response.Code)
	}
	response = requestJSON(t, mux, http.MethodGet, "/api/announcements/unread-count", nil, token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"unread_count":0`)) {
		t.Fatalf("announcement unread status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestDirectMessageReadReceiptStopsAtDisplayedMessage(t *testing.T) {
	mux := authMux()
	register := func(email string) string {
		credentials := map[string]string{"email": email, "password": "correct horse", "password_confirmation": "correct horse"}
		if response := requestJSON(t, mux, http.MethodPost, "/api/register", credentials, ""); response.Code != http.StatusCreated {
			t.Fatalf("register %s: %d %s", email, response.Code, response.Body.String())
		}
		response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": email, "password": "correct horse"}, "")
		var result struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Token
	}
	senderToken := register("boundary-sender@example.com")
	readerToken := register("boundary-reader@example.com")

	for _, body := range []string{"Displayed", "Arrived during the read request"} {
		response := requestJSON(t, mux, http.MethodPost, "/api/dms/2", map[string]string{"body": body}, senderToken)
		if response.Code != http.StatusCreated {
			t.Fatalf("send %q: status=%d body=%s", body, response.Code, response.Body.String())
		}
	}
	response := requestJSON(t, mux, http.MethodPost, "/api/dms/1/read", map[string]int64{"up_to_message_id": 1}, readerToken)
	if response.Code != http.StatusOK {
		t.Fatalf("read status=%d body=%s", response.Code, response.Body.String())
	}
	var receiptResponse struct {
		Receipt user.DirectMessageReadReceipt `json:"receipt"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &receiptResponse); err != nil {
		t.Fatal(err)
	}
	if receiptResponse.Receipt.ReaderID != 2 || receiptResponse.Receipt.UpToMessageID != 1 || receiptResponse.Receipt.ReadAt.IsZero() {
		t.Fatalf("unexpected receipt: %+v", receiptResponse.Receipt)
	}

	response = requestJSON(t, mux, http.MethodGet, "/api/dms/2", nil, senderToken)
	var history struct {
		Messages []user.DirectMessage `json:"messages"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &history); err != nil {
		t.Fatal(err)
	}
	if len(history.Messages) != 2 || history.Messages[0].ReadAt == nil || history.Messages[1].ReadAt != nil {
		t.Fatalf("receipt crossed its boundary: %+v", history.Messages)
	}

	response = requestJSON(t, mux, http.MethodPost, "/api/dms/1/read", map[string]int64{"up_to_message_id": 0}, readerToken)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("zero read boundary status=%d, want 400; body=%s", response.Code, response.Body.String())
	}
}

func TestDirectMessageEventStreamDeliversTyping(t *testing.T) {
	mux := authMux()
	register := func(email string) string {
		credentials := map[string]string{"email": email, "password": "correct horse", "password_confirmation": "correct horse"}
		requestJSON(t, mux, http.MethodPost, "/api/register", credentials, "")
		response := requestJSON(t, mux, http.MethodPost, "/api/login", map[string]string{"email": email, "password": "correct horse"}, "")
		var result struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Token
	}
	senderToken := register("typing-sender@example.com")
	recipientToken := register("typing-recipient@example.com")
	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(http.MethodGet, "/api/dm-events", nil).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer "+recipientToken)
	recorder := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() { mux.ServeHTTP(recorder, request); close(done) }()
	select {
	case <-recorder.flushed:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("DM stream did not connect")
	}
	response := requestJSON(t, mux, http.MethodPost, "/api/dms/2/typing", map[string]bool{"active": true}, senderToken)
	if response.Code != http.StatusNoContent {
		cancel()
		t.Fatalf("typing status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case <-recorder.flushed:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("typing event was not delivered")
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/dms/2/typing", map[string]bool{"active": false}, senderToken)
	if response.Code != http.StatusNoContent {
		cancel()
		t.Fatalf("typing stop status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case <-recorder.flushed:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("typing stop event was not delivered")
	}
	cancel()
	<-done
	if !bytes.Contains(recorder.Body.Bytes(), []byte(`"type":"typing","from_id":1`)) ||
		!bytes.Contains(recorder.Body.Bytes(), []byte(`"active":true,"expires_at"`)) ||
		!bytes.Contains(recorder.Body.Bytes(), []byte(`"active":false`)) {
		t.Fatalf("typing event missing: %s", recorder.Body.String())
	}

	senderContext, cancelSender := context.WithCancel(context.Background())
	senderRequest := httptest.NewRequest(http.MethodGet, "/api/dm-events", nil).WithContext(senderContext)
	senderRequest.Header.Set("Authorization", "Bearer "+senderToken)
	senderRecorder := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan struct{}, 1)}
	senderDone := make(chan struct{})
	go func() { mux.ServeHTTP(senderRecorder, senderRequest); close(senderDone) }()
	select {
	case <-senderRecorder.flushed:
	case <-time.After(time.Second):
		cancelSender()
		t.Fatal("sender DM stream did not connect")
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/dms/2", map[string]string{"body": "Read me"}, senderToken)
	if response.Code != http.StatusCreated {
		cancelSender()
		t.Fatalf("message status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case <-senderRecorder.flushed:
	case <-time.After(time.Second):
		cancelSender()
		t.Fatal("sender did not receive message event")
	}
	response = requestJSON(t, mux, http.MethodPost, "/api/dms/1/read", map[string]int64{"up_to_message_id": 1}, recipientToken)
	if response.Code != http.StatusOK {
		cancelSender()
		t.Fatalf("read status=%d body=%s", response.Code, response.Body.String())
	}
	select {
	case <-senderRecorder.flushed:
	case <-time.After(time.Second):
		cancelSender()
		t.Fatal("read event was not delivered")
	}
	cancelSender()
	<-senderDone
	if !bytes.Contains(senderRecorder.Body.Bytes(), []byte(`"type":"read","from_id":2`)) ||
		!bytes.Contains(senderRecorder.Body.Bytes(), []byte(`"up_to_message_id":1`)) {
		t.Fatalf("read event missing: %s", senderRecorder.Body.String())
	}
}

var _ user.Store = (*memoryUsers)(nil)
