package server

// Phase 024 T021: the ledger submit endpoint.
//
// The candidate ledger is where three actors meet: recon, the family specialist
// and the code auditor can all surface one root cause, and the ledger turns that
// into one candidate with three submissions (SC-003). The dedup logic itself
// lives in db.SubmitCandidate, next to the UNIQUE constraint that makes it hold
// under concurrency; this handler validates the request, derives which family
// owns the class, and reports which candidate the submission landed on.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/abdelrhmansilem/virusai/agent/families"
	"github.com/abdelrhmansilem/virusai/db"
)

type ledgerSubmitRequest struct {
	Class     string   `json:"class"`
	Target    string   `json:"target"`
	RootCause string   `json:"root_cause"`
	Evidence  []string `json:"evidence"`
	Actor     string   `json:"actor"`
	Role      string   `json:"role"`
	Note      string   `json:"note"`
}

type ledgerSubmitResponse struct {
	CandidateID int64  `json:"candidate_id"`
	DedupKey    string `json:"dedup_key"`
	Outcome     string `json:"outcome"`
	OwnerRole   string `json:"owner_role"`
}

// ledgerSubmit serves POST /api/ledger/submissions.
func (s *Server) ledgerSubmit(w http.ResponseWriter, r *http.Request) {
	var req ledgerSubmitRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if s.m == nil || s.m.PG() == nil {
		writeErr(w, http.StatusServiceUnavailable, "the ledger needs a database")
		return
	}

	// The owning family is derived, never taken from the request: a caller that
	// could name its own owner_role could file a class under a family that does
	// not own it, and the ledger is what the report counts.
	owner := ""
	if manifest, err := families.Load(); err == nil {
		if role, ok := manifest.FamilyFor(req.Class); ok {
			owner = role
		}
	} else {
		// The manifest is embedded; failing to read it is a broken build, and
		// filing candidates with no owner would quietly weaken FR-003.
		writeErr(w, http.StatusInternalServerError, "family manifest could not be loaded: "+err.Error())
		return
	}

	got, err := s.m.PG().SubmitCandidate(r.Context(), db.CandidateSubmission{
		Class:     req.Class,
		Target:    req.Target,
		RootCause: req.RootCause,
		OwnerRole: owner,
		Evidence:  req.Evidence,
		Actor:     req.Actor,
		Role:      req.Role,
		Note:      req.Note,
	})
	if err != nil {
		if errors.Is(err, db.ErrIncompleteSubmission) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.Contains(err.Error(), "needs an actor") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ledgerSubmitResponse{
		CandidateID: got.CandidateID,
		DedupKey:    got.DedupKey,
		Outcome:     got.Outcome,
		OwnerRole:   owner,
	})
}
