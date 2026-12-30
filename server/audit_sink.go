package server

import (
	"context"
	"log"
	"time"

	"github.com/abdelrhmansilem/virusai/guard"
)

// FR-05: the Guard's audit ring is capped at 2000 entries and dies with the
// process, so every gated tool call is also written to guard_audit. The Guard
// calls its sink from its own goroutine (guard.record), so the write never
// delays the tool call it records.
const (
	guardAuditWriteTimeout = 5 * time.Second // one INSERT
	guardAuditRetention    = 90 * 24 * time.Hour
	guardAuditPurgeEvery   = 24 * time.Hour
	guardAuditPurgeTimeout = time.Minute
)

// guardAuditSink returns the sink that persists one audit entry for taskID.
// insert is injected — db.DB.InsertGuardAudit in production — so tests can
// observe the write without PostgreSQL. A failed write is logged and dropped,
// never retried: the in-memory ring still has the entry, and persistence is
// best-effort by contract.
func guardAuditSink(taskID int64, insert func(ctx context.Context, taskID, ts int64, tool, action, reason, command string) error) guard.AuditSink {
	return func(e guard.AuditEntry) {
		ctx, cancel := context.WithTimeout(context.Background(), guardAuditWriteTimeout)
		defer cancel()
		if err := insert(ctx, taskID, e.TS, e.Tool, e.Action, e.Reason, e.Command); err != nil {
			log.Printf("[guard] audit persist failed for task %d: %v", taskID, err)
		}
	}
}

// auditSinkFor returns the persistence sink for one task's Guard, or nil when
// there is no database to write to (nil sink keeps the ring memory-only).
func (m *Manager) auditSinkFor(taskID int64) guard.AuditSink {
	if m == nil || m.pg == nil || taskID <= 0 {
		return nil
	}
	return guardAuditSink(taskID, m.pg.InsertGuardAudit)
}

// runGuardAuditRetention deletes guard_audit rows past guardAuditRetention, once
// at startup and then daily, until ctx ends. A failed pass is logged and retried
// on the next tick: retention is housekeeping, not a request path.
func (s *Server) runGuardAuditRetention(ctx context.Context) {
	if s == nil || s.m == nil || s.m.pg == nil {
		return
	}
	purge := func() {
		pctx, cancel := context.WithTimeout(ctx, guardAuditPurgeTimeout)
		defer cancel()
		n, err := s.m.pg.PurgeOldGuardAudit(pctx, guardAuditRetention)
		if err != nil {
			log.Printf("[guard] audit retention pass failed: %v", err)
			return
		}
		if n > 0 {
			log.Printf("[guard] audit retention removed %d rows older than %s", n, guardAuditRetention)
		}
	}
	purge()
	tick := time.NewTicker(guardAuditPurgeEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			purge()
		}
	}
}
