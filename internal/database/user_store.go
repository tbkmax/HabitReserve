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
		(user_id, balance_seconds, mode, activity_mode, activity_elapsed_seconds)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5)`, value.ID, initial.BalanceSeconds,
		initial.Mode, initial.ActivityMode, initial.ActivityElapsedSeconds); err != nil {
		return user.User{}, fmt.Errorf("create time bank state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return user.User{}, fmt.Errorf("commit create user: %w", err)
	}
	return value, nil
}

func (s *UserStore) TimeBank(ctx context.Context, id int64) (user.TimeBankState, error) {
	return s.timeBankQuery(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, version FROM time_bank_states WHERE user_id = $1`, id)
}

func (s *UserStore) ApplyTimeBankAction(ctx context.Context, id int64, action string) (user.TimeBankState, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("begin time bank action: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var state user.TimeBankState
	err = tx.QueryRow(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, version FROM time_bank_states
		WHERE user_id = $1 FOR UPDATE`, id).Scan(&state.BalanceSeconds, &state.Mode,
		&state.ActivityMode, &state.ActivityElapsedSeconds, &state.AnchorAt, &state.Version)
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
	switch action {
	case "work", "play":
		next := map[string]string{"work": "working", "play": "playing"}[action]
		if state.ActivityMode != next {
			state.ActivityMode = next
			state.ActivityElapsedSeconds = 0
		}
		state.Mode = next
	case "stop":
		state.Mode = "idle"
	case "reset_activity":
		if state.ActivityMode == "working" {
			state.BalanceSeconds -= state.ActivityElapsedSeconds
		}
		if state.ActivityMode == "playing" {
			state.BalanceSeconds += state.ActivityElapsedSeconds
		}
		state.Mode, state.ActivityMode, state.ActivityElapsedSeconds = "idle", "", 0
	default:
		return user.TimeBankState{}, fmt.Errorf("unknown time bank action")
	}
	state.AnchorAt, state.Version = now, state.Version+1
	_, err = tx.Exec(ctx, `UPDATE time_bank_states SET balance_seconds=$2, mode=$3,
		activity_mode=NULLIF($4, ''), activity_elapsed_seconds=$5, anchor_at=$6,
		version=$7, updated_at=$6 WHERE user_id=$1`, id, state.BalanceSeconds, state.Mode,
		state.ActivityMode, state.ActivityElapsedSeconds, state.AnchorAt, state.Version)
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
			CURRENT_TIMESTAMP AS stopped_at
		FROM time_bank_states
		WHERE mode IN ('working', 'playing')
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
		&state.ActivityMode, &state.ActivityElapsedSeconds, &state.AnchorAt, &state.Version)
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
