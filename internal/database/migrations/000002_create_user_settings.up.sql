CREATE TABLE user_settings (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    display_name VARCHAR(40) NOT NULL,
    bio VARCHAR(280) NOT NULL DEFAULT '',
    country_code CHAR(2),
    avatar_object_key TEXT,
    avatar_updated_at TIMESTAMPTZ,
    accent_color CHAR(7) NOT NULL DEFAULT '#a0c3ec',
    profile_visibility VARCHAR(16) NOT NULL DEFAULT 'public'
        CHECK (profile_visibility IN ('public', 'private', 'friends_only')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO user_settings (user_id, display_name)
SELECT id, LEFT(COALESCE(NULLIF(split_part(email, '@', 1), ''), 'Time Banker'), 40)
FROM users;
