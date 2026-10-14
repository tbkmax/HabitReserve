package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

// PruneExpiredSecurityState removes abandoned ceremonies even when no new
// signup or recovery request arrives. It never removes an active account.
func (s *UserStore) PruneExpiredSecurityState(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM pending_signups WHERE expires_at<now()`); err != nil {
		return fmt.Errorf("prune pending signups: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM security_challenges WHERE expires_at<now()`); err != nil {
		return fmt.Errorf("prune security challenges: %w", err)
	}
	return nil
}

func (s *UserStore) CreatePendingSignup(ctx context.Context, value user.PendingSignup) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(encode($1::bytea,'hex'),0))`, value.ClientHash); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM pending_signups WHERE expires_at < now()`); err != nil {
		return err
	}
	if !value.SkipPendingLimit {
		var pending int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM pending_signups WHERE client_hash=$1 AND completed_at IS NULL`, value.ClientHash).Scan(&pending); err != nil {
			return err
		}
		if pending >= 3 {
			return user.ErrPendingLimit
		}
	}
	initial, err := json.Marshal(value.InitialTimeBank)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO pending_signups
		(id,client_hash,login_name,password_hash,webauthn_handle,initial_time_bank,ceremony,expires_at)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8)`, value.ID, value.ClientHash,
		value.LoginName, value.PasswordHash, value.WebAuthnHandle, string(initial), string(value.Ceremony), value.ExpiresAt)
	if err != nil {
		return fmt.Errorf("create pending signup: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *UserStore) PendingSignup(ctx context.Context, id string, clientHash []byte) (user.PendingSignup, error) {
	var value user.PendingSignup
	var initial []byte
	var completed *int64
	err := s.pool.QueryRow(ctx, `SELECT id,client_hash,login_name,password_hash,webauthn_handle,
		initial_time_bank,ceremony,expires_at,completed_user_id FROM pending_signups
		WHERE id=$1 AND client_hash=$2`, id, clientHash).Scan(&value.ID, &value.ClientHash, &value.LoginName,
		&value.PasswordHash, &value.WebAuthnHandle, &initial, &value.Ceremony, &value.ExpiresAt, &completed)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.PendingSignup{}, user.ErrChallengeExpired
	}
	if err != nil {
		return user.PendingSignup{}, err
	}
	if completed != nil {
		value.Completed = true
	}
	if err := json.Unmarshal(initial, &value.InitialTimeBank); err != nil {
		return user.PendingSignup{}, err
	}
	return value, nil
}

