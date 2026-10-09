package admin

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type auditRecorder struct {
	query string
	args  []any
	err   error
}

func (r *auditRecorder) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	r.query, r.args = query, args
	return pgconn.CommandTag{}, r.err
}

func TestRecordAuditWritesCompleteEventAndPropagatesFailure(t *testing.T) {
	actorID, targetID := int64(9), int64(2)
	event := AuditEvent{ActorID: &actorID, ActorLabel: "owner@example.test", Action: "user.delete", TargetType: "user", TargetID: &targetID, TargetLabel: "Person", Result: "success", Reason: "account owner request", RequestID: "request-123"}
	recorder := &auditRecorder{}
	if err := recordAudit(context.Background(), recorder, event); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recorder.query, "INSERT INTO admin_audit_events") || len(recorder.args) != 9 {
		t.Fatalf("audit query/arguments = %q %#v", recorder.query, recorder.args)
	}
	want := []any{event.ActorID, event.ActorLabel, event.Action, event.TargetType, event.TargetID, event.TargetLabel, event.Result, event.Reason, event.RequestID}
	for i := range want {
		if recorder.args[i] != want[i] {
			t.Fatalf("audit argument %d = %#v, want %#v", i, recorder.args[i], want[i])
		}
	}
	recorder.err = errors.New("audit write failed")
	if err := recordAudit(context.Background(), recorder, event); err == nil || !strings.Contains(err.Error(), "audit write failed") {
		t.Fatalf("audit write failure = %v", err)
	}
}
