package server

import (
	"net/http"

	"github.com/abdelrhmansilem/virusai/db"
)

// squadCoverage is the phase-016 manager view: overall totals plus per-class and
// per-asset sums from db.CoverageSummary, and a report-gaps list of every
// blocked / untested cell with its reason. A blocked or untested row is never a
// pass, so it is surfaced as a gap the report must mention (plan.md section 7).
// Mounted at /api/tasks/{id}/squad-coverage because /api/tasks/{id}/coverage is
// the pre-existing asset-coverage endpoint.
func (s *Server) squadCoverage(w http.ResponseWriter, r *http.Request) {
	taskID, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid task id")
		return
	}
	sum, err := s.m.PG().CoverageSummary(taskID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows, err := s.m.PG().ListCoverage(taskID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	gaps := []map[string]any{}
	for _, row := range rows {
		if row.State == db.CoverageBlocked || row.State == db.CoverageUntested {
			gaps = append(gaps, map[string]any{
				"asset": row.Asset, "class": row.Class, "state": row.State, "reason": row.Reason,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task_id": taskID, "summary": sum, "rows": rows, "report_gaps": gaps,
	})
}