func (s *UserStore) CompletePendingSignup(ctx context.Context, id string, clientHash []byte, passkey user.Passkey, codeHashes [][]byte) (user.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.User{}, err
	}
	defer tx.Rollback(ctx)
	var loginName, passwordHash string
	var handle, initialJSON []byte
	err = tx.QueryRow(ctx, `SELECT login_name,password_hash,webauthn_handle,initial_time_bank FROM pending_signups
		WHERE id=$1 AND client_hash=$2 AND expires_at>now() AND completed_at IS NULL FOR UPDATE`, id, clientHash).
		Scan(&loginName, &passwordHash, &handle, &initialJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrChallengeExpired
	}
	if err != nil {
		return user.User{}, err
	}
	var initial user.TimeBankInitial
	if err := json.Unmarshal(initialJSON, &initial); err != nil {
		return user.User{}, err
	}
	created, err := createUserTx(ctx, tx, "", loginName, passwordHash, handle, initial)
	if err != nil {
		return user.User{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_passkeys (user_id,credential_id,credential_data,friendly_name)
		VALUES ($1,$2,$3::jsonb,$4)`, created.ID, passkey.CredentialID, string(passkey.Data), passkey.Name)
	if err != nil {
		return user.User{}, fmt.Errorf("save signup passkey: %w", err)
	}
	for _, hash := range codeHashes {
		if _, err := tx.Exec(ctx, `INSERT INTO user_recovery_codes (user_id,code_hash,generation) VALUES ($1,$2,1)`, created.ID, hash); err != nil {
			return user.User{}, err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,'passkey.enrolled'),($1,'recovery_codes.generated')`, created.ID); err != nil {
		return user.User{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE pending_signups SET completed_user_id=$2,completed_at=now() WHERE id=$1`, id, created.ID); err != nil {
		return user.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return user.User{}, err
	}
	return created, nil
}

func (s *UserStore) Passkeys(ctx context.Context, userID int64) ([]user.Passkey, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,credential_id,credential_data,friendly_name,created_at,last_used_at,tested_at
		FROM user_passkeys WHERE user_id=$1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]user.Passkey, 0)
	for rows.Next() {
		var value user.Passkey
		if err := rows.Scan(&value.ID, &value.UserID, &value.CredentialID, &value.Data, &value.Name, &value.CreatedAt, &value.LastUsedAt, &value.TestedAt); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *UserStore) AddPasskey(ctx context.Context, value user.Passkey, codeHashes [][]byte) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var lockedID int64
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND suspended_at IS NULL AND deletion_due_at IS NULL FOR UPDATE`, value.UserID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.ErrNotFound
	}
	if err != nil {
		return err
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM user_passkeys WHERE user_id=$1`, value.UserID).Scan(&count); err != nil {
		return err
	}
	if count >= 8 || (value.Initial && (count > 0 || len(codeHashes) != 10)) || (!value.Initial && len(codeHashes) > 0) {
		return user.ErrConflict
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_passkeys(user_id,credential_id,credential_data,friendly_name)
		VALUES ($1,$2,$3::jsonb,$4)`, value.UserID, value.CredentialID, string(value.Data), value.Name)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,'passkey.enrolled')`, value.UserID)
	if err != nil {
		return err
	}
	if value.Initial {
		for _, hash := range codeHashes {
			if _, err := tx.Exec(ctx, `INSERT INTO user_recovery_codes(user_id,code_hash,generation)
				VALUES ($1,$2,1)`, value.UserID, hash); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type)
			VALUES ($1,'recovery_codes.generated')`, value.UserID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *UserStore) UpdatePasskey(ctx context.Context, value user.Passkey) error {
	command, err := s.pool.Exec(ctx, `UPDATE user_passkeys SET credential_data=$3::jsonb,last_used_at=now(),tested_at=now()
		WHERE id=$1 AND user_id=$2 AND credential_id=$4`, value.ID, value.UserID, string(value.Data), value.CredentialID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) RemovePasskey(ctx context.Context, userID, passkeyID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var count int
	var lockedID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, userID).Scan(&lockedID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_passkeys WHERE user_id=$1 AND id<>$2 AND tested_at IS NOT NULL`, userID, passkeyID).Scan(&count); err != nil {
		return err
	}
	if count < 1 {
		return user.ErrForbidden
	}
	command, err := tx.Exec(ctx, `DELETE FROM user_passkeys WHERE id=$1 AND user_id=$2`, passkeyID, userID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return user.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,'passkey.removed')`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *UserStore) CreateSecurityChallenge(ctx context.Context, value user.SecurityChallenge) error {
	ceremony := "null"
	if len(value.Ceremony) > 0 {
		ceremony = string(value.Ceremony)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM security_challenges WHERE expires_at<now()`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO security_challenges(id,user_id,purpose,ceremony,session_hash,code_hash,expires_at)
		VALUES ($1,$2,$3,$4::jsonb,$5,$6,$7)`, value.ID, value.UserID, value.Purpose, ceremony, value.SessionHash, value.SecretHash, value.ExpiresAt)
	return err
}

func (s *UserStore) TakeSecurityChallenge(ctx context.Context, id, purpose string, sessionHash []byte) (user.SecurityChallenge, error) {
	var value user.SecurityChallenge
	err := s.pool.QueryRow(ctx, `UPDATE security_challenges SET consumed_at=now()
		WHERE id=$1 AND purpose=$2 AND (session_hash IS NULL OR session_hash=$3)
		AND expires_at>now() AND consumed_at IS NULL
		RETURNING id,user_id,purpose,ceremony,session_hash,code_hash,expires_at`, id, purpose, sessionHash).
		Scan(&value.ID, &value.UserID, &value.Purpose, &value.Ceremony, &value.SessionHash, &value.SecretHash, &value.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.SecurityChallenge{}, user.ErrChallengeExpired
	}
	return value, err
}

func (s *UserStore) ConsumeStepUp(ctx context.Context, userID int64, id string, secretHash, sessionHash []byte, purpose string) error {
	command, err := s.pool.Exec(ctx, `UPDATE security_challenges SET consumed_at=now() WHERE id=$1 AND user_id=$2
		AND purpose=$3 AND code_hash=$4 AND session_hash=$5 AND expires_at>now() AND consumed_at IS NULL`,
		id, userID, "stepup:"+purpose, secretHash, sessionHash)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return user.ErrRecoveryInvalid
	}
	return nil
}

