CREATE TABLE desktop_sessions (
    token_hash BYTEA PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX desktop_sessions_user_id_idx ON desktop_sessions (user_id);
CREATE INDEX desktop_sessions_expires_at_idx ON desktop_sessions (expires_at);
