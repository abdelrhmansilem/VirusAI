package server

// 021 T032: stop a scan the product started.
//
// The start route keeps the bridge connection that spawned the engine (see
// strix_session.go), so a stop is a call on that same connection: the bridge
// still holds the process group it created, and `cancel` refuses anything it did
// not start. Nothing in this route names a pid, and nothing it acts on comes from
// the run directory - a scan's own directory is writable by the engine, so a
// record there can never be the proof that stopping it is safe.

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// strixCancelResponse is what one stop did, in the operator's terms.
type strixCancelResponse struct {
	ID           int64  `json:"id"`
	ScanID       string `json:"scan_id"`
	Status       string `json:"status"`
	Signal       string `json:"signal"`
	Stopped      bool   `json:"stopped"`
	AuditWritten bool   `json:"audit_written"`
	Reason       string `json:"reason,omitempty"`
}

// strixCancelScanHandler answers POST /api/strix/scans/{id}/cancel.
func (s *Server) strixCancelScanHandler(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "no database")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "the scan id must be a positive integer")
		return
	}
	ctx := r.Context()

	var status string
	if err := s.m.pg.QueryRowContext(ctx,
		`SELECT status FROM external_scans WHERE id=$1`, id).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, fmt.Sprintf("no scan %d", id))
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if status != "queued" && status != "running" {
		// A finished scan is not stopped, and saying so is not the same answer as
		// "the stop failed".
		s.strixCloseSession(id)
		writeErr(w, http.StatusConflict, fmt.Sprintf("the scan is already %s; there is nothing to stop", status))
		return
	}

	scanID := fmt.Sprintf("scan-%d", id)
	payload, err := s.strixSessionCall(ctx, id, "cancel", map[string]any{"scan_id": scanID})
	if err != nil {
		// The connection is of no further use either way: the bridge refused, so
		// either it does not own this scan or the engine is already gone. The row
		// is left alone - what an exit means belongs to the runner and to the
		// import, and this route does not get to guess it.
		s.strixCloseSession(id)
		if errors.Is(err, errStrixUnreachable) {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeErr(w, http.StatusConflict, err.Error())
		return
	}

	stopped := payload["stopped"] == true
	signal := stringField(payload, "signal")
	auditWritten := payload["audit_written"] == true
	outcome := "cancelled"
	reason := ""
	if !stopped {
		// A stop that did not stop the process is reported as a failure, not as a
		// cancellation: the engine may still be running.
		outcome = "failed"
		reason = fmt.Sprintf("the engine did not exit after %s", signal)
	}
	if reason == "" && !auditWritten {
		// The stop happened; the missing audit row is reported, not hidden.
		reason = "the stop happened but its audit row could not be written"
	}
	if _, err := s.m.pg.ExecContext(ctx, `
UPDATE external_scans SET status=$2, error=$3, finished_at=now()
WHERE id=$1 AND status IN ('queued','running')`, id, outcome, reason); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.strixCloseSession(id)

	writeJSON(w, http.StatusOK, strixCancelResponse{
		ID: id, ScanID: scanID, Status: outcome, Signal: signal,
		Stopped: stopped, AuditWritten: auditWritten, Reason: reason,
	})
}