func (s *UserStore) ResetPasswordWithGrant(ctx context.Context, id string, secretHash []byte, passwordHash string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID int64
	err = tx.QueryRow(ctx, `UPDATE security_challenges SET consumed_at=now() WHERE id=$1
		AND purpose='password-reset-grant' AND code_hash=$2 AND expires_at>now() AND consumed_at IS NULL
		RETURNING user_id`, id, secretHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.ErrRecoveryInvalid
	}
	if err != nil {
		return err
	}
	if err = resetPasswordTx(ctx, tx, userID, passwordHash); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *UserStore) ResetPasswordWithCode(ctx context.Context, loginName string, codeHash []byte, passwordHash string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID int64
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE lower(login_name)=lower($1)
		AND suspended_at IS NULL AND deletion_due_at IS NULL FOR UPDATE`, loginName).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.ErrRecoveryInvalid
	}
	if err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `UPDATE user_recovery_codes SET consumed_at=now() WHERE user_id=$1
		AND code_hash=$2 AND consumed_at IS NULL AND generation=(SELECT max(generation) FROM user_recovery_codes WHERE user_id=$1)`, userID, codeHash)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return user.ErrRecoveryInvalid
	}
	if _, err = tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,'recovery_code.consumed')`, userID); err != nil {
		return err
	}
	if err = resetPasswordTx(ctx, tx, userID, passwordHash); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func resetPasswordTx(ctx context.Context, tx pgx.Tx, userID int64, passwordHash string) error {
	command, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2,auth_version=auth_version+1 WHERE id=$1
		AND suspended_at IS NULL AND deletion_due_at IS NULL`, userID, passwordHash)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return user.ErrRecoveryInvalid
	}
	if _, err = tx.Exec(ctx, `DELETE FROM desktop_sessions WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM security_challenges WHERE user_id=$1`, userID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,'password.reset')`, userID)
	return err
}

func (s *UserStore) RedeemRecoveryCodeForPasskeyAdd(ctx context.Context, userID int64, codeHash []byte, proof user.SecurityChallenge) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var lockedID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND suspended_at IS NULL
		AND deletion_due_at IS NULL FOR UPDATE`, userID).Scan(&lockedID); errors.Is(err, pgx.ErrNoRows) {
		return user.ErrRecoveryInvalid
	} else if err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `UPDATE user_recovery_codes SET consumed_at=now() WHERE user_id=$1
		AND code_hash=$2 AND consumed_at IS NULL AND generation=(SELECT max(generation) FROM user_recovery_codes WHERE user_id=$1)`, userID, codeHash)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return user.ErrRecoveryInvalid
	}
	if _, err = tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES ($1,'recovery_code.consumed')`, userID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO security_challenges(id,user_id,purpose,session_hash,code_hash,expires_at)
		VALUES ($1,$2,'stepup:passkey-add',$3,$4,$5)`, proof.ID, userID, proof.SessionHash, proof.SecretHash, proof.ExpiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *UserStore) ReplaceRecoveryCodes(ctx context.Context, userID int64, hashes [][]byte) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var lockedID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND suspended_at IS NULL
		AND deletion_due_at IS NULL FOR UPDATE`, userID).Scan(&lockedID); errors.Is(err, pgx.ErrNoRows) {
		return user.ErrNotFound
	} else if err != nil {
		return err
	}
	var generation int64
	if err = tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0)+1 FROM user_recovery_codes WHERE user_id=$1`, userID).Scan(&generation); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM user_recovery_codes WHERE user_id=$1`, userID); err != nil {
		return err
	}
	for _, hash := range hashes {
		if _, err = tx.Exec(ctx, `INSERT INTO user_recovery_codes(user_id,code_hash,generation) VALUES($1,$2,$3)`, userID, hash, generation); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO user_security_events(user_id,event_type) VALUES($1,'recovery_codes.regenerated')`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
