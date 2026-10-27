package user

import (
	"context"
	"errors"
	"time"
)

var (
	ErrEmailExists          = errors.New("email already exists")
	ErrDisplayNameExists    = errors.New("display name already exists")
	ErrNotFound             = errors.New("user not found")
	ErrSuspended            = errors.New("account suspended")
	ErrConflict             = errors.New("relationship already exists")
	ErrTimeBankConflict     = errors.New("HabitReserve state changed")
	ErrForbidden            = errors.New("operation not allowed")
	ErrConfirmationMismatch = errors.New("confirmation does not match")
)

type User struct {
	ID             int64     `json:"id"`
	LoginName      string    `json:"login_name"`
	Email          string    `json:"email,omitempty"`
	PasswordHash   string    `json:"-"`
	WebAuthnHandle []byte    `json:"-"`
	AuthVersion    int64     `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	CanSelfDelete  bool      `json:"can_self_delete"`
	IsDemo         bool      `json:"is_demo"`
}

type Visibility string

const (
	VisibilityPublic      Visibility = "public"
	VisibilityPrivate     Visibility = "private"
	VisibilityFriendsOnly Visibility = "friends_only"
)

type Profile struct {
	UserID              int64      `json:"user_id"`
	DisplayName         string     `json:"display_name"`
	Bio                 string     `json:"bio"`
	CountryCode         string     `json:"country_code,omitempty"`
	AvatarObjectKey     string     `json:"-"`
	BannerObjectKey     string     `json:"-"`
	BannerPreset        string     `json:"banner_preset"`
	AccentColor         string     `json:"accent_color"`
	Visibility          Visibility `json:"visibility"`
	AllowFriendRequests bool       `json:"allow_friend_requests"`
	JoinedAt            time.Time  `json:"joined_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type SettingsUpdate struct {
	DisplayName         string
	Bio                 string
	CountryCode         string
	AccentColor         string
	BannerPreset        string
	Visibility          Visibility
	AllowFriendRequests bool
}

type AccountUpdate struct {
	Email        string
	LoginName    string
	PasswordHash string
}

type Ranking struct {
	Rank         int64 `json:"rank"`
	ScoreSeconds int64 `json:"score_seconds"`
	WorkSeconds  int64 `json:"work_seconds"`
	PlaySeconds  int64 `json:"play_seconds"`
}

type LeaderboardEntry struct {
	UserID       int64      `json:"user_id"`
	DisplayName  string     `json:"display_name"`
	AccentColor  string     `json:"accent_color"`
	Visibility   Visibility `json:"visibility"`
	Rank         int64      `json:"rank"`
	WorkSeconds  int64      `json:"work_seconds"`
	PlaySeconds  int64      `json:"play_seconds"`
	TotalSeconds int64      `json:"total_seconds"`
}

type LeaderboardPage struct {
	Entries    []LeaderboardEntry `json:"entries"`
	Page       int                `json:"page"`
	PageSize   int                `json:"page_size"`
	TotalUsers int64              `json:"total_users"`
	TotalPages int                `json:"total_pages"`
}

type TimeBankState struct {
	BalanceSeconds         int64     `json:"balance_seconds"`
	Mode                   string    `json:"mode"`
	ActivityMode           string    `json:"activity_mode,omitempty"`
	ActivityElapsedSeconds int64     `json:"activity_elapsed_seconds"`
	AnchorAt               time.Time `json:"anchor_at"`
	ServerNow              time.Time `json:"server_now"`
	ActivityStartedAt      time.Time `json:"-"`
	Version                int64     `json:"version"`
}

type TimeBankAction struct {
	Name            string
	ClientActionAt  *time.Time
	ExpectedVersion *int64
}

// TimeBankV2State is the stored timer boundary. Reads, actions, and events use
// identical field meanings; sampled_at is separate from the stored boundary.
type TimeBankV2State struct {
	BalanceMilliseconds  int64      `json:"balance_ms_at_boundary"`
	ActivityMilliseconds int64      `json:"activity_ms_at_boundary"`
	Mode                 string     `json:"mode"`
	ActivityMode         string     `json:"activity_mode,omitempty"`
	BoundaryAt           time.Time  `json:"boundary_at"`
	ActivityStartedAt    *time.Time `json:"activity_started_at,omitempty"`
	Version              int64      `json:"version"`
	SampledAt            time.Time  `json:"sampled_at"`
}

