package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserStore struct{ pool *pgxpool.Pool }

func NewUserStore(pool *pgxpool.Pool) *UserStore { return &UserStore{pool: pool} }

func (s *UserStore) Create(ctx context.Context, email, passwordHash string, initial user.TimeBankInitial) (user.User, error) {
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
	displayName := strings.SplitN(email, "@", 2)[0]
	if characters := []rune(displayName); len(characters) > 40 {
		displayName = string(characters[:40])
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_settings (user_id, display_name) VALUES ($1, $2)`, value.ID, displayName); err != nil {
		return user.User{}, fmt.Errorf("create user settings: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO time_bank_states
		(user_id, balance_seconds, mode, activity_mode, activity_elapsed_seconds, activity_started_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5,
			CASE WHEN $4 = '' THEN NULL ELSE NOW() - make_interval(secs => $5::double precision) END)`, value.ID, initial.BalanceSeconds,
		initial.Mode, initial.ActivityMode, initial.ActivityElapsedSeconds); err != nil {
		return user.User{}, fmt.Errorf("create time bank state: %w", err)
	}
	for _, session := range initial.Sessions {
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, $5)`,
			value.ID, session.Mode, session.StartedAt, session.EndedAt, session.DurationSeconds); err != nil {
			return user.User{}, fmt.Errorf("import time bank session: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return user.User{}, fmt.Errorf("commit create user: %w", err)
	}
	return value, nil
}

func (s *UserStore) TimeBank(ctx context.Context, id int64) (user.TimeBankState, error) {
	return s.timeBankQuery(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, COALESCE(activity_started_at, anchor_at), version FROM time_bank_states WHERE user_id = $1`, id)
}

func (s *UserStore) ApplyTimeBankAction(ctx context.Context, id int64, action string) (user.TimeBankState, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("begin time bank action: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var state user.TimeBankState
	err = tx.QueryRow(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, COALESCE(activity_started_at, anchor_at), version FROM time_bank_states
		WHERE user_id = $1 FOR UPDATE`, id).Scan(&state.BalanceSeconds, &state.Mode,
		&state.ActivityMode, &state.ActivityElapsedSeconds, &state.AnchorAt, &state.ActivityStartedAt, &state.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.TimeBankState{}, user.ErrNotFound
	}
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("lock time bank state: %w", err)
	}

	now := time.Now().UTC()
	elapsed := int64(now.Sub(state.AnchorAt) / time.Second)
	if elapsed < 0 {
		elapsed = 0
	}
	if state.Mode == "working" {
		state.BalanceSeconds += elapsed
		state.ActivityElapsedSeconds += elapsed
	} else if state.Mode == "playing" {
		state.BalanceSeconds -= elapsed
		state.ActivityElapsedSeconds += elapsed
	}
	if elapsed > 0 && (state.Mode == "working" || state.Mode == "playing") {
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, $5)`,
			id, state.Mode, state.AnchorAt, now, elapsed); err != nil {
			return user.TimeBankState{}, fmt.Errorf("record time bank session: %w", err)
		}
	}
	switch action {
	case "work", "play":
		next := map[string]string{"work": "working", "play": "playing"}[action]
		if state.ActivityMode != next {
			state.ActivityMode = next
			state.ActivityElapsedSeconds = 0
			state.ActivityStartedAt = now
		}
		state.Mode = next
	case "stop":
		state.Mode = "idle"
	case "reset_activity":
		if !state.ActivityStartedAt.IsZero() && state.ActivityMode != "" {
			if _, err := tx.Exec(ctx, `DELETE FROM time_bank_sessions
				WHERE user_id=$1 AND mode=$2 AND started_at >= $3`, id, state.ActivityMode, state.ActivityStartedAt); err != nil {
				return user.TimeBankState{}, fmt.Errorf("reset time bank sessions: %w", err)
			}
		}
		if state.ActivityMode == "working" {
			state.BalanceSeconds -= state.ActivityElapsedSeconds
		}
		if state.ActivityMode == "playing" {
			state.BalanceSeconds += state.ActivityElapsedSeconds
		}
		state.Mode, state.ActivityMode, state.ActivityElapsedSeconds = "idle", "", 0
		state.ActivityStartedAt = time.Time{}
	default:
		return user.TimeBankState{}, fmt.Errorf("unknown time bank action")
	}
	state.AnchorAt, state.Version = now, state.Version+1
	_, err = tx.Exec(ctx, `UPDATE time_bank_states SET balance_seconds=$2, mode=$3,
		activity_mode=NULLIF($4, ''), activity_elapsed_seconds=$5, anchor_at=$6,
		activity_started_at=$7, version=$8, updated_at=$6 WHERE user_id=$1`, id, state.BalanceSeconds, state.Mode,
		state.ActivityMode, state.ActivityElapsedSeconds, state.AnchorAt, nullTime(state.ActivityStartedAt), state.Version)
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("update time bank state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return user.TimeBankState{}, fmt.Errorf("commit time bank action: %w", err)
	}
	return state, nil
}

