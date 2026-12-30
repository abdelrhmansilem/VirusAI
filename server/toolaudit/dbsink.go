package toolaudit

import (
	"context"
	"encoding/json"

	"github.com/abdelrhmansilem/virusai/db"
)

// Appender is the subset of db.ExplorationStore the sink needs.
type Appender interface {
	AppendActivity(db.Activity) (int64, error)
}

// DBWriter persists one Record as one activity row. All additive audit fields
// (start timestamp, task id, outcome, duration, error code, target) go into the
// existing metadata JSONB column — no schema change.
type DBWriter struct {
	appender Appender
}

func NewDBWriter(a Appender) *DBWriter { return &DBWriter{appender: a} }

func (w *DBWriter) WriteAudit(_ context.Context, rec Record) error {
	if w == nil || w.appender == nil {
		return nil
	}
	meta := map[string]any{
		"started_at":  rec.StartedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
		"task_id":     rec.TaskID,
		"actor":       rec.Actor,
		"target":      rec.Target,
		"outcome":     rec.Outcome,
		"error_code":  rec.ErrorCode,
		"reason":      rec.Reason,
		"duration_ms": rec.Duration.Milliseconds(),
	}
	b, _ := json.Marshal(meta)
	summary := rec.Target
	if summary == "" {
		summary = rec.Tool
	}
	_, err := w.appender.AppendActivity(db.Activity{
		Worker:   rec.Actor,
		Kind:     "tool_use",
		Tool:     rec.Tool,
		IsError:  rec.Outcome != "success",
		Summary:  summary,
		Detail:   rec.Detail,
		Metadata: b,
	})
	return err
}
