package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/accountcleanup"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DatabaseStore struct{ pool *pgxpool.Pool }

func NewDatabaseStore(pool *pgxpool.Pool) *DatabaseStore { return &DatabaseStore{pool: pool} }

func (s *DatabaseStore) AccountPolicy(ctx context.Context) (accountcleanup.Policy, error) {
	var value accountcleanup.Policy
	err := s.pool.QueryRow(ctx, `SELECT enabled,inactivity_days,updated_at FROM account_auto_delete_policy WHERE id=1`).Scan(&value.Enabled, &value.InactivityDays, &value.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return value, ErrNotFound
	}
	if err != nil {
		return value, fmt.Errorf("query account cleanup policy: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) UpdateAccountPolicy(ctx context.Context, actor Administrator, policy accountcleanup.Policy, requestID string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	if policy.InactivityDays < 30 || policy.InactivityDays > 3650 {
		return fmt.Errorf("inactivity period must be between 30 and 3650 days")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account policy update: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE account_auto_delete_policy SET enabled=$1,inactivity_days=$2,updated_at=NOW() WHERE id=1`, policy.Enabled, policy.InactivityDays); err != nil {
		return fmt.Errorf("update account policy: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_admin_id,actor_label,action,target_type,target_label,result,reason,request_id) VALUES ($1,$2,'account_cleanup.policy_update','policy','account cleanup','success',$3,$4)`, actor.ID, actor.Email, fmt.Sprintf("enabled=%t inactivity_days=%d", policy.Enabled, policy.InactivityDays), requestID); err != nil {
		return fmt.Errorf("audit account policy: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) Whitelist(ctx context.Context) ([]accountcleanup.WhitelistEntry, error) {
	rows, err := s.pool.Query(ctx, `SELECT w.user_id,us.display_name,u.email,w.reason,u.is_demo,w.created_at FROM account_auto_delete_whitelist w JOIN users u ON u.id=w.user_id JOIN user_settings us ON us.user_id=u.id ORDER BY w.created_at`)
	if err != nil {
		return nil, fmt.Errorf("query account whitelist: %w", err)
	}
	defer rows.Close()
	values := make([]accountcleanup.WhitelistEntry, 0)
	for rows.Next() {
		var value accountcleanup.WhitelistEntry
		if err := rows.Scan(&value.UserID, &value.Username, &value.Email, &value.Reason, &value.Protected, &value.CreatedAt); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (s *DatabaseStore) AddWhitelist(ctx context.Context, actor Administrator, userID int64, reason, requestID string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 1 || len([]rune(reason)) > 500 {
		return fmt.Errorf("reason must be between 1 and 500 characters")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var label string
	var demo bool
	if err := tx.QueryRow(ctx, `SELECT us.display_name,u.is_demo FROM users u JOIN user_settings us ON us.user_id=u.id WHERE u.id=$1`, userID).Scan(&label, &demo); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if demo {
		return ErrProtectedUser
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account_auto_delete_whitelist (user_id,reason) VALUES ($1,$2) ON CONFLICT (user_id) DO UPDATE SET reason=EXCLUDED.reason`, userID, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id) VALUES ($1,$2,'account_cleanup.whitelist_add','user',$3,$4,'success',$5,$6)`, actor.ID, actor.Email, userID, label, reason, requestID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) RemoveWhitelist(ctx context.Context, actor Administrator, userID int64, requestID string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	command, err := s.pool.Exec(ctx, `DELETE FROM account_auto_delete_whitelist WHERE user_id=$1 AND EXISTS (SELECT 1 FROM users WHERE id=$1 AND NOT is_demo)`, userID)
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := s.RecordAudit(ctx, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: "account_cleanup.whitelist_remove", TargetType: "user", TargetID: &userID, Result: "success", RequestID: requestID}); err != nil {
		return err
	}
	return nil
}

func (s *DatabaseStore) AccountCleanupPreview(ctx context.Context) (accountcleanup.Report, error) {
	var value accountcleanup.Report
	if err := s.pool.QueryRow(ctx, `SELECT p.enabled,p.inactivity_days,COUNT(u.id) FROM account_auto_delete_policy p LEFT JOIN users u ON NOT u.is_demo AND u.last_seen_at < NOW() - make_interval(days => p.inactivity_days) AND NOT EXISTS (SELECT 1 FROM account_auto_delete_whitelist w WHERE w.user_id=u.id) WHERE p.id=1 GROUP BY p.enabled,p.inactivity_days`).Scan(&value.Enabled, &value.InactivityDays, &value.Eligible); err != nil {
		return value, err
	}
	value.RanAt = time.Now().UTC()
	return value, nil
}

func (s *DatabaseStore) BootstrapAdmin(ctx context.Context, email, passwordHash string) error {
	if email == "" || passwordHash == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO admin_users (email, password_hash, role)
		VALUES ($1, $2, 'owner') ON CONFLICT (LOWER(email)) DO NOTHING`, strings.ToLower(email), passwordHash)
	if err != nil {
		return fmt.Errorf("bootstrap administrator: %w", err)
	}
	return nil
}

// ResetAdministratorPassword is an explicit operator-only recovery action.
// It is called by the admin binary's one-shot reset-password command, never by
// an HTTP route or normal service startup.
func (s *DatabaseStore) ResetAdministratorPassword(ctx context.Context, email, passwordHash, requestID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin administrator password reset: %w", err)
	}
	defer tx.Rollback(ctx)

	var administratorID int64
	var administratorEmail string
	err = tx.QueryRow(ctx, `UPDATE admin_users SET password_hash=$2
		WHERE LOWER(email)=LOWER($1) AND disabled_at IS NULL
		RETURNING id,email`, email, passwordHash).Scan(&administratorID, &administratorEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("reset administrator password: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM admin_sessions WHERE admin_id=$1`, administratorID); err != nil {
		return fmt.Errorf("revoke administrator sessions: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES (NULL,'out-of-band operator','admin.password_reset','administrator',$1,$2,'success','explicit recovery command',$3)`, administratorID, administratorEmail, requestID); err != nil {
		return fmt.Errorf("audit administrator password reset: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit administrator password reset: %w", err)
	}
	return nil
}

func (s *DatabaseStore) AdministratorByEmail(ctx context.Context, email string) (Administrator, error) {
	var value Administrator
	err := s.pool.QueryRow(ctx, `SELECT id, email, role, password_hash, created_at FROM admin_users
		WHERE LOWER(email)=LOWER($1) AND disabled_at IS NULL`, email).Scan(&value.ID, &value.Email, &value.Role, &value.PasswordHash, &value.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Administrator{}, ErrNotFound
	}
	if err != nil {
		return Administrator{}, fmt.Errorf("query administrator: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) CreateSession(ctx context.Context, adminID int64, tokenHash, csrfToken string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO admin_sessions (token_hash, admin_id, csrf_token, expires_at) VALUES ($1,$2,$3,$4)`, tokenHash, adminID, csrfToken, expiresAt)
	if err != nil {
		return fmt.Errorf("create admin session: %w", err)
	}
	return nil
}

func (s *DatabaseStore) SessionByToken(ctx context.Context, tokenHash string) (Session, error) {
	var value Session
	err := s.pool.QueryRow(ctx, `SELECT a.id,a.email,a.role,a.password_hash,a.created_at,s.csrf_token,s.expires_at
		FROM admin_sessions s JOIN admin_users a ON a.id=s.admin_id
		WHERE s.token_hash=$1 AND s.expires_at>NOW() AND a.disabled_at IS NULL`, tokenHash).Scan(
		&value.Administrator.ID, &value.Administrator.Email, &value.Administrator.Role,
		&value.Administrator.PasswordHash, &value.Administrator.CreatedAt, &value.CSRFToken, &value.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("query admin session: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM admin_sessions WHERE token_hash=$1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete admin session: %w", err)
	}
	return nil
}

func (s *DatabaseStore) Users(ctx context.Context, search string, page, pageSize int, sort, direction string) (UserPage, error) {
	pattern := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	orderColumn := "u.created_at"
	switch sort {
	case "id":
		orderColumn = "u.id"
	case "status":
		orderColumn = "CASE WHEN u.is_demo OR w.user_id IS NOT NULL THEN 0 WHEN NOT p.enabled THEN 1 ELSE 2 END"
	}
	orderDirection := "DESC"
	if direction == "asc" {
		orderDirection = "ASC"
	}
	result := UserPage{Users: make([]UserSummary, 0), Page: page, PageSize: pageSize}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users u JOIN user_settings us ON us.user_id=u.id
		WHERE $1='%%' OR LOWER(u.email) LIKE $1 OR LOWER(us.display_name) LIKE $1`, pattern).Scan(&result.TotalUsers); err != nil {
		return UserPage{}, fmt.Errorf("count admin users: %w", err)
	}
	query := `SELECT u.id,us.display_name,u.email,u.created_at,
		GREATEST(u.created_at,u.last_seen_at,us.updated_at,COALESCE(activity.last_session,u.created_at),COALESCE(messages.last_message,u.created_at)),
		CASE WHEN u.is_demo OR w.user_id IS NOT NULL THEN 'protected' WHEN NOT p.enabled THEN 'auto_delete_off' ELSE 'active' END,
		(u.is_demo OR w.user_id IS NOT NULL),COALESCE(ls.work_seconds,0),COALESCE(ls.play_seconds,0),COALESCE(ls.work_seconds-ls.play_seconds,0)
		FROM users u JOIN user_settings us ON us.user_id=u.id
		LEFT JOIN leaderboard_stats ls ON ls.user_id=u.id
		CROSS JOIN account_auto_delete_policy p
		LEFT JOIN account_auto_delete_whitelist w ON w.user_id=u.id
		LEFT JOIN LATERAL (SELECT MAX(ended_at) AS last_session FROM time_bank_sessions WHERE user_id=u.id) activity ON TRUE
		LEFT JOIN LATERAL (SELECT MAX(created_at) AS last_message FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id) messages ON TRUE
		WHERE $1='%%' OR LOWER(u.email) LIKE $1 OR LOWER(us.display_name) LIKE $1
		ORDER BY ` + orderColumn + ` ` + orderDirection + `,u.id DESC LIMIT $2 OFFSET $3`
	rows, err := s.pool.Query(ctx, query, pattern, pageSize, (page-1)*pageSize)
	if err != nil {
		return UserPage{}, fmt.Errorf("query admin users: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var value UserSummary
		if err := rows.Scan(&value.ID, &value.Username, &value.Email, &value.CreatedAt, &value.LastActivity, &value.Status, &value.IsDemo, &value.WorkSeconds, &value.PlaySeconds, &value.TotalSeconds); err != nil {
			return UserPage{}, fmt.Errorf("scan admin user: %w", err)
		}
		result.Users = append(result.Users, value)
	}
	if err := rows.Err(); err != nil {
		return UserPage{}, fmt.Errorf("read admin users: %w", err)
	}
	result.TotalPages = int((result.TotalUsers + int64(pageSize) - 1) / int64(pageSize))
	return result, nil
}

func (s *DatabaseStore) DeletionPreview(ctx context.Context, id int64) (DeletionPreview, error) {
	var value DeletionPreview
	err := s.pool.QueryRow(ctx, `SELECT u.id,us.display_name,u.email,u.created_at,
		GREATEST(u.created_at,us.updated_at,COALESCE((SELECT MAX(ended_at) FROM time_bank_sessions WHERE user_id=u.id),u.created_at),COALESCE((SELECT MAX(created_at) FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id),u.created_at)),
		'active',u.is_demo,COALESCE(ls.work_seconds,0),COALESCE(ls.play_seconds,0),COALESCE(ls.work_seconds-ls.play_seconds,0),
		(SELECT COUNT(*) FROM time_bank_sessions WHERE user_id=u.id),
		(SELECT COUNT(*) FROM friendships WHERE user_id=u.id OR friend_id=u.id),
		(SELECT COUNT(*) FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id)
		FROM users u JOIN user_settings us ON us.user_id=u.id LEFT JOIN leaderboard_stats ls ON ls.user_id=u.id WHERE u.id=$1`, id).Scan(
		&value.User.ID, &value.User.Username, &value.User.Email, &value.User.CreatedAt, &value.User.LastActivity, &value.User.Status, &value.User.IsDemo,
		&value.User.WorkSeconds, &value.User.PlaySeconds, &value.User.TotalSeconds, &value.SessionCount, &value.FriendshipCount, &value.MessageCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeletionPreview{}, ErrNotFound
	}
	if err != nil {
		return DeletionPreview{}, fmt.Errorf("preview user deletion: %w", err)
	}
	value.Permanent = true
	return value, nil
}

func (s *DatabaseStore) DeleteUser(ctx context.Context, actor Administrator, targetID int64, confirmedUsername, reason, requestID string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin admin deletion: %w", err)
	}
	defer tx.Rollback(ctx)
	var username string
	var demo bool
	err = tx.QueryRow(ctx, `SELECT us.display_name,u.is_demo FROM users u JOIN user_settings us ON us.user_id=u.id WHERE u.id=$1 FOR UPDATE`, targetID).Scan(&username, &demo)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load deletion target: %w", err)
	}
	if demo {
		return ErrProtectedUser
	}
	if username != confirmedUsername {
		return ErrConfirmation
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,'user.delete','user',$3,$4,'success',$5,$6)`, actor.ID, actor.Email, targetID, username, reason, requestID)
	if err != nil {
		return fmt.Errorf("audit admin deletion: %w", err)
	}
	command, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, targetID)
	if err != nil {
		return fmt.Errorf("delete user as admin: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit admin deletion: %w", err)
	}
	return nil
}

func (s *DatabaseStore) RecordAudit(ctx context.Context, event AuditEvent) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, event.ActorID, event.ActorLabel, event.Action, event.TargetType, event.TargetID, event.TargetLabel, event.Result, event.Reason, event.RequestID)
	if err != nil {
		return fmt.Errorf("record admin audit: %w", err)
	}
	return nil
}

func (s *DatabaseStore) Announcements(ctx context.Context) ([]Announcement, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,body,audience,
		CASE WHEN status IN ('published','scheduled') AND expires_at<=NOW() THEN 'expired'
			WHEN status='scheduled' AND publish_at<=NOW() THEN 'published' ELSE status END,
		publish_at,expires_at,published_at,created_at
		FROM system_announcements ORDER BY created_at DESC,id DESC LIMIT 200`)
	if err != nil {
		return nil, fmt.Errorf("query announcements: %w", err)
	}
	defer rows.Close()
	values := make([]Announcement, 0)
	for rows.Next() {
		var value Announcement
		if err := rows.Scan(&value.ID, &value.Body, &value.Audience, &value.Status, &value.PublishAt, &value.ExpiresAt, &value.PublishedAt, &value.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan announcement: %w", err)
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (s *DatabaseStore) CreateAnnouncement(ctx context.Context, actor Administrator, input AnnouncementInput, requestID string) (Announcement, error) {
	if !actor.CanManageAnnouncements() {
		return Announcement{}, ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Announcement{}, fmt.Errorf("begin announcement: %w", err)
	}
	defer tx.Rollback(ctx)
	var value Announcement
	var publishedAt *time.Time
	if input.Status == "published" {
		now := time.Now().UTC()
		publishedAt = &now
	}
	err = tx.QueryRow(ctx, `INSERT INTO system_announcements (body,status,publish_at,expires_at,published_at,created_by)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id,body,audience,status,publish_at,expires_at,published_at,created_at`, input.Body, input.Status, input.PublishAt, input.ExpiresAt, publishedAt, actor.ID).Scan(
		&value.ID, &value.Body, &value.Audience, &value.Status, &value.PublishAt, &value.ExpiresAt, &value.PublishedAt, &value.CreatedAt)
	if err != nil {
		return Announcement{}, fmt.Errorf("create announcement: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,$3,'announcement',$4,'Announcement','success','',$5)`, actor.ID, actor.Email, "announcement."+input.Status, value.ID, requestID)
	if err != nil {
		return Announcement{}, fmt.Errorf("audit announcement: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Announcement{}, fmt.Errorf("commit announcement: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) CancelAnnouncement(ctx context.Context, actor Administrator, id int64, requestID string) error {
	if !actor.CanManageAnnouncements() {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin cancel announcement: %w", err)
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, `UPDATE system_announcements SET status='cancelled',cancelled_at=NOW(),updated_at=NOW()
		WHERE id=$1 AND status IN ('draft','scheduled','published')`, id)
	if err != nil {
		return fmt.Errorf("cancel announcement: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,'announcement.cancel','announcement',$3,'Announcement','success','',$4)`, actor.ID, actor.Email, id, requestID)
	if err != nil {
		return fmt.Errorf("audit announcement cancellation: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) PublishAnnouncement(ctx context.Context, actor Administrator, id int64, requestID string) error {
	if !actor.CanManageAnnouncements() {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin publish announcement: %w", err)
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, `UPDATE system_announcements SET status='published',publish_at=NULL,published_at=NOW(),updated_at=NOW() WHERE id=$1 AND status='draft'`, id)
	if err != nil {
		return fmt.Errorf("publish announcement: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id) VALUES ($1,$2,'announcement.published','announcement',$3,'Announcement','success','',$4)`, actor.ID, actor.Email, id, requestID)
	if err != nil {
		return fmt.Errorf("audit announcement publish: %w", err)
	}
	return tx.Commit(ctx)
}
