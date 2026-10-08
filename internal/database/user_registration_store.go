package database

import (
	"context"
	"errors"
	"fmt"

	"app/internal/user"

	"github.com/jackc/pgx/v5/pgconn"
)

func (s *UserStore) Create(ctx context.Context, email, username, passwordHash string, initial user.TimeBankInitial) (user.User, error) {
	balanceMilliseconds := initial.BalanceSeconds * 1000
	if initial.BalanceMilliseconds != nil {
		balanceMilliseconds = *initial.BalanceMilliseconds
	}
	activityMilliseconds := initial.ActivityElapsedSeconds * 1000
	if initial.ActivityMilliseconds != nil {
		activityMilliseconds = *initial.ActivityMilliseconds
	}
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
		(user_id, balance_seconds, balance_milliseconds, mode, activity_mode,
		 activity_elapsed_seconds, activity_elapsed_milliseconds, activity_started_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7,
			CASE WHEN $5 = '' THEN NULL ELSE NOW() - make_interval(secs => $8) END)`, value.ID,
		initial.BalanceSeconds, balanceMilliseconds, initial.Mode, initial.ActivityMode,
		initial.ActivityElapsedSeconds, activityMilliseconds, float64(activityMilliseconds)/1000); err != nil {
		return user.User{}, fmt.Errorf("create HabitReserve state: %w", err)
	}
	for _, session := range initial.Sessions {
		durationMilliseconds := session.DurationMilliseconds
		if durationMilliseconds == 0 {
			durationMilliseconds = session.DurationSeconds * 1000
		}
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds, duration_milliseconds)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			value.ID, session.Mode, session.StartedAt, session.EndedAt, session.DurationSeconds, durationMilliseconds); err != nil {
			return user.User{}, fmt.Errorf("import HabitReserve session: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leaderboard_stats
		(user_id, work_seconds, play_seconds, work_milliseconds, play_milliseconds)
		SELECT $1,
			FLOOR(COALESCE(SUM(duration_milliseconds) FILTER (WHERE mode='working'), 0)/1000),
			FLOOR(COALESCE(SUM(duration_milliseconds) FILTER (WHERE mode='playing'), 0)/1000),
			COALESCE(SUM(duration_milliseconds) FILTER (WHERE mode='working'), 0),
			COALESCE(SUM(duration_milliseconds) FILTER (WHERE mode='playing'), 0)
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
