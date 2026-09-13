package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DatabaseStore struct{ pool *pgxpool.Pool }

func NewDatabaseStore(pool *pgxpool.Pool) *DatabaseStore { return &DatabaseStore{pool: pool} }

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

func (s *DatabaseStore) Users(ctx context.Context, search string, page, pageSize int) (UserPage, error) {
	pattern := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	result := UserPage{Users: make([]UserSummary, 0), Page: page, PageSize: pageSize}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users u JOIN user_settings us ON us.user_id=u.id
		WHERE $1='%%' OR LOWER(u.email) LIKE $1 OR LOWER(us.display_name) LIKE $1`, pattern).Scan(&result.TotalUsers); err != nil {
		return UserPage{}, fmt.Errorf("count admin users: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT u.id,us.display_name,u.email,u.created_at,
		GREATEST(u.created_at,us.updated_at,COALESCE(activity.last_session,u.created_at),COALESCE(messages.last_message,u.created_at)),
		'active',u.is_demo,COALESCE(ls.work_seconds,0),COALESCE(ls.play_seconds,0),COALESCE(ls.work_seconds-ls.play_seconds,0)
		FROM users u JOIN user_settings us ON us.user_id=u.id
		LEFT JOIN leaderboard_stats ls ON ls.user_id=u.id
		LEFT JOIN LATERAL (SELECT MAX(ended_at) AS last_session FROM time_bank_sessions WHERE user_id=u.id) activity ON TRUE
		LEFT JOIN LATERAL (SELECT MAX(created_at) AS last_message FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id) messages ON TRUE
		WHERE $1='%%' OR LOWER(u.email) LIKE $1 OR LOWER(us.display_name) LIKE $1
		ORDER BY u.created_at DESC,u.id DESC LIMIT $2 OFFSET $3`, pattern, pageSize, (page-1)*pageSize)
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
