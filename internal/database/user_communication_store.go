package database

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

func (s *UserStore) DMConversations(ctx context.Context, id int64) ([]user.DMConversation, error) {
	rows, err := s.pool.Query(ctx, `WITH messages AS (
		SELECT DISTINCT ON (other_id) other_id, body, created_at
		FROM (SELECT CASE WHEN sender_id=$1 THEN recipient_id ELSE sender_id END AS other_id,
			body, created_at, id FROM direct_messages WHERE sender_id=$1 OR recipient_id=$1) all_messages
		ORDER BY other_id, id DESC
	), unread AS (
		SELECT sender_id AS other_id, COUNT(*) AS count FROM direct_messages
		WHERE recipient_id=$1 AND read_at IS NULL GROUP BY sender_id
	)
	SELECT m.other_id, s.display_name, s.accent_color, s.profile_visibility,
		m.body, m.created_at, COALESCE(u.count, 0)
	FROM messages m JOIN user_settings s ON s.user_id=m.other_id
	LEFT JOIN unread u ON u.other_id=m.other_id ORDER BY m.created_at DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("query direct message conversations: %w", err)
	}
	defer rows.Close()
	values := make([]user.DMConversation, 0)
	for rows.Next() {
		var value user.DMConversation
		if err := rows.Scan(&value.UserID, &value.DisplayName, &value.AccentColor, &value.Visibility,
			&value.LastMessage, &value.LastMessageAt, &value.UnreadCount); err != nil {
			return nil, fmt.Errorf("scan direct message conversation: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read direct message conversations: %w", err)
	}
	sort.Slice(values, func(i, j int) bool { return values[i].LastMessageAt.After(values[j].LastMessageAt) })
	return values, nil
}

func (s *UserStore) SystemAnnouncements(ctx context.Context, userID int64, beforeID int64, limit int) ([]user.SystemAnnouncement, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id,a.body,COALESCE(a.published_at,a.publish_at,a.created_at),reads.read_at
		FROM system_announcements a LEFT JOIN system_announcement_reads reads
			ON reads.announcement_id=a.id AND reads.user_id=$1
		WHERE (a.status='published' OR (a.status='scheduled' AND a.publish_at<=NOW()))
			AND (a.expires_at IS NULL OR a.expires_at>NOW()) AND ($2=0 OR a.id<$2)
		ORDER BY a.id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("query system announcements: %w", err)
	}
	defer rows.Close()
	values := make([]user.SystemAnnouncement, 0)
	for rows.Next() {
		var value user.SystemAnnouncement
		if err := rows.Scan(&value.ID, &value.Body, &value.CreatedAt, &value.ReadAt); err != nil {
			return nil, fmt.Errorf("scan system announcement: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read system announcements: %w", err)
	}
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
	return values, nil
}

func (s *UserStore) MarkSystemAnnouncementsRead(ctx context.Context, userID, upToAnnouncementID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO system_announcement_reads (user_id,announcement_id)
		SELECT $1,a.id FROM system_announcements a
		WHERE a.id<=$2 AND (a.status='published' OR (a.status='scheduled' AND a.publish_at<=NOW()))
			AND (a.expires_at IS NULL OR a.expires_at>NOW())
		ON CONFLICT (user_id,announcement_id) DO NOTHING`, userID, upToAnnouncementID)
	if err != nil {
		return fmt.Errorf("mark system announcements read: %w", err)
	}
	return nil
}

func (s *UserStore) SystemAnnouncementUnreadCount(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM system_announcements a
		LEFT JOIN system_announcement_reads reads ON reads.announcement_id=a.id AND reads.user_id=$1
		WHERE reads.announcement_id IS NULL AND (a.status='published' OR (a.status='scheduled' AND a.publish_at<=NOW()))
			AND (a.expires_at IS NULL OR a.expires_at>NOW())`, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread system announcements: %w", err)
	}
	return count, nil
}

func (s *UserStore) DirectMessages(ctx context.Context, id, otherID int64, beforeID int64, limit int) ([]user.DirectMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, sender_id, recipient_id, body, created_at, read_at
		FROM direct_messages WHERE ((sender_id=$1 AND recipient_id=$2) OR (sender_id=$2 AND recipient_id=$1))
		AND ($3=0 OR id<$3) ORDER BY id DESC LIMIT $4`, id, otherID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("query direct messages: %w", err)
	}
	defer rows.Close()
	values := make([]user.DirectMessage, 0)
	for rows.Next() {
		var value user.DirectMessage
		if err := rows.Scan(&value.ID, &value.SenderID, &value.RecipientID, &value.Body, &value.CreatedAt, &value.ReadAt); err != nil {
			return nil, fmt.Errorf("scan direct message: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
	return values, nil
}

func (s *UserStore) CreateDirectMessage(ctx context.Context, senderID, recipientID int64, body string) (user.DirectMessage, error) {
	var value user.DirectMessage
	err := s.pool.QueryRow(ctx, `INSERT INTO direct_messages (sender_id, recipient_id, body)
		SELECT $1::BIGINT, $2::BIGINT, $3::TEXT FROM user_settings settings
		JOIN users recipient ON recipient.id=settings.user_id AND NOT recipient.is_demo
		WHERE settings.user_id=$2::BIGINT AND $1::BIGINT<>$2::BIGINT AND
		(settings.profile_visibility='public' OR (settings.profile_visibility='friends_only' AND EXISTS (
			SELECT 1 FROM friendships f WHERE f.user_id=LEAST($1::BIGINT, $2::BIGINT) AND f.friend_id=GREATEST($1::BIGINT, $2::BIGINT) AND f.status='accepted')))
		RETURNING id, sender_id, recipient_id, body, created_at, read_at`, senderID, recipientID, body).
		Scan(&value.ID, &value.SenderID, &value.RecipientID, &value.Body, &value.CreatedAt, &value.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.DirectMessage{}, user.ErrForbidden
	}
	if err != nil {
		return user.DirectMessage{}, fmt.Errorf("create direct message: %w", err)
	}
	return value, nil
}

func (s *UserStore) MarkDirectMessagesRead(ctx context.Context, recipientID, senderID, upToMessageID int64) (user.DirectMessageReadReceipt, error) {
	var receipt user.DirectMessageReadReceipt
	err := s.pool.QueryRow(ctx, `WITH updated AS (
		UPDATE direct_messages SET read_at=NOW()
		WHERE recipient_id=$1 AND sender_id=$2 AND id<=$3 AND read_at IS NULL
		RETURNING id, read_at
	), candidates AS (
		SELECT id, read_at FROM updated
		UNION ALL
		SELECT id, read_at FROM direct_messages
		WHERE recipient_id=$1 AND sender_id=$2 AND id<=$3 AND read_at IS NOT NULL
	)
	SELECT $1, id, read_at FROM candidates ORDER BY id DESC LIMIT 1`, recipientID, senderID, upToMessageID).
		Scan(&receipt.ReaderID, &receipt.UpToMessageID, &receipt.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.DirectMessageReadReceipt{}, user.ErrNotFound
	}
	if err != nil {
		return user.DirectMessageReadReceipt{}, fmt.Errorf("mark direct messages read: %w", err)
	}
	return receipt, nil
}
