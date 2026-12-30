package server

// Phase 024 T032a: the operator's canary registry.
//
// These routes are how an owner enrolls a canary in their own application and
// takes it down again. They are operator routes: the enrolment names the
// authenticated session that made it, the same principal the tier decision
// records, and an anonymous enrolment is refused. No agent tool reaches them,
// and no tool can create a canary: the only canary that can back poc_verified is
// one an operator enrolled here.

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

type canaryEnrollRequest struct {
	TaskID int64  `json:"task_id"`
	Host   string `json:"host"`
	Path   string `json:"path"`
	Token  string `json:"token"`
	Note   string `json:"note"`
}

// canaryEnroll serves POST /api/canaries.
func (s *Server) canaryEnroll(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.PG() == nil {
		writeErr(w, http.StatusServiceUnavailable, "the canary registry needs a database")
		return
	}
	principal := s.operatorPrincipal(r)
	if principal == "" {
		writeErr(w, http.StatusUnauthorized, "enrolling a canary needs an authenticated operator session")
		return
	}
	var req canaryEnrollRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	c, err := s.m.PG().EnrollCanary(r.Context(), db.CanaryEnroll{
		TaskID: req.TaskID,
		Host:   strings.TrimSpace(req.Host),
		Path:   strings.TrimSpace(req.Path),
		Token:  strings.TrimSpace(req.Token),
		Note:   strings.TrimSpace(req.Note),
		Actor:  principal,
	})
	if err != nil {
		// A refused enrolment is the operator's own input, so it is a 400 and the
		// message says what to change.
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canary": c, "principal": principal})
}

// canaryList serves GET /api/canaries.
func (s *Server) canaryList(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.PG() == nil {
		writeErr(w, http.StatusServiceUnavailable, "the canary registry needs a database")
		return
	}
	if s.operatorPrincipal(r) == "" {
		writeErr(w, http.StatusUnauthorized, "listing canaries needs an authenticated operator session")
		return
	}
	canaries, err := s.m.PG().ListCanaries(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canaries": canaries})
}

// canaryRevoke serves POST /api/canaries/{id}/revoke.
func (s *Server) canaryRevoke(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.PG() == nil {
		writeErr(w, http.StatusServiceUnavailable, "the canary registry needs a database")
		return
	}
	principal := s.operatorPrincipal(r)
	if principal == "" {
		writeErr(w, http.StatusUnauthorized, "revoking a canary needs an authenticated operator session")
		return
	}
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid canary id")
		return
	}
	revoked, err := s.m.PG().RevokeCanary(r.Context(), id, principal)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !revoked {
		writeErr(w, http.StatusConflict, "no live canary with that id")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"canary_id": id, "revoked": true, "principal": principal})
}
