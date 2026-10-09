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
	ErrStatusConflict      = errors.New("account status conflict")
	ErrAlreadyBootstrapped = errors.New("administrator bootstrap already completed")
)

type Administrator struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

func (a Administrator) CanDeleteUsers() bool { return Can(a.Role, CapUsersDelete) }
func (a Administrator) CanManageAnnouncements() bool {
	return Can(a.Role, CapAnnouncementsManage)
}

type Session struct {
	Administrator Administrator
	CSRFToken     string
	ExpiresAt     time.Time
}

type UserSummary struct {
	ID               int64      `json:"id"`
	Username         string     `json:"username"`
	Email            string     `json:"email"`
	CreatedAt        time.Time  `json:"created_at"`
	LastActivity     time.Time  `json:"last_activity"`
	Status           string     `json:"status"`
	ModerationStatus string     `json:"moderation_status"`
	DeletionDueAt    *time.Time `json:"deletion_due_at,omitempty"`
	IsDemo           bool       `json:"is_demo"`
	CanSelfDelete    bool       `json:"can_self_delete"`
	WorkSeconds      int64      `json:"work_seconds"`
	PlaySeconds      int64      `json:"play_seconds"`
	TotalSeconds     int64      `json:"total_seconds"`
}

type UserPage struct {
	Users      []UserSummary `json:"users"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	TotalUsers int64         `json:"total_users"`
	TotalPages int           `json:"total_pages"`
}

// Overview counts only settled time. Inactive means older than the current
// account-cleanup threshold, regardless of whether cleanup execution is gated.
type Overview struct {
	TotalUsers                int64     `json:"total_users"`
	ActiveUsers               int64     `json:"active_users"`
	InactiveUsers             int64     `json:"inactive_users"`
	InactivityDays            int       `json:"inactivity_days"`
	CompletedWorkMilliseconds int64     `json:"completed_work_milliseconds"`
	CompletedPlayMilliseconds int64     `json:"completed_play_milliseconds"`
	MessageCount              int64     `json:"message_count"`
	AnnouncementCount         int64     `json:"announcement_count"`
	FailedJobCount            int64     `json:"failed_job_count"`
	RefreshedAt               time.Time `json:"refreshed_at"`
}

type UserDetail struct {
	User            UserSummary `json:"user"`
	Bio             string      `json:"bio"`
	CountryCode     string      `json:"country_code"`
	Visibility      string      `json:"visibility"`
	TimerMode       string      `json:"timer_mode"`
	Whitelisted     bool        `json:"whitelisted"`
	WhitelistReason string      `json:"whitelist_reason"`
}

type DeletionPreview struct {
	User              UserSummary `json:"user"`
	SessionCount      int64       `json:"session_count"`
	FriendshipCount   int64       `json:"friendship_count"`
	MessageCount      int64       `json:"message_count"`
	Permanent         bool        `json:"permanent"`
	DeletionEnabled   bool        `json:"deletion_enabled"`
	DeletionDueAt     *time.Time  `json:"deletion_due_at,omitempty"`
	GraceDays         int         `json:"grace_days"`
	StoredObjectCount int         `json:"stored_object_count"`
}

type AuditEvent struct {
	ID          int64     `json:"id"`
	ActorID     *int64    `json:"actor_id,omitempty"`
	ActorLabel  string    `json:"actor_label"`
	Action      string    `json:"action"`
	TargetType  string    `json:"target_type"`
	TargetID    *int64    `json:"target_id,omitempty"`
	TargetLabel string    `json:"target_label"`
	Result      string    `json:"result"`
	Reason      string    `json:"reason"`
	RequestID   string    `json:"request_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type AuditFilter struct {
	Actor     string
	Action    string
	Target    string
	Result    string
	RequestID string
	From      *time.Time
	To        *time.Time
	Page      int
	PageSize  int
}

type AuditPage struct {
	Events     []AuditEvent `json:"events"`
	Page       int          `json:"page"`
	PageSize   int          `json:"page_size"`
	Total      int64        `json:"total"`
	TotalPages int          `json:"total_pages"`
}

type JobSummary struct {
	ID           int64      `json:"id"`
	JobType      string     `json:"job_type"`
	State        string     `json:"state"`
	Progress     int        `json:"progress"`
	RetryCount   int        `json:"retry_count"`
	ErrorSummary string     `json:"error_summary"`
	CreatedAt    time.Time  `json:"created_at"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

type JobPage struct {
	Jobs       []JobSummary `json:"jobs"`
	Page       int          `json:"page"`
	PageSize   int          `json:"page_size"`
	Total      int64        `json:"total"`
	TotalPages int          `json:"total_pages"`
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
	CreateSessionWithAudit(context.Context, int64, string, string, time.Time, AuditEvent) error
	SessionByToken(context.Context, string) (Session, error)
	DeleteSessionWithAudit(context.Context, string, AuditEvent) error
}

type UserAdministrationStore interface {
	Users(context.Context, string, int, int, string, string) (UserPage, error)
	UserDetail(context.Context, int64) (UserDetail, error)
	DeletionPreview(context.Context, int64) (DeletionPreview, error)
	ScheduleUserDeletion(context.Context, Administrator, int64, string, string, string) error
	SuspendUser(context.Context, Administrator, int64, string, string) error
	RestoreUser(context.Context, Administrator, int64, string, string) error
	SetSelfDeletionPermission(context.Context, Administrator, int64, bool, string, string) error
}

type AnnouncementStore interface {
	Announcements(context.Context) ([]Announcement, error)
	CreateAnnouncement(context.Context, Administrator, AnnouncementInput, string) (Announcement, error)
	PublishAnnouncement(context.Context, Administrator, int64, string) error
	CancelAnnouncement(context.Context, Administrator, int64, string) error
}

type AuditStore interface {
	RecordAudit(context.Context, AuditEvent) error
	AuditEvents(context.Context, AuditFilter) (AuditPage, error)
}

type OperationsStore interface {
	Overview(context.Context) (Overview, error)
	Jobs(context.Context, int, int, string) (JobPage, error)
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
	OperationsStore
	AccountCleanupStore
}
