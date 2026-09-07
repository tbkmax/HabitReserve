ALTER TABLE users ADD COLUMN is_demo BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE friendships (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    friend_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    requested_by BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(10) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'accepted')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, friend_id),
    CHECK (user_id < friend_id),
    CHECK (requested_by = user_id OR requested_by = friend_id)
);

CREATE INDEX friendships_friend_id_idx ON friendships (friend_id);

INSERT INTO users (email, password_hash, is_demo)
VALUES ('demo@timebank.local', '!not-a-login-account!', TRUE)
ON CONFLICT (email) DO UPDATE SET is_demo = TRUE;

INSERT INTO user_settings (user_id, display_name, bio, accent_color, banner_preset, profile_visibility)
SELECT id, 'Time Bank Demo', 'A sample friend showing how live progress and profiles work.',
       '#c4b5fd', 'dusk', 'public'
FROM users WHERE email = 'demo@timebank.local'
ON CONFLICT (user_id) DO UPDATE SET
    display_name = EXCLUDED.display_name,
    bio = EXCLUDED.bio,
    accent_color = EXCLUDED.accent_color,
    banner_preset = EXCLUDED.banner_preset,
    profile_visibility = EXCLUDED.profile_visibility;

INSERT INTO time_bank_states (user_id, balance_seconds, mode, activity_mode, activity_elapsed_seconds)
SELECT id, 12600, 'idle', 'working', 5400
FROM users WHERE email = 'demo@timebank.local'
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO time_bank_sessions (user_id, mode, started_at, ended_at, duration_seconds)
SELECT id, 'working', NOW() - INTERVAL '3 days 2 hours', NOW() - INTERVAL '3 days', 7200
FROM users WHERE email = 'demo@timebank.local'
UNION ALL
SELECT id, 'playing', NOW() - INTERVAL '2 days 1 hour', NOW() - INTERVAL '2 days', 3600
FROM users WHERE email = 'demo@timebank.local'
UNION ALL
SELECT id, 'working', NOW() - INTERVAL '1 day 90 minutes', NOW() - INTERVAL '1 day', 5400
FROM users WHERE email = 'demo@timebank.local';

INSERT INTO friendships (user_id, friend_id, requested_by, status)
SELECT LEAST(u.id, demo.id), GREATEST(u.id, demo.id), demo.id, 'accepted'
FROM users u
CROSS JOIN (SELECT id FROM users WHERE email = 'demo@timebank.local') demo
WHERE u.id <> demo.id
ON CONFLICT (user_id, friend_id) DO NOTHING;
