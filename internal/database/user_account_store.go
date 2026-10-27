package database

import (
	"context"
	"errors"
	"fmt"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *UserStore) ByEmail(ctx context.Context, email string) (user.User, error) {
	return s.queryOne(ctx, accountSelect+` WHERE email = $1`, email)
}

func (s *UserStore) ByLoginName(ctx context.Context, loginName string) (user.User, error) {
	return s.queryOne(ctx, accountSelect+` WHERE lower(login_name) = lower($1)`, loginName)
}

const accountSelect = `SELECT id, COALESCE(email, ''), login_name, password_hash, webauthn_handle,
	 auth_version, created_at, can_self_delete, is_demo, suspended_at IS NOT NULL OR deletion_due_at IS NOT NULL FROM users`

func (s *UserStore) ProfileByID(ctx context.Context, id int64) (user.Profile, error) {
	const query = `SELECT u.id, s.display_name, s.bio, COALESCE(s.country_code, ''),
		COALESCE(s.avatar_object_key, ''), COALESCE(s.banner_object_key, ''),
		s.banner_preset, s.accent_color, s.profile_visibility, s.allow_friend_requests,
		u.created_at, s.updated_at
		FROM users u JOIN user_settings s ON s.user_id = u.id WHERE u.id = $1`
	return s.queryProfile(ctx, query, id)
}

func (s *UserStore) UpdateSettings(ctx context.Context, id int64, update user.SettingsUpdate) (user.Profile, error) {
	const query = `UPDATE user_settings SET display_name = $2, bio = $3,
		country_code = NULLIF($4, ''), accent_color = $5, profile_visibility = $6,
		banner_preset = $7, allow_friend_requests = $8,
		updated_at = NOW() WHERE user_id = $1
		RETURNING user_id, display_name, bio, COALESCE(country_code, ''),
		COALESCE(avatar_object_key, ''), COALESCE(banner_object_key, ''),
		banner_preset, accent_color, profile_visibility, allow_friend_requests,
		(SELECT created_at FROM users WHERE id = $1), updated_at`
	profile, err := s.queryProfile(ctx, query, id, update.DisplayName, update.Bio, update.CountryCode, update.AccentColor, update.Visibility, update.BannerPreset, update.AllowFriendRequests)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return user.Profile{}, user.ErrDisplayNameExists
	}
	return profile, err
}

func (s *UserStore) UpdateAccount(ctx context.Context, id int64, update user.AccountUpdate) (user.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.User{}, err
	}
	defer tx.Rollback(ctx)
	const query = `UPDATE users SET email=NULLIF($2,''), login_name=$3,
		password_hash=COALESCE(NULLIF($4, ''), password_hash),
		auth_version=auth_version+1
		WHERE id=$1 AND suspended_at IS NULL AND deletion_due_at IS NULL
		RETURNING id, COALESCE(email, ''), login_name, password_hash,
		webauthn_handle, auth_version, created_at, can_self_delete`
	var value user.User
	err = tx.QueryRow(ctx, query, id, update.Email, update.LoginName, update.PasswordHash).Scan(
		&value.ID, &value.Email, &value.LoginName, &value.PasswordHash, &value.WebAuthnHandle, &value.AuthVersion, &value.CreatedAt, &value.CanSelfDelete,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgErr.ConstraintName == "users_login_name_unique_idx" {
			return user.User{}, user.ErrDisplayNameExists
		}
		return user.User{}, user.ErrEmailExists
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("update account: %w", err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM desktop_sessions WHERE user_id=$1`, id); err != nil {
		return user.User{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,$2)`, id,
		func() string {
			if update.PasswordHash != "" {
				return "password.changed"
			}
			return "username.changed"
		}()); err != nil {
		return user.User{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return user.User{}, err
	}
	return value, nil
}

// DeleteAccount permanently removes an account after atomically confirming its
// current account username. Foreign-key cascades remove all product data owned by
// or connected to the user.
func (s *UserStore) DeleteAccount(ctx context.Context, id int64, confirmedDisplayName string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	var loginName string
	var allowed bool
	var demo bool
	err = tx.QueryRow(ctx, `SELECT u.login_name,u.can_self_delete,u.is_demo FROM users u WHERE u.id=$1 FOR UPDATE`, id).Scan(&loginName, &allowed, &demo)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load account deletion confirmation: %w", err)
	}
	if !allowed || demo {
		return user.ErrForbidden
	}
	if loginName != confirmedDisplayName {
		return user.ErrConfirmationMismatch
	}

	command, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
	}
	if command.RowsAffected() != 1 {
		return user.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account deletion: %w", err)
	}
	return nil
}

func (s *UserStore) queryProfile(ctx context.Context, query string, arguments ...any) (user.Profile, error) {
	var profile user.Profile
	err := s.pool.QueryRow(ctx, query, arguments...).Scan(
		&profile.UserID, &profile.DisplayName, &profile.Bio, &profile.CountryCode,
		&profile.AvatarObjectKey, &profile.BannerObjectKey, &profile.BannerPreset,
		&profile.AccentColor, &profile.Visibility,
		&profile.AllowFriendRequests,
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
	return s.queryOne(ctx, accountSelect+` WHERE id = $1`, id)
}

func (s *UserStore) queryOne(ctx context.Context, query string, argument any) (user.User, error) {
	var value user.User
	var suspended bool
	err := s.pool.QueryRow(ctx, query, argument).Scan(
		&value.ID, &value.Email, &value.LoginName, &value.PasswordHash, &value.WebAuthnHandle,
		&value.AuthVersion, &value.CreatedAt, &value.CanSelfDelete, &value.IsDemo, &suspended,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("query user: %w", err)
	}
	if suspended {
		return user.User{}, user.ErrSuspended
	}
	return value, nil
}
