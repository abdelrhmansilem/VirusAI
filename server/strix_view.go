package server

// 021 T027: what the panel reads - the scans an operator started and what the
// importer did with their findings.
//
// Both are read-only and both read tables that already exist (0033's
// external_scans and external_scan_imports). The view is deliberately not the
// findings page: a row here is a record of what the engine produced and what the
// importer did with it - imported, refused, or incomplete - and the finding
// itself is reviewed where every other finding is.

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// strixViewLimit is the page size these two reads default to and cap at. The
// tables grow with every scan, and a panel that pulled all of them would be slow
// exactly when an operator is looking for what just happened.
const (
	strixViewDefaultLimit = 50
	strixViewMaxLimit     = 200
)

func strixLimit(r *http.Request) (int, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return strixViewDefaultLimit, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, false
	}
	if n > strixViewMaxLimit {
		n = strixViewMaxLimit
	}
	return n, true
}

type strixScanView struct {
	ID          int64    `json:"id"`
	TaskID      int64    `json:"task_id"`
	Engine      string   `json:"engine"`
	Status      string   `json:"status"`
	Policy      string   `json:"policy"`
	Mode        string   `json:"mode"`
	Targets     []string `json:"targets"`
	RunDir      string   `json:"run_dir"`
	Error       string   `json:"error"`
	StartedBy   string   `json:"started_by"`
	CreatedAt   string   `json:"created_at"`
	StartedAt   string   `json:"started_at,omitempty"`
	FinishedAt  string   `json:"finished_at,omitempty"`
	IsLive      bool     `json:"is_live"`
	TargetCount int      `json:"target_count"`
}

type strixImportView struct {
	ID          int64  `json:"id"`
	ScanID      int64  `json:"scan_id"`
	Source      string `json:"source"`
	ExternalKey string `json:"external_key"`
	FindingID   int64  `json:"finding_id"`
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	FindingName string `json:"finding_name"`
	Severity    string `json:"severity"`
	Lifecycle   string `json:"lifecycle_state"`
	CreatedAt   string `json:"created_at"`
}

// strixScansHandler answers GET /api/strix/scans.
func (s *Server) strixScansHandler(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "no database")
		return
	}
	limit, ok := strixLimit(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "limit must be a positive integer")
		return
	}
	rows, err := s.m.pg.QueryContext(r.Context(), `
SELECT id, COALESCE(task_id,0), engine, status, policy, mode, targets, run_dir, error, started_by,
       created_at, started_at, finished_at
FROM external_scans ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	out := []strixScanView{}
	for rows.Next() {
		var v strixScanView
		var targets string
		var created time.Time
		var started, finished sql.NullTime
		if err := rows.Scan(&v.ID, &v.TaskID, &v.Engine, &v.Status, &v.Policy, &v.Mode, &targets,
			&v.RunDir, &v.Error, &v.StartedBy, &created, &started, &finished); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		v.Targets = decodeStringList(targets)
		v.TargetCount = len(v.Targets)
		v.CreatedAt = created.UTC().Format("2006-01-02T15:04:05Z")
		if started.Valid {
			v.StartedAt = started.Time.UTC().Format("2006-01-02T15:04:05Z")
		}
		if finished.Valid {
			v.FinishedAt = finished.Time.UTC().Format("2006-01-02T15:04:05Z")
		}
		// "Active" is the two states the concurrency rule counts, not a guess
		// from a timestamp: a scan that was never stopped is still live.
		v.IsLive = v.Status == "queued" || v.Status == "running"
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"scans": out, "limit": limit})
}

// strixImportsHandler answers GET /api/strix/imports.
func (s *Server) strixImportsHandler(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "no database")
		return
	}
	limit, ok := strixLimit(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "limit must be a positive integer")
		return
	}
	rows, err := s.m.pg.QueryContext(r.Context(), `
SELECT i.id, i.scan_id, i.source, i.external_key, COALESCE(i.finding_id,0), i.status, i.reason,
       i.created_at, COALESCE(f.name,''), COALESCE(f.severity,''), COALESCE(f.lifecycle_state,'')
FROM external_scan_imports i
LEFT JOIN findings f ON f.id = i.finding_id
ORDER BY i.id DESC LIMIT $1`, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	out := []strixImportView{}
	for rows.Next() {
		var v strixImportView
		var created time.Time
		if err := rows.Scan(&v.ID, &v.ScanID, &v.Source, &v.ExternalKey, &v.FindingID, &v.Status,
			&v.Reason, &created, &v.FindingName, &v.Severity, &v.Lifecycle); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		v.CreatedAt = created.UTC().Format("2006-01-02T15:04:05Z")
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imports": out, "limit": limit})
}

// decodeStringList reads the JSONB text array these columns hold, and never
// fails the request over it: a row whose targets cannot be decoded still has a
// status and a time, which is what an operator needs first.
func decodeStringList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}
