ALTER TABLE user_settings
    ADD COLUMN allow_friend_requests BOOLEAN NOT NULL DEFAULT TRUE;

WITH duplicates AS (
    SELECT user_id, ROW_NUMBER() OVER (PARTITION BY LOWER(display_name) ORDER BY user_id) AS duplicate_number
    FROM user_settings
)
UPDATE user_settings AS settings
SET display_name = LEFT(settings.display_name, GREATEST(0, 39 - LENGTH(settings.user_id::TEXT))) || '-' || settings.user_id
FROM duplicates
WHERE duplicates.user_id = settings.user_id AND duplicates.duplicate_number > 1;

CREATE UNIQUE INDEX user_settings_display_name_unique_idx
    ON user_settings (LOWER(display_name));

CREATE TABLE leaderboard_stats (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    work_seconds BIGINT NOT NULL DEFAULT 0 CHECK (work_seconds >= 0),
    play_seconds BIGINT NOT NULL DEFAULT 0 CHECK (play_seconds >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO leaderboard_stats (user_id, work_seconds, play_seconds)
SELECT u.id,
       COALESCE(SUM(s.duration_seconds) FILTER (WHERE s.mode = 'working'), 0),
       COALESCE(SUM(s.duration_seconds) FILTER (WHERE s.mode = 'playing'), 0)
FROM users u
LEFT JOIN time_bank_sessions s ON s.user_id = u.id
GROUP BY u.id;

CREATE INDEX leaderboard_stats_work_idx
    ON leaderboard_stats (work_seconds DESC, user_id ASC);
CREATE INDEX leaderboard_stats_play_idx
    ON leaderboard_stats (play_seconds DESC, user_id ASC);
CREATE INDEX leaderboard_stats_total_idx
    ON leaderboard_stats ((work_seconds - play_seconds) DESC, user_id ASC);
