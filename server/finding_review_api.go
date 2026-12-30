package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// HTTP review endpoints (FR-004 on the HTTP path). The actor is the JWT subject
// (the authenticated username, authMe pattern); the role is read from the task
// row in the DB. Every write reuses the same db cores as the tools, so the
// shared transitionInTx gate and its FR-011 violation event are identical on
// both paths.
func findingIDFromPath(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	return id, err == nil && id > 0
}

func decodeReviewBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}
func (s *Server) findingCritique(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	var a struct {
		KillConditions json.RawMessage `json:"kill_conditions"`
		Verdict        string          `json:"verdict"`
		Notes          string          `json:"notes"`
		Evidence       json.RawMessage `json:"evidence"`
	}
	if !decodeReviewBody(w, r, &a) {
		return
	}
	actor := s.approver(r)
	_, role := roleForFindingTask(r.Context(), s.m.PG(), id)
	out, err := doCritique(r.Context(), s.m.PG(), id, actor, role, a.KillConditions, a.Verdict, a.Notes, a.Evidence)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
func (s *Server) findingValidate(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	var a struct {
		Gates           json.RawMessage `json:"gates"`
		PocArtifact     string          `json:"poc_artifact"`
		ReplayArtifact  string          `json:"replay_artifact"`
		Verdict         string          `json:"verdict"`
		Tier            string          `json:"tier"`
		CanaryID        int64           `json:"canary_id"`
		GatewayEvidence string          `json:"gateway_evidence"`
		ControlArtifact string          `json:"control_artifact"`
		Notes           string          `json:"notes"`
	}
	if !decodeReviewBody(w, r, &a) {
		return
	}
	actor := s.approver(r)
	_, role := roleForFindingTask(r.Context(), s.m.PG(), id)
	out, err := doValidate(r.Context(), s.m.PG(), id, actor, role, a.Gates, a.PocArtifact, a.ReplayArtifact, a.Verdict, a.Notes, a.Tier, a.CanaryID, a.GatewayEvidence, a.ControlArtifact)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
func (s *Server) findingAttachEvidence(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	var a struct {
		Kind string `json:"kind"`
		Ref  string `json:"ref"`
	}
	if !decodeReviewBody(w, r, &a) {
		return
	}
	actor := s.approver(r)
	_, role := roleForFindingTask(r.Context(), s.m.PG(), id)
	out, err := doAttachEvidence(r.Context(), s.m.PG(), id, actor, role, a.Kind, a.Ref)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
func (s *Server) findingRecordCoverage(w http.ResponseWriter, r *http.Request) {
	taskID, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid task id")
		return
	}
	var a struct {
		Asset  string `json:"asset"`
		Class  string `json:"class"`
		State  string `json:"state"`
		Reason string `json:"reason"`
	}
	if !decodeReviewBody(w, r, &a) {
		return
	}
	role, _ := roleResolverFromDB(s.m.PG())(taskID)
	out, err := doRecordCoverage(r.Context(), s.m.PG(), taskID, role, a.Asset, a.Class, a.State, a.Reason)
	if err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
func (s *Server) findingEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	events, err := s.m.PG().ListFindingEvents(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The triage trail and the revision trail are part of the same answer: "what
	// happened to this finding" is not a lifecycle-only question (020b T016/T017).
	triage, err := s.m.PG().TriageEvents(r.Context(), id, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	history, err := s.m.PG().UpdateHistoryFor(r.Context(), id, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"finding_id": id, "events": events, "triage": triage, "history": history})
}

func (s *Server) findingReviews(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	reviews, err := s.m.PG().ListFindingReviews(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"finding_id": id, "reviews": reviews})
}

// findingSetStatus moves a finding's triage status and records who moved it and
// why (020b T016 / FR-012). The lifecycle gate is untouched: this is the human
// triage column, and the transition path that decides validated/reported is a
// different machine that keeps its own append-only events.
func (s *Server) findingSetStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := findingIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid finding id")
		return
	}
	var a struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeReviewBody(w, r, &a) {
		return
	}
	if strings.TrimSpace(a.Status) == "" {
		writeErr(w, http.StatusBadRequest, "status is required")
		return
	}
	actor := s.approver(r)
	n, err := s.m.PG().SetFindingStatusBy(r.Context(), id, a.Status, actor, a.Reason)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	events, _ := s.m.PG().TriageEvents(r.Context(), id, 20)
	writeJSON(w, http.StatusOK, map[string]any{"finding_id": id, "changed": n > 0, "status": strings.TrimSpace(a.Status), "history": events})
}
