package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *DatabaseStore) HasAdministrators(ctx context.Context) (bool, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admin_users)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("check administrators: %w", err)
	}
	return exists, nil
}

func (s *DatabaseStore) BootstrapAdmin(ctx context.Context, email, passwordHash, requestID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin administrator bootstrap: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('timebank.admin.bootstrap'))`); err != nil {
		return fmt.Errorf("lock administrator bootstrap: %w", err)
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admin_users)`).Scan(&exists); err != nil {
		return fmt.Errorf("check administrator bootstrap: %w", err)
	}
	if exists {
		return ErrAlreadyBootstrapped
	}
	var administratorID int64
	administratorEmail := strings.ToLower(email)
	if err := tx.QueryRow(ctx, `INSERT INTO admin_users (email, password_hash, role)
		VALUES ($1, $2, 'owner') RETURNING id`, administratorEmail, passwordHash).Scan(&administratorID); err != nil {
		return fmt.Errorf("bootstrap administrator: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES (NULL,'out-of-band operator','admin.bootstrap','administrator',$1,$2,'success','explicit bootstrap command',$3)`, administratorID, administratorEmail, requestID); err != nil {
		return fmt.Errorf("audit administrator bootstrap: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit administrator bootstrap: %w", err)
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

func (s *DatabaseStore) CreateSessionWithAudit(ctx context.Context, adminID int64, tokenHash, csrfToken string, expiresAt time.Time, event AuditEvent) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO admin_sessions (token_hash, admin_id, csrf_token, expires_at) VALUES ($1,$2,$3,$4)`, tokenHash, adminID, csrfToken, expiresAt)
	if err != nil {
		return fmt.Errorf("create admin session: %w", err)
	}
	if err := recordAudit(ctx, tx, event); err != nil {
		return err
	}
	return tx.Commit(ctx)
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

func (s *DatabaseStore) DeleteSessionWithAudit(ctx context.Context, tokenHash string, event AuditEvent) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `DELETE FROM admin_sessions WHERE token_hash=$1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete admin session: %w", err)
	}
	if err := recordAudit(ctx, tx, event); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
