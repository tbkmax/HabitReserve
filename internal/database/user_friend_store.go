package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

func (s *UserStore) Friends(ctx context.Context, id int64, search string) ([]user.Friend, error) {
	const base = `SELECT u.id, total_ranking.rank, settings.display_name, settings.accent_color, settings.banner_preset,
		u.is_demo, CASE
			WHEN relation.status = 'accepted' THEN 'friend'
			WHEN relation.requested_by = $1 THEN 'outgoing'
			WHEN relation.status = 'pending' THEN 'incoming'
			ELSE 'none' END,
		CASE WHEN relation.status = 'accepted' THEN state.balance_seconds + CASE
				WHEN state.mode = 'working' THEN GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - state.anchor_at))))::BIGINT
				WHEN state.mode = 'playing' THEN -GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - state.anchor_at))))::BIGINT
				ELSE 0 END
			ELSE 0 END,
		CASE WHEN relation.status = 'accepted' THEN state.mode ELSE 'idle' END, CURRENT_TIMESTAMP,
		settings.allow_friend_requests, settings.profile_visibility,
		relation.status = 'accepted' AND EXISTS (SELECT 1 FROM user_presence_sessions presence
			WHERE presence.user_id = u.id AND presence.last_seen_at >= CURRENT_TIMESTAMP - INTERVAL '2 minutes'),
		CASE WHEN relation.status = 'accepted' THEN LEAST(8, GREATEST(0,
			FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - u.last_seen_at)) / 86400)::BIGINT)) ELSE 0 END
	FROM users u
	JOIN user_settings settings ON settings.user_id = u.id
	JOIN time_bank_states state ON state.user_id = u.id
	JOIN (
		SELECT user_id, RANK() OVER (ORDER BY work_seconds-play_seconds DESC) AS rank
		FROM leaderboard_stats
	) total_ranking ON total_ranking.user_id = u.id
	LEFT JOIN friendships relation ON relation.user_id = LEAST($1, u.id)
		AND relation.friend_id = GREATEST($1, u.id)
	WHERE u.id <> $1 AND `
	query := base + `relation.user_id IS NOT NULL
		ORDER BY CASE relation.status WHEN 'accepted' THEN 0 ELSE 1 END, settings.display_name, u.id LIMIT 100`
	arguments := []any{id}
	if strings.TrimSpace(search) != "" {
		query = base + `settings.display_name ILIKE $2
			ORDER BY CASE WHEN relation.status = 'accepted' THEN 0 WHEN relation.status = 'pending' THEN 1 ELSE 2 END,
			settings.display_name, u.id LIMIT 30`
		arguments = append(arguments, "%"+strings.TrimSpace(search)+"%")
	}
	rows, err := s.pool.Query(ctx, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("query friends: %w", err)
	}
	defer rows.Close()
	friends := make([]user.Friend, 0)
	for rows.Next() {
		var friend user.Friend
		if err := rows.Scan(&friend.UserID, &friend.Rank, &friend.DisplayName, &friend.AccentColor, &friend.BannerPreset,
			&friend.IsDemo, &friend.Relationship, &friend.BalanceSeconds, &friend.Mode, &friend.AnchorAt, &friend.AllowFriendRequests, &friend.Visibility,
			&friend.Online, &friend.LastSeenDays); err != nil {
			return nil, fmt.Errorf("scan friend: %w", err)
		}
		friends = append(friends, friend)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read friends: %w", err)
	}
	return friends, nil
}

func orderedPair(firstID, secondID int64) (int64, int64) {
	if firstID < secondID {
		return firstID, secondID
	}
	return secondID, firstID
}

