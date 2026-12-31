package server

// 019 T025, backend half: the run's threat models as an API a page can read.
//
// The agent tools (server/threat_model_tools.go) are the writing and reading
// surface for a hunter. This file is the operator's view of the same rows: what
// models exist for a task, and one model with its amendments. It reads; it never
// creates, edits or folds anything, because those decisions belong to the run
// and its tools, and a page that could silently amend a model would be a second
// writer with no attribution.

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// threatModelSummary is one row of the list. The body is not included: the list
// is for choosing a model, and a task can carry a body per target.
type threatModelSummary struct {
	ID         int64  `json:"id"`
	TargetKey  string `json:"target_key"`
	Mode       string `json:"mode"`
	BodyBytes  int    `json:"body_bytes"`
	Amendments int    `json:"amendments"`
	Unfolded   int    `json:"unfolded"`
	UpdatedAt  string `json:"updated_at"`
	CreatedAt  string `json:"created_at"`
}

// taskThreatModels lists a task's threat models with their amendment counts.
func (s *Server) taskThreatModels(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "task id is not a number")
		return
	}
	models, err := s.m.pg.ListThreatModels(r.Context(), taskID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list threat models")
		return
	}
	out := make([]threatModelSummary, 0, len(models))
	for _, m := range models {
		amendments, err := s.m.pg.ListAmendments(r.Context(), m.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not list amendments")
			return
		}
		out = append(out, threatModelSummary{
			ID:         m.ID,
			TargetKey:  m.TargetKey,
			Mode:       m.Mode,
			BodyBytes:  len(m.Body),
			Amendments: len(amendments),
			Unfolded:   len(agent.UnfoldedAmendments(amendments)),
			UpdatedAt:  m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
			CreatedAt:  m.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"task_id": t.ID, "models": out})
}

// taskThreatModel returns one model with its amendments. A target with no model
// is a named 404, never an empty 200: "no model for this target" is a fact the
// page has to show, not a model that happens to be blank.
func (s *Server) taskThreatModel(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "task id is not a number")
		return
	}
	key := r.PathValue("key")
	if key == "" {
		writeErr(w, http.StatusBadRequest, "target key is required")
		return
	}
	model, err := s.m.pg.GetThreatModel(r.Context(), taskID, key)
	if errors.Is(err, db.ErrThreatModelNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":      "no threat model for this target",
			"reason":     "not_found",
			"target_key": key,
		})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not read the threat model")
		return
	}
	amendments, err := s.m.pg.ListAmendments(r.Context(), model.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list amendments")
		return
	}
	view, err := agent.BuildThreatModelView(model, amendments, key)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not build the model view")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task_id":    t.ID,
		"model":      view,
		"updated_at": model.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		"created_at": model.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	})
}
