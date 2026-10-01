UPDATE user_settings
SET display_name = 'HabitReserve Demo',
    bio = 'A sample friend showing how live progress and profiles work.'
WHERE user_id = (
    SELECT id
    FROM users
    WHERE email = 'demo@timebank.local'
)
AND display_name = 'Time Bank Demo';
