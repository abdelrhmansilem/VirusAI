package server

import (
	"context"
	"errors"
	"testing"

	"github.com/abdelrhmansilem/virusai/guard"
)

type auditWrite struct {
	taskID                        int64
	ts                            int64
	tool, action, reason, command string
}

// The sink writes the entry against the task that produced it, with every field
// the query API filters on (FR-05 / FR-14).
func TestGuardAuditSinkPersistsEntry(t *testing.T) {
	var writes []auditWrite
	sink := guardAuditSink(42, func(_ context.Context, taskID, ts int64, tool, action, reason, command string) error {
		writes = append(writes, auditWrite{taskID, ts, tool, action, reason, command})
		return nil
	})

	sink(guard.AuditEntry{TS: 1700000000, Tool: "Shell", Action: "block", Reason: "deny rule", Command: "rm -rf /"})

	if len(writes) != 1 {
		t.Fatalf("writes=%d want 1", len(writes))
	}
	want := auditWrite{42, 1700000000, "Shell", "block", "deny rule", "rm -rf /"}
	if writes[0] != want {
		t.Fatalf("write=%+v want %+v", writes[0], want)
	}
}

// A failing write is dropped, not retried and not panicked: persistence is
// best-effort and the Guard's in-memory ring still holds the entry.
func TestGuardAuditSinkDropsFailedWrite(t *testing.T) {
	calls := 0
	sink := guardAuditSink(7, func(context.Context, int64, int64, string, string, string, string) error {
		calls++
		return errors.New("database is down")
	})

	sink(guard.AuditEntry{TS: 1, Tool: "Shell", Action: "allow"})

	if calls != 1 {
		t.Fatalf("insert calls=%d want exactly 1 (no retry)", calls)
	}
}

// Without a database there is no sink at all, so the Guard keeps its ring
// memory-only instead of dereferencing a nil DB.
func TestAuditSinkForWithoutDatabase(t *testing.T) {
	m := &Manager{}
	if sink := m.auditSinkFor(1); sink != nil {
		t.Fatal("a manager without PostgreSQL returned an audit sink")
	}
	var nilManager *Manager
	if sink := nilManager.auditSinkFor(1); sink != nil {
		t.Fatal("a nil manager returned an audit sink")
	}
}
