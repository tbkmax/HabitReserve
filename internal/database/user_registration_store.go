package database

import (
	"context"
	"errors"
	"fmt"

	"app/internal/user"

	"github.com/jackc/pgx/v5/pgconn"
)

func (s *UserStore) Create(ctx context.Context, email, username, passwordHash string, initial user.TimeBankInitial) (user.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.User{}, fmt.Errorf("begin create user: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const query = `INSERT INTO users (email, password_hash) VALUES ($1, $2)
		RETURNING id, email, password_hash, created_at`
	var value user.User
	err = tx.QueryRow(ctx, query, email, passwordHash).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return user.User{}, user.ErrEmailExists
	}
	if err != nil {
		return user.User{}, fmt.Errorf("create user: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_settings (user_id, display_name) VALUES ($1, $2)`, value.ID, username); err != nil {
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return user.User{}, user.ErrDisplayNameExists
		}
		return user.User{}, fmt.Errorf("create user settings: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO time_bank_states
		(user_id, balance_seconds, mode, activity_mode, activity_elapsed_seconds, activity_started_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5,
			CASE WHEN $4 = '' THEN NULL ELSE NOW() - make_interval(secs => $6) END)`, value.ID, initial.BalanceSeconds,
		initial.Mode, initial.ActivityMode, initial.ActivityElapsedSeconds, float64(initial.ActivityElapsedSeconds)); err != nil {
		return user.User{}, fmt.Errorf("create HabitReserve state: %w", err)
	}
	for _, session := range initial.Sessions {
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, $5)`,
			value.ID, session.Mode, session.StartedAt, session.EndedAt, session.DurationSeconds); err != nil {
			return user.User{}, fmt.Errorf("import HabitReserve session: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leaderboard_stats (user_id, work_seconds, play_seconds)
		SELECT $1,
			COALESCE(SUM(duration_seconds) FILTER (WHERE mode='working'), 0),
			COALESCE(SUM(duration_seconds) FILTER (WHERE mode='playing'), 0)
		FROM time_bank_sessions WHERE user_id=$1`, value.ID); err != nil {
		return user.User{}, fmt.Errorf("create leaderboard stats: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO friendships (user_id, friend_id, requested_by, status)
		SELECT LEAST($1, id), GREATEST($1, id), id, 'accepted' FROM users
		WHERE is_demo = TRUE AND id <> $1 ON CONFLICT (user_id, friend_id) DO NOTHING`, value.ID); err != nil {
		return user.User{}, fmt.Errorf("add demo friend: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return user.User{}, fmt.Errorf("commit create user: %w", err)
	}
	return value, nil
}
