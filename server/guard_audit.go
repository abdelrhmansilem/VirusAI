package server

import (
	"log"
	"net/http"
	"strconv"

	pgdb "github.com/abdelrhmansilem/virusai/db"
)

// taskPersistedAudit returns the persisted guard audit ring for a task
// (PERF-01). The in-memory Guard.Audit() ring is capped and lost on restart;
// this reads the append-only PostgreSQL copy written by the guard's sink.
func (s *Server) taskPersistedAudit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			writeErr(w, 400, "invalid limit")
			return
		}
	}
	entries, err := s.m.PG().GuardAudit(r.Context(), id, limit)
	if err != nil {
		log.Printf("[tasks] persisted audit query failed for %d: %v", id, err)
		writeErr(w, 500, "audit query failed")
		return
	}
	if entries == nil {
		entries = []pgdb.GuardAuditEntry{}
	}
	writeJSON(w, 200, entries)
}

// queryGuardAudit handles structured querying over all guard audit entries (FR-14 / T3.6).
func (s *Server) queryGuardAudit(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}

	q := r.URL.Query()
	var filter pgdb.GuardAuditFilter

	if taskIDStr := q.Get("task_id"); taskIDStr != "" {
		if id, err := strconv.ParseInt(taskIDStr, 10, 64); err == nil && id > 0 {
			filter.TaskID = id
		}
	}
	filter.Tool = q.Get("tool_name")
	if filter.Tool == "" {
		filter.Tool = q.Get("tool")
	}
	filter.Action = q.Get("action")

	if sinceStr := q.Get("since"); sinceStr != "" {
		if since, err := strconv.ParseInt(sinceStr, 10, 64); err == nil && since > 0 {
			filter.Since = since
		}
	}
	if untilStr := q.Get("until"); untilStr != "" {
		if until, err := strconv.ParseInt(untilStr, 10, 64); err == nil && until > 0 {
			filter.Until = until
		}
	}

	filter.Limit = atoiDefault(q.Get("limit"), 100)
	filter.Offset = atoiDefault(q.Get("offset"), 0)

	res, err := pg.QueryGuardAudit(r.Context(), filter)
	if err != nil {
		log.Printf("[guard_audit] query failed: %v", err)
		writeErr(w, 500, "failed to query guard audit log")
		return
	}

	writeJSON(w, 200, res)
}

