\set ON_ERROR_STOP on

DO $recovery$
DECLARE
    missing_tables text;
    invalid_constraints bigint;
    missing_settings bigint;
    missing_states bigint;
    missing_rankings bigint;
    ranking_mismatches bigint;
    ranking_mismatch_example text;
    invalid_running_states bigint;
    sequence_item record;
    sequence_name text;
    sequence_is_behind boolean;
BEGIN
    SELECT string_agg(required.name, ', ' ORDER BY required.name)
    INTO missing_tables
    FROM (VALUES
        ('users'),
        ('user_settings'),
        ('time_bank_states'),
        ('time_bank_sessions'),
        ('friendships'),
        ('leaderboard_stats'),
        ('direct_messages'),
        ('admin_users'),
        ('admin_sessions'),
        ('admin_audit_events'),
        ('user_presence_sessions'),
        ('system_announcements'),
        ('system_announcement_reads'),
        ('desktop_sessions'),
        ('account_auto_delete_policy'),
        ('account_auto_delete_whitelist'),
        ('schema_migrations')
    ) AS required(name)
    WHERE to_regclass('public.' || required.name) IS NULL;

    IF missing_tables IS NOT NULL THEN
        RAISE EXCEPTION 'restore is missing required tables: %', missing_tables;
    END IF;

    SELECT count(*)
    INTO invalid_constraints
    FROM pg_constraint
    WHERE connamespace = 'public'::regnamespace AND NOT convalidated;
    IF invalid_constraints <> 0 THEN
        RAISE EXCEPTION 'restore has % unvalidated constraints', invalid_constraints;
    END IF;

    SELECT count(*) INTO missing_settings
    FROM users u LEFT JOIN user_settings s ON s.user_id = u.id
    WHERE s.user_id IS NULL;
    IF missing_settings <> 0 THEN
        RAISE EXCEPTION 'restore has % users without settings', missing_settings;
    END IF;

    SELECT count(*) INTO missing_states
    FROM users u LEFT JOIN time_bank_states s ON s.user_id = u.id
    WHERE s.user_id IS NULL;
    IF missing_states <> 0 THEN
        RAISE EXCEPTION 'restore has % users without HabitReserve state', missing_states;
    END IF;

    SELECT count(*) INTO missing_rankings
    FROM users u LEFT JOIN leaderboard_stats s ON s.user_id = u.id
    WHERE s.user_id IS NULL;
    IF missing_rankings <> 0 THEN
        RAISE EXCEPTION 'restore has % users without leaderboard state', missing_rankings;
    END IF;

    WITH sessions AS (
        SELECT user_id,
               COALESCE(sum(duration_milliseconds) FILTER (WHERE mode = 'working'), 0) AS work_milliseconds,
               COALESCE(sum(duration_milliseconds) FILTER (WHERE mode = 'playing'), 0) AS play_milliseconds
        FROM time_bank_sessions
        GROUP BY user_id
    ), mismatches AS (
        SELECT ranking.user_id,
               ranking.work_milliseconds AS recorded_work_ms,
               ranking.play_milliseconds AS recorded_play_ms,
               ranking.work_seconds AS recorded_work_s,
               ranking.play_seconds AS recorded_play_s,
               COALESCE(sessions.work_milliseconds, 0) AS session_work_ms,
               COALESCE(sessions.play_milliseconds, 0) AS session_play_ms
        FROM leaderboard_stats ranking
        LEFT JOIN sessions ON sessions.user_id = ranking.user_id
        WHERE ranking.work_milliseconds <> COALESCE(sessions.work_milliseconds, 0)
           OR ranking.play_milliseconds <> COALESCE(sessions.play_milliseconds, 0)
           OR ranking.work_seconds <> floor(COALESCE(sessions.work_milliseconds, 0) / 1000)
           OR ranking.play_seconds <> floor(COALESCE(sessions.play_milliseconds, 0) / 1000)
    )
    SELECT count(*), min(format(
        'user_id=%s work_ms=%s/%s play_ms=%s/%s work_s=%s/%s play_s=%s/%s',
        user_id, recorded_work_ms, session_work_ms, recorded_play_ms, session_play_ms,
        recorded_work_s, floor(session_work_ms / 1000),
        recorded_play_s, floor(session_play_ms / 1000)
    )) INTO ranking_mismatches, ranking_mismatch_example
    FROM mismatches;
    IF ranking_mismatches <> 0 THEN
        RAISE EXCEPTION 'restore has % leaderboard/session mismatches; example: %',
            ranking_mismatches, ranking_mismatch_example;
    END IF;

    SELECT count(*) INTO invalid_running_states
    FROM time_bank_states
    WHERE (mode IN ('working', 'playing') AND activity_mode IS NULL)
       OR anchor_at > CURRENT_TIMESTAMP + interval '5 minutes';
    IF invalid_running_states <> 0 THEN
        RAISE EXCEPTION 'restore has % invalid HabitReserve states', invalid_running_states;
    END IF;

    FOR sequence_item IN
        SELECT * FROM (VALUES
            ('users', 'id'),
            ('time_bank_sessions', 'id'),
            ('direct_messages', 'id'),
            ('admin_users', 'id'),
            ('admin_audit_events', 'id'),
            ('system_announcements', 'id')
        ) AS serial_columns(table_name, column_name)
    LOOP
        sequence_name := pg_get_serial_sequence('public.' || sequence_item.table_name, sequence_item.column_name);
        IF sequence_name IS NULL THEN
            RAISE EXCEPTION 'restore is missing the sequence for %.%', sequence_item.table_name, sequence_item.column_name;
        END IF;
        EXECUTE format(
            'SELECT last_value < COALESCE((SELECT max(%I) FROM %I), 0) FROM %s',
            sequence_item.column_name,
            sequence_item.table_name,
            sequence_name
        ) INTO sequence_is_behind;
        IF sequence_is_behind THEN
            RAISE EXCEPTION 'restore sequence % is behind %.%', sequence_name, sequence_item.table_name, sequence_item.column_name;
        END IF;
    END LOOP;
END
$recovery$;

WITH counts AS (
    SELECT 'users' AS table_name, count(*) AS row_count FROM users
    UNION ALL SELECT 'user_settings', count(*) FROM user_settings
    UNION ALL SELECT 'time_bank_states', count(*) FROM time_bank_states
    UNION ALL SELECT 'time_bank_sessions', count(*) FROM time_bank_sessions
    UNION ALL SELECT 'leaderboard_stats', count(*) FROM leaderboard_stats
    UNION ALL SELECT 'friendships', count(*) FROM friendships
    UNION ALL SELECT 'direct_messages', count(*) FROM direct_messages
    UNION ALL SELECT 'desktop_sessions', count(*) FROM desktop_sessions
    UNION ALL SELECT 'admin_users', count(*) FROM admin_users
    UNION ALL SELECT 'admin_sessions', count(*) FROM admin_sessions
    UNION ALL SELECT 'admin_audit_events', count(*) FROM admin_audit_events
    UNION ALL SELECT 'system_announcements', count(*) FROM system_announcements
    UNION ALL SELECT 'system_announcement_reads', count(*) FROM system_announcement_reads
    UNION ALL SELECT 'account_auto_delete_whitelist', count(*) FROM account_auto_delete_whitelist
)
SELECT table_name, row_count FROM counts ORDER BY table_name;

SELECT count(*) AS running_time_banks
FROM time_bank_states
WHERE mode IN ('working', 'playing');
