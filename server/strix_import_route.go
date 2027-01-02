package server

// 021 T030: the import runs when a scan finishes, once.
//
// The importer (T021-T026) and the route that starts a scan (T031) existed, and
// nothing joined them: a finished scan left its findings in its run directory
// until someone called the importer by hand. This is the join, and it is a route
// rather than a timer because the product has no scheduler for scans and a timer
// that guesses when an engine is done is a second source of truth about state.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// strixImportResponse is what one import did, in the operator's terms.
type strixImportResponse struct {
	ScanID     int64  `json:"scan_id"`
	ScanState  string `json:"scan_state"`
	Outcome    string `json:"outcome"`
	Created    int    `json:"created"`
	Duplicates int    `json:"duplicates"`
	Incomplete int    `json:"incomplete"`
	Refused    int    `json:"refused"`
	Linked     int    `json:"linked"`
	Artifacts  int    `json:"artifacts"`
	Note       string `json:"note,omitempty"`
}

// strixImportHandler answers POST /api/strix/scans/{id}/import.
func (s *Server) strixImportHandler(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "no database")
		return
	}
	rawID := r.PathValue("id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "the scan id must be a positive integer")
		return
	}
	ctx := r.Context()

	var status string
	var taskID sql.NullInt64
	if err := s.m.pg.QueryRowContext(ctx,
		`SELECT status, task_id FROM external_scans WHERE id=$1`, id).Scan(&status, &taskID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, fmt.Sprintf("no scan %d", id))
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !taskID.Valid || taskID.Int64 <= 0 {
		// The importer refuses this too, but saying it here names the reason
		// before any work is done.
		writeErr(w, http.StatusConflict, "this scan has no task, and an imported finding must have one")
		return
	}

	scanID := fmt.Sprintf("scan-%d", id)
	state, outcome, err := s.strixScanOutcome(ctx, scanID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if state == "running" || state == "queued" {
		writeErr(w, http.StatusConflict, fmt.Sprintf("the scan is still %s; its findings are imported when it finishes", state))
		return
	}

	records, err := s.strixFindings(ctx, scanID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	artifacts, artifactNote, err := s.strixArtifacts(ctx, scanID)
	if err != nil {
		// A run with no report files is not an error to import from: the findings
		// answer already refused that case. A report the bridge could not read is.
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}

	result, err := s.ImportStrixFindings(ctx, StrixImportRequest{
		ScanID: id, Records: records, Artifacts: artifacts,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// done, not "imported": the scan's own lifecycle is the runner's, and this
	// route only records that its findings were taken.
	if status != "failed" && status != "cancelled" {
		// queued as well as running: a start that died between the row and the
		// spawn leaves a queued row, and an import on it must close it - otherwise
		// the one-live-scan index keeps the task blocked until another start.
		if _, err := s.m.pg.ExecContext(ctx, `UPDATE external_scans SET status='done' WHERE id=$1 AND status IN ('running','queued')`, id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	// 021 T032: a scan whose findings were imported is over, so the bridge
	// connection that owned it is let go rather than kept for the server's life.
	s.strixSweepSessions(ctx)

	writeJSON(w, http.StatusOK, strixImportResponse{
		ScanID: id, ScanState: state, Outcome: outcome,
		Created: result.Created, Duplicates: result.Duplicates, Incomplete: result.Incomplete,
		Refused: result.Refused, Linked: result.Linked, Artifacts: len(artifacts),
		Note: artifactNote,
	})
}

// strixScanOutcome asks the bridge what became of the scan.
func (s *Server) strixScanOutcome(ctx context.Context, scanID string) (state, outcome string, err error) {
	payload, err := s.callStrixTool(ctx, "scan_status", map[string]any{"scan_id": scanID})
	if err != nil {
		return "", "", err
	}
	state = stringField(payload, "state")
	if state == "" {
		state = "unknown"
	}
	return state, stringField(payload, "outcome"), nil
}

// strixFindings asks the bridge for the run's mapped records.
func (s *Server) strixFindings(ctx context.Context, scanID string) ([]StrixImportRecord, error) {
	payload, err := s.callStrixTool(ctx, "findings", map[string]any{"scan_id": scanID})
	if err != nil {
		return nil, err
	}
	raw, ok := payload["records"]
	if !ok {
		return nil, errors.New("the bridge returned no records")
	}
	body, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var records []StrixImportRecord
	if err := json.Unmarshal(body, &records); err != nil {
		return nil, fmt.Errorf("the bridge's records are not readable: %w", err)
	}
	return records, nil
}

// strixArtifacts asks the bridge for the run's report files and their hashes.
// A run whose report files are not there yet is imported with none: the findings
// answer is the one that decides whether there is anything to import.
func (s *Server) strixArtifacts(ctx context.Context, scanID string) ([]StrixImportArtifact, string, error) {
	payload, err := s.callStrixTool(ctx, "report", map[string]any{"scan_id": scanID})
	if err != nil {
		if strings.Contains(err.Error(), "no report files yet") {
			return nil, "no report files were in the run directory, so no artifacts were attached", nil
		}
		return nil, "", err
	}
	raw, ok := payload["artifacts"]
	if !ok {
		return nil, "the bridge returned no artifacts", nil
	}
	body, err := json.Marshal(raw)
	if err != nil {
		return nil, "", err
	}
	var artifacts []StrixImportArtifact
	if err := json.Unmarshal(body, &artifacts); err != nil {
		return nil, "", fmt.Errorf("the bridge's artifacts are not readable: %w", err)
	}
	return artifacts, "", nil
}