// StopAllTimeBanks settles elapsed time and changes every running timer to idle.
// A single statement keeps the balance, activity time, and stop time consistent.
func (s *UserStore) StopAllTimeBanks(ctx context.Context) error {
	const query = `WITH running AS (
		SELECT user_id, mode,
			GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - anchor_at))))::BIGINT AS elapsed,
			anchor_at AS started_at, CURRENT_TIMESTAMP AS stopped_at
		FROM time_bank_states
		WHERE mode IN ('working', 'playing')
	), recorded AS (
		INSERT INTO time_bank_sessions (user_id, mode, started_at, ended_at, duration_seconds)
		SELECT user_id, mode, started_at, stopped_at, elapsed FROM running WHERE elapsed > 0
	)
	UPDATE time_bank_states AS state
	SET balance_seconds = state.balance_seconds + CASE
			WHEN running.mode = 'working' THEN running.elapsed
			ELSE -running.elapsed
		END,
		activity_elapsed_seconds = state.activity_elapsed_seconds + running.elapsed,
		mode = 'idle',
		anchor_at = running.stopped_at,
		version = state.version + 1,
		updated_at = running.stopped_at
	FROM running
	WHERE state.user_id = running.user_id`
	if _, err := s.pool.Exec(ctx, query); err != nil {
		return fmt.Errorf("stop all time banks: %w", err)
	}
	return nil
}

func (s *UserStore) timeBankQuery(ctx context.Context, query string, id int64) (user.TimeBankState, error) {
	var state user.TimeBankState
	err := s.pool.QueryRow(ctx, query, id).Scan(&state.BalanceSeconds, &state.Mode,
		&state.ActivityMode, &state.ActivityElapsedSeconds, &state.AnchorAt, &state.ActivityStartedAt, &state.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.TimeBankState{}, user.ErrNotFound
	}
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("query time bank state: %w", err)
	}
	now := time.Now().UTC()
	elapsed := int64(now.Sub(state.AnchorAt) / time.Second)
	if elapsed > 0 && state.Mode == "working" {
		state.BalanceSeconds += elapsed
		state.ActivityElapsedSeconds += elapsed
	}
	if elapsed > 0 && state.Mode == "playing" {
		state.BalanceSeconds -= elapsed
		state.ActivityElapsedSeconds += elapsed
	}
	state.AnchorAt = now
	return state, nil
}

func nullTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func (s *UserStore) TimeBankStats(ctx context.Context, id int64) (user.TimeBankStats, error) {
	var activeAnchor time.Time
	if err := s.pool.QueryRow(ctx, `SELECT anchor_at FROM time_bank_states WHERE user_id=$1`, id).Scan(&activeAnchor); errors.Is(err, pgx.ErrNoRows) {
		return user.TimeBankStats{}, user.ErrNotFound
	} else if err != nil {
		return user.TimeBankStats{}, fmt.Errorf("query active time bank anchor: %w", err)
	}
	state, err := s.TimeBank(ctx, id)
	if err != nil {
		return user.TimeBankStats{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT mode, started_at, ended_at, duration_seconds
		FROM time_bank_sessions WHERE user_id=$1 ORDER BY started_at`, id)
	if err != nil {
		return user.TimeBankStats{}, fmt.Errorf("query time bank sessions: %w", err)
	}
	defer rows.Close()
	sessions := make([]user.TimeBankSession, 0)
	for rows.Next() {
		var session user.TimeBankSession
		if err := rows.Scan(&session.Mode, &session.StartedAt, &session.EndedAt, &session.DurationSeconds); err != nil {
			return user.TimeBankStats{}, fmt.Errorf("scan time bank session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return user.TimeBankStats{}, fmt.Errorf("read time bank sessions: %w", err)
	}
	if state.Mode == "working" || state.Mode == "playing" {
		duration := int64(time.Since(activeAnchor) / time.Second)
		if duration > 0 {
			sessions = append(sessions, user.TimeBankSession{Mode: state.Mode, StartedAt: activeAnchor,
				EndedAt: time.Now().UTC(), DurationSeconds: duration})
		}
	}
	return calculateTimeBankStats(state.BalanceSeconds, sessions, time.Now().UTC()), nil
}

func calculateTimeBankStats(currentBalance int64, sessions []user.TimeBankSession, now time.Time) user.TimeBankStats {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	weekStart := dayStart.AddDate(0, 0, -int((int(dayStart.Weekday())+6)%7))
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	stats := user.TimeBankStats{History: make([]user.BalancePoint, 0, len(sessions)+1)}
	var net int64
	for _, session := range sessions {
		stats.SessionCount++
		if session.Mode == "working" {
			stats.WorkSeconds += session.DurationSeconds
			net += session.DurationSeconds
		} else {
			stats.PlaySeconds += session.DurationSeconds
			net -= session.DurationSeconds
		}
		addPeriod := func(period *user.TimePeriodStats, start time.Time) {
			overlapStart := session.StartedAt
			if overlapStart.Before(start) {
				overlapStart = start
			}
			seconds := int64(session.EndedAt.Sub(overlapStart) / time.Second)
			if seconds < 0 {
				seconds = 0
			}
			if seconds > session.DurationSeconds {
				seconds = session.DurationSeconds
			}
			if session.Mode == "working" {
				period.WorkSeconds += seconds
			} else {
				period.PlaySeconds += seconds
			}
			period.TotalSeconds = period.WorkSeconds + period.PlaySeconds
		}
		addPeriod(&stats.Day, dayStart)
		addPeriod(&stats.Week, weekStart)
		addPeriod(&stats.Month, monthStart)
	}
	stats.TotalSeconds = stats.WorkSeconds + stats.PlaySeconds
	balance := currentBalance - net
	if len(sessions) > 0 {
		stats.History = append(stats.History, user.BalancePoint{Timestamp: sessions[0].StartedAt, BalanceSeconds: balance, Mode: "idle"})
	}
	for _, session := range sessions {
		stats.History = append(stats.History, user.BalancePoint{Timestamp: session.StartedAt, BalanceSeconds: balance, Mode: session.Mode})
		if session.Mode == "working" {
			balance += session.DurationSeconds
		} else {
			balance -= session.DurationSeconds
		}
		stats.History = append(stats.History, user.BalancePoint{Timestamp: session.EndedAt, BalanceSeconds: balance, Mode: "idle"})
	}
	if len(stats.History) > 2000 {
		stats.History = stats.History[len(stats.History)-2000:]
	}
	return stats
}

func (s *UserStore) ByEmail(ctx context.Context, email string) (user.User, error) {
	return s.queryOne(ctx, `SELECT id, email, password_hash, created_at FROM users WHERE email = $1`, email)
}

func (s *UserStore) ProfileByID(ctx context.Context, id int64) (user.Profile, error) {
	const query = `SELECT u.id, s.display_name, s.bio, COALESCE(s.country_code, ''),
		COALESCE(s.avatar_object_key, ''), COALESCE(s.banner_object_key, ''),
		s.banner_preset, s.accent_color, s.profile_visibility,
		u.created_at, s.updated_at
		FROM users u JOIN user_settings s ON s.user_id = u.id WHERE u.id = $1`
	return s.queryProfile(ctx, query, id)
}

func (s *UserStore) UpdateSettings(ctx context.Context, id int64, update user.SettingsUpdate) (user.Profile, error) {
	const query = `UPDATE user_settings SET display_name = $2, bio = $3,
		country_code = NULLIF($4, ''), accent_color = $5, profile_visibility = $6,
		banner_preset = $7,
		updated_at = NOW() WHERE user_id = $1
		RETURNING user_id, display_name, bio, COALESCE(country_code, ''),
		COALESCE(avatar_object_key, ''), COALESCE(banner_object_key, ''),
		banner_preset, accent_color, profile_visibility,
		(SELECT created_at FROM users WHERE id = $1), updated_at`
	return s.queryProfile(ctx, query, id, update.DisplayName, update.Bio, update.CountryCode, update.AccentColor, update.Visibility, update.BannerPreset)
}

func (s *UserStore) queryProfile(ctx context.Context, query string, arguments ...any) (user.Profile, error) {
	var profile user.Profile
	err := s.pool.QueryRow(ctx, query, arguments...).Scan(
		&profile.UserID, &profile.DisplayName, &profile.Bio, &profile.CountryCode,
		&profile.AvatarObjectKey, &profile.BannerObjectKey, &profile.BannerPreset,
		&profile.AccentColor, &profile.Visibility,
		&profile.JoinedAt, &profile.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Profile{}, user.ErrNotFound
	}
	if err != nil {
		return user.Profile{}, fmt.Errorf("query user profile: %w", err)
	}
	return profile, nil
}

func (s *UserStore) ByID(ctx context.Context, id int64) (user.User, error) {
	return s.queryOne(ctx, `SELECT id, email, password_hash, created_at FROM users WHERE id = $1`, id)
}

func (s *UserStore) queryOne(ctx context.Context, query string, argument any) (user.User, error) {
	var value user.User
	err := s.pool.QueryRow(ctx, query, argument).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("query user: %w", err)
	}
	return value, nil
}
