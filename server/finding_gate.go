package server

// 020b T011-T015 / FR-011: the false-positive gate, in front of the finding write.
//
// A finding used to be written and judged afterwards, which meant the database
// held a confirmed vulnerability before anything checked that its evidence proved
// it. The gate moves that decision to the moment before the row exists: the
// evidence is prepared, the quote-binding algorithm that already exists decides,
// and only then is the finding written - with the verdict stored beside it.
//
// Three modes, the same shape as the lessons switch, default off:
//
//	off       write every finding, no verdict (the old behaviour)
//	shadow    write every finding, record what the gate would have said
//	enforce   refuse a finding the gate cannot verify
//
// The mode is read per report, so changing it does not need a restart.

import (
	"context"
	"log"
	"os"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/evidence"
)

// findingGateMode reads the mode. An unreadable value is off, with a log line: a
// typo in a deployment variable must not start refusing findings.
func findingGateMode() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("VIRUSAI_FINDING_GATE"))) {
	case "shadow":
		return "shadow"
	case "enforce":
		return "enforce"
	case "", "off":
		return "off"
	default:
		log.Printf("[finding-gate] unknown mode %q; running off", os.Getenv("VIRUSAI_FINDING_GATE"))
		return "off"
	}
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
