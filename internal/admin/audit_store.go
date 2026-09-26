package admin

import (
	"context"
	"fmt"
)

func (s *DatabaseStore) RecordAudit(ctx context.Context, event AuditEvent) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, event.ActorID, event.ActorLabel, event.Action, event.TargetType, event.TargetID, event.TargetLabel, event.Result, event.Reason, event.RequestID)
	if err != nil {
		return fmt.Errorf("record admin audit: %w", err)
	}
	return nil
}
