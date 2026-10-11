-- Account usernames are independent of public display names. The existing
-- case-insensitive display-name constraint makes this backfill unambiguous.
ALTER TABLE users ADD COLUMN login_name VARCHAR(40);
UPDATE users AS u SET login_name = s.display_name
FROM user_settings AS s WHERE s.user_id = u.id;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE login_name IS NULL OR
               char_length(btrim(login_name)) < 2 OR login_name <> btrim(login_name)) THEN
        RAISE EXCEPTION 'invalid legacy display name: resolve before login_name migration';
    END IF;
    IF EXISTS (SELECT 1 FROM users GROUP BY lower(login_name) HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'duplicate legacy display name: resolve before login_name migration';
    END IF;
END $$;
ALTER TABLE users ALTER COLUMN login_name SET NOT NULL;
CREATE UNIQUE INDEX users_login_name_unique_idx ON users (lower(login_name));

-- Email remains unverified legacy contact data, never an account proof.
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
ALTER TABLE users ADD COLUMN webauthn_handle BYTEA;
UPDATE users SET webauthn_handle = decode(replace(gen_random_uuid()::text, '-', ''), 'hex');
ALTER TABLE users ALTER COLUMN webauthn_handle SET NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_webauthn_handle_length CHECK (length(webauthn_handle) BETWEEN 16 AND 64);
CREATE UNIQUE INDEX users_webauthn_handle_unique_idx ON users (webauthn_handle);
ALTER TABLE users ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1 CHECK (auth_version > 0);
ALTER TABLE desktop_sessions ADD COLUMN auth_version BIGINT NOT NULL DEFAULT 1 CHECK (auth_version > 0);

CREATE TABLE user_passkeys (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id BYTEA NOT NULL UNIQUE,
    credential_data JSONB NOT NULL,
    friendly_name VARCHAR(80) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    tested_at TIMESTAMPTZ
);
CREATE INDEX user_passkeys_user_idx ON user_passkeys (user_id);

CREATE TABLE user_recovery_codes (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash BYTEA NOT NULL,
    generation BIGINT NOT NULL CHECK (generation > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    consumed_at TIMESTAMPTZ,
    UNIQUE (user_id, code_hash)
);
CREATE INDEX user_recovery_codes_available_idx ON user_recovery_codes (user_id, generation) WHERE consumed_at IS NULL;

-- A signup is never an active account until its passkey ceremony succeeds.
-- Completed rows remain briefly as replay markers; recovery codes are never
-- stored in plaintext and cannot be displayed again after response loss.
CREATE TABLE pending_signups (
    id UUID PRIMARY KEY,
    client_hash BYTEA NOT NULL,
    login_name VARCHAR(40) NOT NULL,
    password_hash TEXT NOT NULL,
    webauthn_handle BYTEA NOT NULL,
    initial_time_bank JSONB NOT NULL,
    ceremony JSONB NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    completed_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    completed_at TIMESTAMPTZ
);
CREATE INDEX pending_signups_client_idx ON pending_signups (client_hash, expires_at);
CREATE INDEX pending_signups_expiry_idx ON pending_signups (expires_at);

CREATE TABLE security_challenges (
    id UUID PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose VARCHAR(40) NOT NULL,
    ceremony JSONB,
    session_hash BYTEA,
    code_hash BYTEA,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ
);
CREATE INDEX security_challenges_user_idx ON security_challenges (user_id, purpose, expires_at);
CREATE INDEX security_challenges_expiry_idx ON security_challenges (expires_at);

CREATE TABLE user_security_events (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_type VARCHAR(48) NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX user_security_events_user_idx ON user_security_events (user_id, occurred_at DESC);
