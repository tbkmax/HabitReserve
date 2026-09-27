package admin

import (
	"context"
	"errors"
	"time"

	"app/internal/accountcleanup"
)

var (
	ErrNotFound            = errors.New("not found")
	ErrForbidden           = errors.New("operation forbidden")
	ErrConfirmation        = errors.New("confirmation does not match")
	ErrProtectedUser       = errors.New("protected user")
	ErrAlreadyBootstrapped = errors.New("administrator bootstrap already completed")
)

type Administrator struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

func (a Administrator) CanDeleteUsers() bool { return a.Role == "owner" }
func (a Administrator) CanManageAnnouncements() bool {
	return a.Role == "moderator" || a.Role == "owner"
}

type Session struct {
	Administrator Administrator
	CSRFToken     string
	ExpiresAt     time.Time
}

type UserSummary struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	CreatedAt    time.Time `json:"created_at"`
	LastActivity time.Time `json:"last_activity"`
	Status       string    `json:"status"`
	IsDemo       bool      `json:"is_demo"`
	WorkSeconds  int64     `json:"work_seconds"`
	PlaySeconds  int64     `json:"play_seconds"`
	TotalSeconds int64     `json:"total_seconds"`
}

type UserPage struct {
	Users      []UserSummary `json:"users"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	TotalUsers int64         `json:"total_users"`
	TotalPages int           `json:"total_pages"`
}

type DeletionPreview struct {
	User            UserSummary `json:"user"`
	SessionCount    int64       `json:"session_count"`
	FriendshipCount int64       `json:"friendship_count"`
	MessageCount    int64       `json:"message_count"`
	Permanent       bool        `json:"permanent"`
	DeletionEnabled bool        `json:"deletion_enabled"`
}

type AuditEvent struct {
	ActorID     *int64
	ActorLabel  string
	Action      string
	TargetType  string
	TargetID    *int64
	TargetLabel string
	Result      string
	Reason      string
	RequestID   string
}

type Announcement struct {
	ID          int64      `json:"id"`
	Body        string     `json:"body"`
	Audience    string     `json:"audience"`
	Status      string     `json:"status"`
	PublishAt   *time.Time `json:"publish_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type AnnouncementInput struct {
	Body      string
	Status    string
	PublishAt *time.Time
	ExpiresAt *time.Time
}

type SessionStore interface {
	AdministratorByEmail(context.Context, string) (Administrator, error)
	CreateSession(context.Context, int64, string, string, time.Time) error
	SessionByToken(context.Context, string) (Session, error)
	DeleteSession(context.Context, string) error
}

type UserAdministrationStore interface {
	Users(context.Context, string, int, int, string, string) (UserPage, error)
	DeletionPreview(context.Context, int64) (DeletionPreview, error)
	DeleteUser(context.Context, Administrator, int64, string, string, string) error
}

type AnnouncementStore interface {
	Announcements(context.Context) ([]Announcement, error)
	CreateAnnouncement(context.Context, Administrator, AnnouncementInput, string) (Announcement, error)
	PublishAnnouncement(context.Context, Administrator, int64, string) error
	CancelAnnouncement(context.Context, Administrator, int64, string) error
}

type AuditStore interface {
	RecordAudit(context.Context, AuditEvent) error
}

type AccountCleanupStore interface {
	AccountPolicy(context.Context) (accountcleanup.Policy, error)
	UpdateAccountPolicy(context.Context, Administrator, accountcleanup.Policy, string) error
	Whitelist(context.Context) ([]accountcleanup.WhitelistEntry, error)
	AddWhitelist(context.Context, Administrator, int64, string, string) error
	RemoveWhitelist(context.Context, Administrator, int64, string) error
	AccountCleanupPreview(context.Context) (accountcleanup.Report, error)
}

// Store is the complete admin persistence contract. Feature-specific code can
// depend on the narrower capability interfaces above.
type Store interface {
	SessionStore
	UserAdministrationStore
	AnnouncementStore
	AuditStore
	AccountCleanupStore
}
