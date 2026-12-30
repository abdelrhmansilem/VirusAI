package server

// 020b T018 / FR-014: the duplicate judge.
//
// Two reports of the same defect split the evidence and make a report look
// padded. The deterministic key (target plus root-cause signature) finds the
// candidates cheaply and explainably; a configured model answers the harder
// question - is this the same root cause? - and its answer is stored with its
// name and its reason. With no model configured, or when the model fails, the
// deterministic answer stands and says so: a dedupe verdict that silently
// pretended to be a model's would be worse than none.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

// dedupeProfileEnv names the LLM profile used to judge duplicates. Unset means
// the deterministic path only.
const dedupeProfileEnv = "VIRUSAI_FINDING_DEDUPE_PROFILE"

// findingDedupe is the evidence.Dedupe implementation.
type findingDedupe struct{ s *Server }

// Decide computes the key, finds the candidates and returns the verdict to store.
func (d findingDedupe) Decide(ctx context.Context, in db.RecordFindingInput) (db.Dedupe, error) {
	key := report.RootCauseKey(in.Target, in.VulnClass, in.Name)
	if key == "" {
		return db.Dedupe{}, nil
	}
	candidates, err := d.s.m.pg.FindDedupeCandidates(ctx, key, in.TaskID, 0, 5)
	if err != nil {
		return db.Dedupe{}, fmt.Errorf("duplicate check could not read candidates: %w", err)
	}
	if len(candidates) == 0 {
		return db.Dedupe{RootCauseKey: key, Model: "deterministic", Reason: "first finding with this root-cause key"}, nil
	}
	ids := make([]report.DedupeCandidate, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, report.DedupeCandidate{ID: c.ID, VulnClass: c.VulnClass, Name: c.Name, Severity: c.Severity, Summary: c.Summary})
	}
	if canonical, reason, model, ok := d.askModel(ctx, in, ids); ok {
		return db.Dedupe{RootCauseKey: key, CanonicalID: canonical, Model: model, Reason: reason}, nil
	}
	// Deterministic fallback: the newest finding with the same key is the
	// canonical one, and the reason says this was the fallback rather than a
	// judgement.
	return db.Dedupe{
		RootCauseKey: key,
		CanonicalID:  candidates[0].ID,
		Model:        "deterministic",
		Reason:       fmt.Sprintf("same root-cause key as finding %d (deterministic fallback; no model judged this)", candidates[0].ID),
	}, nil
}

// askModel runs the configured profile, if any, and parses its answer. ok=false
// means "use the deterministic answer" - never an error, because a dedupe
// judgement is advisory and must not fail a finding.
func (d findingDedupe) askModel(ctx context.Context, in db.RecordFindingInput, candidates []report.DedupeCandidate) (int64, string, string, bool) {
	raw := strings.TrimSpace(os.Getenv(dedupeProfileEnv))
	if raw == "" {
		return 0, "", "", false
	}
	profileID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || profileID <= 0 {
		log.Printf("[dedupe] %s=%q is not a profile id; using the deterministic answer", dedupeProfileEnv, raw)
		return 0, "", "", false
	}
	cfg, ok := d.s.loadProfileConfig(profileID)
	if !ok {
		log.Printf("[dedupe] profile %d is not configured; using the deterministic answer", profileID)
		return 0, "", "", false
	}
	prov, err := cfg.NewProvider()
	if err != nil {
		log.Printf("[dedupe] profile %d provider: %v; using the deterministic answer", profileID, err)
		return 0, "", "", false
	}
	prompt := report.DedupeCandidatesPrompt(in.Name, in.VulnClass, in.Target, in.Evidence, candidates)
	text, err := streamCollectText(ctx, prov, "You judge duplicate vulnerability reports. Answer with JSON only.", prompt, 400)
	if err != nil {
		log.Printf("[dedupe] judge call failed: %v; using the deterministic answer", err)
		return 0, "", "", false
	}
	var answer struct {
		CanonicalID int64  `json:"canonical_id"`
		Reason      string `json:"reason"`
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		log.Printf("[dedupe] judge answered without JSON; using the deterministic answer")
		return 0, "", "", false
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &answer); err != nil {
		log.Printf("[dedupe] judge JSON did not parse: %v; using the deterministic answer", err)
		return 0, "", "", false
	}
	// The model may only name a candidate it was shown: an id from nowhere would
	// link the finding to something it never saw.
	known := false
	for _, c := range candidates {
		if c.ID == answer.CanonicalID {
			known = true
			break
		}
	}
	if answer.CanonicalID != 0 && !known {
		log.Printf("[dedupe] judge named %d, which was not a candidate; using the deterministic answer", answer.CanonicalID)
		return 0, "", "", false
	}
	reason := strings.TrimSpace(answer.Reason)
	if reason == "" {
		reason = "judged on root cause"
	}
	return answer.CanonicalID, reason, cfg.Model, true
}
