package db

import (
	"context"
	"strings"
	"testing"
)

// T012: a refused chain step is recorded where an operator can find it, and the
// recording never blocks the refusal itself.
func TestRecordHuntViolation(t *testing.T) {
	d, _ := openBackfillTestDB(t)
	ctx := context.Background()
	id := seedHuntingTask(t, d)
	if err := d.RecordHuntViolation(ctx, HuntViolation{
		TaskID: id, AgentID: "hunter-a", Role: "recon", Tool: "report_finding",
		Stage: "reporting", Reason: `role "recon" cannot act at the reporting stage: it needs the "report" capability`,
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := d.ListHuntViolations(ctx, id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("violations=%d want 1", len(rows))
	}
	v := rows[0]
	if v.AgentID != "hunter-a" || v.Role != "recon" || v.Tool != "report_finding" || v.Stage != "reporting" {
		t.Fatalf("violation row wrong: %+v", v)
	}
	if !strings.Contains(v.Reason, "report") || v.CreatedAt.IsZero() {
		t.Fatalf("violation lost its reason or time: %+v", v)
	}
	// Another run's violations are not visible.
	otherID := seedHuntingTask(t, d)
	if rows, err := d.ListHuntViolations(ctx, otherID, 10); err != nil || len(rows) != 0 {
		t.Fatalf("other run saw %d violations (%v)", len(rows), err)
	}
}
