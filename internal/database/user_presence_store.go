package database

import (
	"context"
	"fmt"

	"app/internal/user"
)

func (s *UserStore) RecordActivity(ctx context.Context, id int64) error {
	command, err := s.pool.Exec(ctx, `UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("record user activity: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) HeartbeatPresence(ctx context.Context, id int64, clientID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin presence heartbeat: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	command, err := tx.Exec(ctx, `UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("record presence activity: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_presence_sessions (user_id, client_id, last_seen_at)
		VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id, client_id) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at`, id, clientID); err != nil {
		return fmt.Errorf("upsert presence session: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_presence_sessions
		WHERE user_id = $1 AND last_seen_at < CURRENT_TIMESTAMP - INTERVAL '1 day'`, id); err != nil {
		return fmt.Errorf("clean presence sessions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit presence heartbeat: %w", err)
	}
	return nil
}

func (s *UserStore) EndPresence(ctx context.Context, id int64, clientID string) error {
	return s.endPresence(ctx, id, `DELETE FROM user_presence_sessions WHERE user_id = $1 AND client_id = $2`, clientID)
}

func (s *UserStore) EndAllPresence(ctx context.Context, id int64) error {
	return s.endPresence(ctx, id, `DELETE FROM user_presence_sessions WHERE user_id = $1`)
}

func (s *UserStore) IsOnline(ctx context.Context, id int64) (bool, error) {
	var online bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_presence_sessions
		WHERE user_id = $1 AND last_seen_at >= CURRENT_TIMESTAMP - INTERVAL '2 minutes')`, id).Scan(&online)
	if err != nil {
		return false, fmt.Errorf("check user presence: %w", err)
	}
	return online, nil
}

func (s *UserStore) endPresence(ctx context.Context, id int64, query string, arguments ...any) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin end presence: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	values := append([]any{id}, arguments...)
	if _, err := tx.Exec(ctx, query, values...); err != nil {
		return fmt.Errorf("delete presence session: %w", err)
	}
	command, err := tx.Exec(ctx, `UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("record presence end: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit end presence: %w", err)
	}
	return nil
}
