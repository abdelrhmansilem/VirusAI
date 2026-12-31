package server

// 020b T011-T015 / FR-011: the false-positive gate, in front of the finding write.
//
// A finding used to be written and judged afterwards, which meant the database
// held a confirmed vulnerability before anything checked that its evidence proved
// it. The gate moves that decision to the moment before the row exists: the
// evidence is prepared, the quote-binding algorithm that already exists decides,
// and only then is the finding written - with the verdict stored beside it.
//
// Three modes, the same shape as the lessons switch:
//
//	off       write every finding, and record that nobody judged it
//	shadow    write every finding, record what enforce would have said
//	enforce   refuse a finding the gate cannot verify
//
// WHY THE DEFAULT IS SHADOW, NOT OFF (023, decided 2026-12-31)
//
// Off is not neutral: a finding filed while the gate is off carries no verdict at
// all, so a report cannot tell "nobody looked" from "looked and it held" without
// reading the mode that happened to be set that day. Shadow costs one local
// computation per finding, refuses nothing, and writes the verdict beside the
// row - so a beta user gets the measurement without the risk, and turning enforce
// on later is a decision made on data rather than a leap.
//
// Enforce is not the default because it fails closed on evidence that cannot be
// attributed: a run whose traffic was captured before task attribution existed
// would have every finding refused, and a beta that refuses findings out of the
// box reads as broken rather than strict. That is a deliberate order: measure
// first, refuse once the measurement says the evidence is there.
//
// An unreadable value falls back to shadow for the same reason it used to fall
// back to off: a typo in a deployment variable must never start refusing
// findings. The log line still names the typo.
//
// The mode is read per report, so changing it does not need a restart.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/evidence"
)

// findingGateMode reads the mode. Unset means shadow (see the header for why);
// an unreadable value also means shadow, with a log line: a typo in a deployment
// variable must not start refusing findings.
func findingGateMode() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("VIRUSAI_FINDING_GATE"))) {
	case "", "shadow":
		return "shadow"
	case "enforce":
		return "enforce"
	case "off":
		return "off"
	default:
		log.Printf("[finding-gate] unknown mode %q; running shadow", os.Getenv("VIRUSAI_FINDING_GATE"))
		return "shadow"
	}
}

// evidenceAttribution checks that every piece of evidence was captured for the
// finding's own task. An empty status means every row agrees.
//
// Two refusals, named separately because they are different facts:
//
//	traffic_belongs_to_another_task  the exchange names a different task
//	traffic_not_attributed           the exchange names no task at all
//
// The second one is the stricter reading: a row with no attribution is
// engine-global history, so nothing shows it was captured for this task. An
// exchange id that is not in the store at all is left to the body check, which
// fails closed on it.
func (s *Server) evidenceAttribution(taskID int64, prepared []db.PreparedTrafficEvidence) (status, note string) {
	if s.m == nil || s.m.traffic == nil {
		// Without the traffic store nothing can be attributed, so nothing can be
		// vouched for. This is a refusal, not a pass.
		return db.VerificationUnverified, "the traffic store is not reachable, so no evidence could be attributed (traffic_attribution_unavailable)"
	}
	seen := make(map[string]bool, len(prepared))
	for _, p := range prepared {
		id := p.Ref.TrafficID
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		var owner sql.NullInt64
		err := s.m.traffic.DB().QueryRow(`SELECT task_id FROM exchanges WHERE id=?`, id).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) {
			// The row is gone or was never there: its attribution is unknown, which
			// is not the same fact as "attributed to no task" and not a pass either.
			return db.VerificationUnverified, "traffic " + id + " is not in the traffic store, so its attribution is unknown (traffic_not_attributed)"
		}
		if err != nil {
			return db.VerificationUnverified, "the attribution of traffic " + id + " could not be checked: " + err.Error() + " (traffic_attribution_unavailable)"
		}
		if !owner.Valid {
			return db.VerificationUnverified, "traffic " + id + " carries no task attribution (traffic_not_attributed)"
		}
		if owner.Int64 != taskID {
			return db.VerificationUnverified, fmt.Sprintf("traffic %s was captured for task %d, not for this task (traffic_belongs_to_another_task)", id, owner.Int64)
		}
	}
	return "", ""
}

// findingGate is the evidence.Gate implementation the store calls before writing.
type findingGate struct {
	s    *Server
	mode string
}

// Verdict judges one finding. It never returns an error for a verdict the gate
// reached: an unverifiable finding is a decision, not a failure. An error means
// the gate could not decide (the store was unreadable), and the store treats that
// as a refusal so a broken gate cannot quietly pass everything.
func (g findingGate) Verdict(ctx context.Context, prepared []db.PreparedTrafficEvidence, in db.RecordFindingInput) (evidence.Verdict, error) {
	bindings := make([]db.FindingTrafficBinding, 0, len(prepared))
	for _, p := range prepared {
		bindings = append(bindings, db.FindingTrafficBinding{Role: p.Ref.Role, Note: p.Ref.Note, Snapshot: p.Snapshot})
	}
	status, note := g.s.assessVerificationFromBindings(ctx, bindings, in.PoELevel, in.EvidenceQuotes)
	// T025 critic gate: a quote in a real body is not proof that the body belongs
	// to this finding. Attribution is checked before the verdict is accepted, so
	// evidence captured for another task cannot verify this one even when the
	// quote is genuinely in it.
	if st, why := g.s.evidenceAttribution(in.TaskID, prepared); st != "" {
		status, note = st, why
	}
	if status == db.VerificationVerified {
		return evidence.Verdict{Status: status, Note: note}, nil
	}
	if g.mode == "enforce" {
		return evidence.Verdict{
			Status: status,
			Note:   note,
			Refuse: "the finding was not filed: the false-positive gate could not verify it (" + status + ": " + note + "). Bind the traffic that proves it, declare poe_level 3 or 4, and pass exact quotes copied from that response body - or record it as an inferred fact instead.",
		}, nil
	}
	// Shadow: the finding is written and the verdict says what enforce would have
	// done, so the difference can be measured before anyone is refused.
	return evidence.Verdict{Status: status, Note: note + " (shadow mode: enforce would have refused this finding)"}, nil
}
