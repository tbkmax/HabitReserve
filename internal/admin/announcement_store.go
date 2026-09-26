package admin

import (
	"context"
	"fmt"
	"time"
)

func (s *DatabaseStore) Announcements(ctx context.Context) ([]Announcement, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,body,audience,
		CASE WHEN status IN ('published','scheduled') AND expires_at<=NOW() THEN 'expired'
			WHEN status='scheduled' AND publish_at<=NOW() THEN 'published' ELSE status END,
		publish_at,expires_at,published_at,created_at
		FROM system_announcements ORDER BY created_at DESC,id DESC LIMIT 200`)
	if err != nil {
		return nil, fmt.Errorf("query announcements: %w", err)
	}
	defer rows.Close()
	values := make([]Announcement, 0)
	for rows.Next() {
		var value Announcement
		if err := rows.Scan(&value.ID, &value.Body, &value.Audience, &value.Status, &value.PublishAt, &value.ExpiresAt, &value.PublishedAt, &value.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan announcement: %w", err)
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (s *DatabaseStore) CreateAnnouncement(ctx context.Context, actor Administrator, input AnnouncementInput, requestID string) (Announcement, error) {
	if !actor.CanManageAnnouncements() {
		return Announcement{}, ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Announcement{}, fmt.Errorf("begin announcement: %w", err)
	}
	defer tx.Rollback(ctx)
	var value Announcement
	var publishedAt *time.Time
	if input.Status == "published" {
		now := time.Now().UTC()
		publishedAt = &now
	}
	err = tx.QueryRow(ctx, `INSERT INTO system_announcements (body,status,publish_at,expires_at,published_at,created_by)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id,body,audience,status,publish_at,expires_at,published_at,created_at`, input.Body, input.Status, input.PublishAt, input.ExpiresAt, publishedAt, actor.ID).Scan(
		&value.ID, &value.Body, &value.Audience, &value.Status, &value.PublishAt, &value.ExpiresAt, &value.PublishedAt, &value.CreatedAt)
	if err != nil {
		return Announcement{}, fmt.Errorf("create announcement: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,$3,'announcement',$4,'Announcement','success','',$5)`, actor.ID, actor.Email, "announcement."+input.Status, value.ID, requestID)
	if err != nil {
		return Announcement{}, fmt.Errorf("audit announcement: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Announcement{}, fmt.Errorf("commit announcement: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) CancelAnnouncement(ctx context.Context, actor Administrator, id int64, requestID string) error {
	if !actor.CanManageAnnouncements() {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin cancel announcement: %w", err)
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, `UPDATE system_announcements SET status='cancelled',cancelled_at=NOW(),updated_at=NOW()
		WHERE id=$1 AND status IN ('draft','scheduled','published')`, id)
	if err != nil {
		return fmt.Errorf("cancel announcement: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,'announcement.cancel','announcement',$3,'Announcement','success','',$4)`, actor.ID, actor.Email, id, requestID)
	if err != nil {
		return fmt.Errorf("audit announcement cancellation: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) PublishAnnouncement(ctx context.Context, actor Administrator, id int64, requestID string) error {
	if !actor.CanManageAnnouncements() {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin publish announcement: %w", err)
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, `UPDATE system_announcements SET status='published',publish_at=NULL,published_at=NOW(),updated_at=NOW() WHERE id=$1 AND status='draft'`, id)
	if err != nil {
		return fmt.Errorf("publish announcement: %w", err)
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id) VALUES ($1,$2,'announcement.published','announcement',$3,'Announcement','success','',$4)`, actor.ID, actor.Email, id, requestID)
	if err != nil {
		return fmt.Errorf("audit announcement publish: %w", err)
	}
	return tx.Commit(ctx)
}
