package server

// 024 T061: the scope profile of one engagement, as the settings screen sees it.
//
// The three things an operator narrows for an engagement are one object here -
// the exact-endpoint profile, the hunting mode and the mutating-probe opt-in -
// because they are one decision ("how far may this engagement go") even though
// they are three columns and one table underneath. The UI form posts them back
// whole, and this handler validates the whole object before writing any of it:
// half a profile saved is a scope nobody described.

import (
	"encoding/json"
	"net/http"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/intercept"
)

type scopeProfilePayload struct {
	ExactEndpoints      []string `json:"exact_endpoints"`
	HuntingMode         string   `json:"hunting_mode"`
	AllowMutatingProbes bool     `json:"allow_mutating_probes"`
	MutatingMethods     []string `json:"mutating_probe_methods"`
	// CachedEvidence is read-only: what a misconfig-mode run may analyse.
	CachedEvidence int `json:"cached_evidence"`
}

func (s *Server) getTaskScopeProfile(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := pathInt(r, "id")
	if !ok || taskID <= 0 {
		writeErr(w, 400, "bad task id")
		return
	}
	ctx := r.Context()
	exact, err := pg.ExactEndpoints(ctx, taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	mode, err := pg.HuntingMode(ctx, taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	allow, methods, err := pg.MutatingProbes(ctx, taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	cached, err := pg.CachedEvidenceCount(ctx, taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if exact == nil {
		exact = []string{}
	}
	if methods == nil {
		methods = []string{}
	}
	writeJSON(w, 200, scopeProfilePayload{
		ExactEndpoints: exact, HuntingMode: mode, AllowMutatingProbes: allow,
		MutatingMethods: methods, CachedEvidence: cached,
	})
}

func (s *Server) putTaskScopeProfile(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	taskID, ok := pathInt(r, "id")
	if !ok || taskID <= 0 {
		writeErr(w, 400, "bad task id")
		return
	}
	var in scopeProfilePayload
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, "invalid scope profile: "+err.Error())
		return
	}
	// Validate the whole object first: a profile that does not load must not be
	// half-written, because half of it is a scope nobody described.
	if _, err := intercept.ParseExactScope(in.ExactEndpoints); err != nil {
		writeErr(w, 400, "exact-endpoint profile: "+err.Error())
		return
	}
	if in.HuntingMode == "" {
		in.HuntingMode = db.HuntingLive
	}
	if in.HuntingMode != db.HuntingLive && in.HuntingMode != db.HuntingMisconfigCached {
		writeErr(w, 400, "hunting mode must be live or misconfig_cached")
		return
	}
	ctx := r.Context()
	if err := pg.SetExactEndpoints(ctx, taskID, in.ExactEndpoints); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := pg.SetHuntingMode(ctx, taskID, in.HuntingMode); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := pg.SetMutatingProbes(ctx, taskID, in.AllowMutatingProbes, in.MutatingMethods); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cached, _ := pg.CachedEvidenceCount(ctx, taskID)
	writeJSON(w, 200, scopeProfilePayload{
		ExactEndpoints: in.ExactEndpoints, HuntingMode: in.HuntingMode,
		AllowMutatingProbes: in.AllowMutatingProbes, MutatingMethods: in.MutatingMethods,
		CachedEvidence: cached,
	})
}