type TimeBankV2Action struct {
	ID              string
	Name            string
	ClientActionAt  *time.Time
	ExpectedVersion *int64
}

type TimeBankV2Result struct {
	State      TimeBankV2State `json:"time_bank"`
	ActionID   string          `json:"action_id"`
	ReceivedAt time.Time       `json:"received_at"`
	AcceptedAt time.Time       `json:"accepted_at"`
	Clamped    bool            `json:"clamped"`
}

type TimeBankInitial struct {
	BalanceSeconds         int64
	BalanceMilliseconds    *int64
	Mode                   string
	ActivityMode           string
	ActivityElapsedSeconds int64
	ActivityMilliseconds   *int64
	Sessions               []TimeBankSession
}

type TimeBankSession struct {
	Mode                 string    `json:"mode"`
	StartedAt            time.Time `json:"started_at"`
	EndedAt              time.Time `json:"ended_at"`
	DurationSeconds      int64     `json:"duration_seconds"`
	DurationMilliseconds int64     `json:"duration_milliseconds,omitempty"`
}

type TimePeriodStats struct {
	WorkSeconds  int64 `json:"work_seconds"`
	PlaySeconds  int64 `json:"play_seconds"`
	TotalSeconds int64 `json:"total_seconds"`
}

type BalancePoint struct {
	Timestamp      time.Time `json:"timestamp"`
	BalanceSeconds int64     `json:"balance_seconds"`
	Mode           string    `json:"mode"`
}

type TimeBankStats struct {
	SessionCount int64           `json:"session_count"`
	WorkSeconds  int64           `json:"work_seconds"`
	PlaySeconds  int64           `json:"play_seconds"`
	TotalSeconds int64           `json:"total_seconds"`
	Day          TimePeriodStats `json:"day"`
	Week         TimePeriodStats `json:"week"`
	Month        TimePeriodStats `json:"month"`
	History      []BalancePoint  `json:"history"`
}

// DesktopSession is a revocable, long-lived session used only to rotate a
// short-lived API token for the installed tracker. TokenHash is never exposed.
type DesktopSession struct {
	UserID      int64
	AuthVersion int64
	ExpiresAt   time.Time
}

type Friend struct {
	UserID              int64      `json:"user_id"`
	Rank                int64      `json:"rank"`
	DisplayName         string     `json:"display_name"`
	AccentColor         string     `json:"accent_color"`
	BannerPreset        string     `json:"banner_preset"`
	IsDemo              bool       `json:"is_demo"`
	Relationship        string     `json:"relationship"`
	BalanceSeconds      int64      `json:"balance_seconds"`
	Mode                string     `json:"mode"`
	AnchorAt            time.Time  `json:"anchor_at"`
	AllowFriendRequests bool       `json:"allow_friend_requests"`
	Visibility          Visibility `json:"visibility"`
	Online              bool       `json:"online"`
	LastSeenDays        int64      `json:"last_seen_days"`
}

type DMConversation struct {
	UserID        int64      `json:"user_id"`
	DisplayName   string     `json:"display_name"`
	AccentColor   string     `json:"accent_color"`
	Visibility    Visibility `json:"visibility"`
	LastMessage   string     `json:"last_message"`
	LastMessageAt time.Time  `json:"last_message_at"`
	UnreadCount   int64      `json:"unread_count"`
}

type DirectMessage struct {
	ID          int64      `json:"id"`
	SenderID    int64      `json:"sender_id"`
	RecipientID int64      `json:"recipient_id"`
	Body        string     `json:"body"`
	CreatedAt   time.Time  `json:"created_at"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
	IsMine      bool       `json:"is_mine"`
}

// SystemAnnouncement is a durable, read-only product update. It is deliberately
// separate from users, friendships, and direct-message conversations.
type SystemAnnouncement struct {
	ID        int64      `json:"id"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
}

