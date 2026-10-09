package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

func (s *UserStore) CreateDesktopSession(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO desktop_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expiresAt)
	if err != nil {
		return fmt.Errorf("create desktop session: %w", err)
	}
	return nil
}

func (s *UserStore) RotateDesktopSession(ctx context.Context, oldTokenHash, newTokenHash []byte, expiresAt time.Time) (user.DesktopSession, error) {
	var session user.DesktopSession
	err := s.pool.QueryRow(ctx, `UPDATE desktop_sessions SET token_hash=$2, created_at=CURRENT_TIMESTAMP, expires_at=$3
		WHERE token_hash=$1 AND expires_at > CURRENT_TIMESTAMP AND EXISTS
		(SELECT 1 FROM users WHERE id=desktop_sessions.user_id AND suspended_at IS NULL AND deletion_due_at IS NULL)
		RETURNING user_id, expires_at`, oldTokenHash, newTokenHash, expiresAt).
		Scan(&session.UserID, &session.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.DesktopSession{}, user.ErrNotFound
	}
	if err != nil {
		return user.DesktopSession{}, fmt.Errorf("rotate desktop session: %w", err)
	}
	return session, nil
}

func (s *UserStore) DeleteDesktopSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM desktop_sessions WHERE token_hash=$1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete desktop session: %w", err)
	}
	return nil
}

const (
	maxClientActionAge    = 30 * time.Second
	maxClientActionFuture = 2 * time.Second
)