func (s *UserStore) RequestFriend(ctx context.Context, requesterID, addresseeID int64) error {
	if requesterID == addresseeID {
		return user.ErrForbidden
	}
	firstID, secondID := orderedPair(requesterID, addresseeID)
	command, err := s.pool.Exec(ctx, `INSERT INTO friendships (user_id, friend_id, requested_by, status)
		SELECT $1, $2, $3, CASE WHEN is_demo THEN 'accepted' ELSE 'pending' END
		FROM users JOIN user_settings ON user_settings.user_id=users.id
		WHERE users.id=$4 AND (users.is_demo OR user_settings.allow_friend_requests)
		ON CONFLICT (user_id, friend_id) DO NOTHING`, firstID, secondID, requesterID, addresseeID)
	if err != nil {
		return fmt.Errorf("request friend: %w", err)
	}
	if command.RowsAffected() == 0 {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id=$1)`, addresseeID).Scan(&exists); err != nil {
			return fmt.Errorf("check friend: %w", err)
		}
		if !exists {
			return user.ErrNotFound
		}
		var allowed bool
		if err := s.pool.QueryRow(ctx, `SELECT is_demo OR allow_friend_requests FROM users JOIN user_settings ON user_settings.user_id=users.id WHERE users.id=$1`, addresseeID).Scan(&allowed); err != nil {
			return fmt.Errorf("check friend permission: %w", err)
		}
		if !allowed {
			return user.ErrForbidden
		}
		return user.ErrConflict
	}
	return nil
}

func (s *UserStore) AcceptFriend(ctx context.Context, addresseeID, requesterID int64) error {
	firstID, secondID := orderedPair(addresseeID, requesterID)
	command, err := s.pool.Exec(ctx, `UPDATE friendships SET status='accepted', updated_at=NOW()
		WHERE user_id=$1 AND friend_id=$2 AND status='pending' AND requested_by=$3`, firstID, secondID, requesterID)
	if err != nil {
		return fmt.Errorf("accept friend: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) DeleteFriend(ctx context.Context, id, otherID int64) error {
	if id == otherID {
		return user.ErrForbidden
	}
	firstID, secondID := orderedPair(id, otherID)
	command, err := s.pool.Exec(ctx, `DELETE FROM friendships WHERE user_id=$1 AND friend_id=$2`, firstID, secondID)
	if err != nil {
		return fmt.Errorf("delete friend: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) FriendIDs(ctx context.Context, id int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT CASE WHEN user_id=$1 THEN friend_id ELSE user_id END
		FROM friendships WHERE status='accepted' AND (user_id=$1 OR friend_id=$1)`, id)
	if err != nil {
		return nil, fmt.Errorf("query friend ids: %w", err)
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var friendID int64
		if err := rows.Scan(&friendID); err != nil {
			return nil, fmt.Errorf("scan friend id: %w", err)
		}
		ids = append(ids, friendID)
	}
	return ids, rows.Err()
}

func (s *UserStore) AreFriends(ctx context.Context, firstID, secondID int64) (bool, error) {
	firstID, secondID = orderedPair(firstID, secondID)
	var value bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM friendships
		WHERE user_id=$1 AND friend_id=$2 AND status='accepted')`, firstID, secondID).Scan(&value)
	if err != nil {
		return false, fmt.Errorf("check friendship: %w", err)
	}
	return value, nil
}

func (s *UserStore) CanDirectMessage(ctx context.Context, senderID, recipientID int64) (bool, error) {
	if senderID == recipientID {
		return false, nil
	}
	var visibility user.Visibility
	var recipientIsDemo bool
	err := s.pool.QueryRow(ctx, `SELECT settings.profile_visibility, recipient.is_demo
		FROM user_settings settings JOIN users recipient ON recipient.id=settings.user_id
		WHERE settings.user_id=$1`, recipientID).Scan(&visibility, &recipientIsDemo)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, user.ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("check direct message permission: %w", err)
	}
	if recipientIsDemo {
		return false, nil
	}
	if visibility == user.VisibilityPublic {
		return true, nil
	}
	if visibility == user.VisibilityFriendsOnly {
		return s.AreFriends(ctx, senderID, recipientID)
	}
	return false, nil
}
