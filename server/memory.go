package server

import (
	"errors"
	"net/http"

	"github.com/abdelrhmansilem/virusai/db"
)

// ---------- memory facts (phase 004A) ----------
//
// Memory is operator-visible and project-scoped. Identity facts are global and
// always confirmed; engagement facts belong to one project; a lesson can only
// be created by promoting a confirmed finding (the generic POST refuses it).

// memoryErr writes the status matching a db memory error and reports whether it
// handled the error.
func memoryErr(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, db.ErrMemoryTextEmpty),
		errors.Is(err, db.ErrMemoryTextTooLong),
		errors.Is(err, db.ErrMemoryLayerInvalid),
		errors.Is(err, db.ErrMemoryStateInvalid),
		errors.Is(err, db.ErrMemoryIdentityConfirmed),
		errors.Is(err, db.ErrLessonNeedsPromotion):
		writeErr(w, 400, err.Error())
	case errors.Is(err, db.ErrProjectNotFound), errors.Is(err, db.ErrMemoryFactNotFound):
		writeErr(w, 404, err.Error())
	case errors.Is(err, db.ErrFindingNotFound):
		writeErr(w, 404, "finding not found")
	case errors.Is(err, db.ErrFindingNotConfirmed), errors.Is(err, db.ErrLessonAlreadyPromoted):
		writeErr(w, 409, err.Error())
	default:
		writeErr(w, 500, err.Error())
	}
	return true
}

// pgListIdentityMemory returns the global identity facts (project_id NULL).
func (s *Server) pgListIdentityMemory(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	facts, err := pg.ListIdentityFacts()
	if memoryErr(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"facts": facts})
}

func (s *Server) pgCreateIdentityMemory(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	fact, err := pg.CreateIdentityFact(req.Text)
	if memoryErr(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"fact": fact})
}

func (s *Server) pgListProjectMemory(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	facts, err := pg.ListProjectFacts(p.ID, q.Get("layer"), q.Get("state"))
	if memoryErr(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"facts": facts})
}

func (s *Server) pgCreateProjectMemory(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	var req struct {
		Layer string `json:"layer"`
		Text  string `json:"text"`
		State string `json:"state"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	fact, err := pg.CreateProjectFact(p.ID, req.Layer, req.State, req.Text)
	if memoryErr(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"fact": fact})
}

func (s *Server) pgUpdateMemoryFact(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad memory fact id")
		return
	}
	var req struct {
		Text  *string `json:"text"`
		State *string `json:"state"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	fact, err := pg.UpdateMemoryFact(id, req.Text, req.State)
	if memoryErr(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"fact": fact})
}

func (s *Server) pgDeleteMemoryFact(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad memory fact id")
		return
	}
	deleted, err := pg.DeleteMemoryFact(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !deleted {
		writeErr(w, 404, "memory fact not found")
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}

// pgPromoteMemoryLesson is the only path that writes a lesson fact: the finding
// must exist and be confirmed, and each finding promotes once per project.
func (s *Server) pgPromoteMemoryLesson(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	var req struct {
		FindingID int64  `json:"finding_id"`
		Text      string `json:"text"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	if req.FindingID <= 0 {
		writeErr(w, 400, "finding_id is required")
		return
	}
	fact, err := pg.PromoteLesson(p.ID, req.FindingID, req.Text)
	if memoryErr(w, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"fact": fact})
}
