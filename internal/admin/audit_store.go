package admin

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

func (s *DatabaseStore) RecordAudit(ctx context.Context, event AuditEvent) error {
	return recordAudit(ctx, s.pool, event)
}

type auditExecutor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func recordAudit(ctx context.Context, executor auditExecutor, event AuditEvent) error {
	_, err := executor.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, event.ActorID, event.ActorLabel, event.Action, event.TargetType, event.TargetID, event.TargetLabel, event.Result, event.Reason, event.RequestID)
	if err != nil {
		return fmt.Errorf("record admin audit: %w", err)
	}
	return nil
}
