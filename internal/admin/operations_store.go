package admin

import (
	"context"
	"fmt"
	"time"
)

func (s *DatabaseStore) Overview(ctx context.Context) (Overview, error) {
	var value Overview
	err := s.pool.QueryRow(ctx, `WITH policy AS (
		SELECT inactivity_days FROM account_auto_delete_policy WHERE id=1
	), accounts AS (
		SELECT COUNT(*) AS total,
			COUNT(*) FILTER (WHERE u.last_seen_at >= NOW() - make_interval(days => p.inactivity_days)) AS active,
			COUNT(*) FILTER (WHERE u.last_seen_at < NOW() - make_interval(days => p.inactivity_days)) AS inactive,
			p.inactivity_days
		FROM users u CROSS JOIN policy p GROUP BY p.inactivity_days
	), totals AS (
		SELECT COALESCE(SUM(work_milliseconds),0) AS work_ms,
			COALESCE(SUM(play_milliseconds),0) AS play_ms FROM leaderboard_stats
	)
	SELECT COALESCE(a.total,0),COALESCE(a.active,0),COALESCE(a.inactive,0),p.inactivity_days,
		t.work_ms,t.play_ms,
		(SELECT COUNT(*) FROM direct_messages),
		(SELECT COUNT(*) FROM system_announcements),
		(SELECT COUNT(*) FROM admin_jobs WHERE state='failed'),NOW()
	FROM policy p LEFT JOIN accounts a ON TRUE CROSS JOIN totals t`).Scan(
		&value.TotalUsers, &value.ActiveUsers, &value.InactiveUsers, &value.InactivityDays,
		&value.CompletedWorkMilliseconds, &value.CompletedPlayMilliseconds,
		&value.MessageCount, &value.AnnouncementCount, &value.FailedJobCount, &value.RefreshedAt)
	if err != nil {
		return Overview{}, fmt.Errorf("query admin overview: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) Jobs(ctx context.Context, page, pageSize int, state string) (JobPage, error) {
	value := JobPage{Jobs: make([]JobSummary, 0), Page: page, PageSize: pageSize}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM admin_jobs WHERE $1='' OR state=$1`, state).Scan(&value.Total); err != nil {
		return JobPage{}, fmt.Errorf("count admin jobs: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT id,job_type,state,progress,retry_count,error_summary,created_at,started_at,finished_at
		FROM admin_jobs WHERE $1='' OR state=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, state, pageSize, (page-1)*pageSize)
	if err != nil {
		return JobPage{}, fmt.Errorf("query admin jobs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var job JobSummary
		if err := rows.Scan(&job.ID, &job.JobType, &job.State, &job.Progress, &job.RetryCount,
			&job.ErrorSummary, &job.CreatedAt, &job.StartedAt, &job.FinishedAt); err != nil {
			return JobPage{}, fmt.Errorf("scan admin job: %w", err)
		}
		value.Jobs = append(value.Jobs, job)
	}
	if err := rows.Err(); err != nil {
		return JobPage{}, fmt.Errorf("read admin jobs: %w", err)
	}
	value.TotalPages = int((value.Total + int64(pageSize) - 1) / int64(pageSize))
	return value, nil
}

func (s *DatabaseStore) AuditEvents(ctx context.Context, filter AuditFilter) (AuditPage, error) {
	value := AuditPage{Events: make([]AuditEvent, 0), Page: filter.Page, PageSize: filter.PageSize}
	where := `FROM admin_audit_events WHERE
		($1='' OR actor_label ILIKE '%' || $1 || '%') AND
		($2='' OR action ILIKE '%' || $2 || '%') AND
		($3='' OR target_label ILIKE '%' || $3 || '%' OR target_id::text=$3) AND
		($4='' OR result=$4) AND
		($5='' OR request_id=$5) AND
		($6::timestamptz IS NULL OR created_at >= $6) AND
		($7::timestamptz IS NULL OR created_at < $7)`
	args := []any{filter.Actor, filter.Action, filter.Target, filter.Result, filter.RequestID, filter.From, filter.To}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) `+where, args...).Scan(&value.Total); err != nil {
		return AuditPage{}, fmt.Errorf("count admin audit events: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT id,actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id,created_at `+where+
		` ORDER BY created_at DESC,id DESC LIMIT $8 OFFSET $9`, append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return AuditPage{}, fmt.Errorf("query admin audit events: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var event AuditEvent
		if err := rows.Scan(&event.ID, &event.ActorID, &event.ActorLabel, &event.Action, &event.TargetType,
			&event.TargetID, &event.TargetLabel, &event.Result, &event.Reason, &event.RequestID, &event.CreatedAt); err != nil {
			return AuditPage{}, fmt.Errorf("scan admin audit event: %w", err)
		}
		value.Events = append(value.Events, event)
	}
	if err := rows.Err(); err != nil {
		return AuditPage{}, fmt.Errorf("read admin audit events: %w", err)
	}
	value.TotalPages = int((value.Total + int64(filter.PageSize) - 1) / int64(filter.PageSize))
	return value, nil
}

// AuditToExclusive converts the inclusive date chosen in the browser to an
// exclusive UTC boundary without depending on the server's local timezone.
func AuditToExclusive(day time.Time) time.Time { return day.AddDate(0, 0, 1) }