// DirectMessageReadReceipt is a monotonic acknowledgement: ReaderID has seen
// every message from the other participant through UpToMessageID.
type DirectMessageReadReceipt struct {
	ReaderID      int64     `json:"reader_id"`
	UpToMessageID int64     `json:"up_to_message_id"`
	ReadAt        time.Time `json:"read_at"`
}

// AccountStore owns public account and profile persistence.
type AccountStore interface {
	Create(ctx context.Context, email, username, passwordHash string, initial TimeBankInitial) (User, error)
	ByEmail(ctx context.Context, email string) (User, error)
	ByLoginName(ctx context.Context, loginName string) (User, error)
	ByID(ctx context.Context, id int64) (User, error)
	RecordActivity(ctx context.Context, id int64) error
	ProfileByID(ctx context.Context, id int64) (Profile, error)
	UpdateSettings(ctx context.Context, id int64, update SettingsUpdate) (Profile, error)
	UpdateAccount(ctx context.Context, id int64, update AccountUpdate) (User, error)
	DeleteAccount(ctx context.Context, id int64, confirmedDisplayName string) error
}

type PresenceStore interface {
	HeartbeatPresence(ctx context.Context, id int64, clientID string) error
	EndPresence(ctx context.Context, id int64, clientID string) error
	EndAllPresence(ctx context.Context, id int64) error
	IsOnline(ctx context.Context, id int64) (bool, error)
}

type RankingStore interface {
	Ranking(ctx context.Context, id int64) (Ranking, error)
	Leaderboard(ctx context.Context, metric, direction string, page, pageSize int) (LeaderboardPage, error)
}

type TimeBankStore interface {
	TimeBank(ctx context.Context, id int64) (TimeBankState, error)
	ApplyTimeBankAction(ctx context.Context, id int64, action TimeBankAction) (TimeBankState, error)
	TimeBankV2(ctx context.Context, id int64) (TimeBankV2State, error)
	ApplyTimeBankActionV2(ctx context.Context, id int64, action TimeBankV2Action) (TimeBankV2Result, error)
	TimeBankStats(ctx context.Context, id int64) (TimeBankStats, error)
	StopAllTimeBanks(ctx context.Context) error
}

type FriendStore interface {
	Friends(ctx context.Context, id int64, query string) ([]Friend, error)
	RequestFriend(ctx context.Context, requesterID, addresseeID int64) error
	AcceptFriend(ctx context.Context, addresseeID, requesterID int64) error
	DeleteFriend(ctx context.Context, id, otherID int64) error
	FriendIDs(ctx context.Context, id int64) ([]int64, error)
	AreFriends(ctx context.Context, firstID, secondID int64) (bool, error)
	CanDirectMessage(ctx context.Context, senderID, recipientID int64) (bool, error)
}

type DirectMessageStore interface {
	DMConversations(ctx context.Context, id int64) ([]DMConversation, error)
	DirectMessages(ctx context.Context, id, otherID int64, beforeID int64, limit int) ([]DirectMessage, error)
	CreateDirectMessage(ctx context.Context, senderID, recipientID int64, body string) (DirectMessage, error)
	MarkDirectMessagesRead(ctx context.Context, recipientID, senderID, upToMessageID int64) (DirectMessageReadReceipt, error)
}

type AnnouncementStore interface {
	SystemAnnouncements(ctx context.Context, userID int64, beforeID int64, limit int) ([]SystemAnnouncement, error)
	MarkSystemAnnouncementsRead(ctx context.Context, userID, upToAnnouncementID int64) error
	SystemAnnouncementUnreadCount(ctx context.Context, userID int64) (int64, error)
}

type DesktopSessionStore interface {
	CreateDesktopSession(ctx context.Context, userID, authVersion int64, tokenHash []byte, expiresAt time.Time) error
	RotateDesktopSession(ctx context.Context, oldTokenHash, newTokenHash []byte, expiresAt time.Time) (DesktopSession, error)
	DeleteDesktopSession(ctx context.Context, tokenHash []byte) error
}

// Store is the complete public application persistence contract. Feature
// consumers can depend on one of the narrower capability interfaces above.
type Store interface {
	AccountStore
	SecurityStore
	PresenceStore
	RankingStore
	TimeBankStore
	FriendStore
	DirectMessageStore
	AnnouncementStore
	DesktopSessionStore
}
