package db

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// FR-010: the production auto-entry helper creates a deterministic finding at
// candidate with found_by='tool' and an evidence artifact, then the finding
// follows the ordinary review path. No bypass flag is involved.
func TestAddToolFindingEntersCandidate(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	ctx := context.Background()
	task, err := d.CreateTask("tool finding", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)

	marker := fmt.Sprintf("__tool_finding_%d__", time.Now().UnixNano())
	id, err := d.AddToolFinding(ctx, ToolFinding{
		TaskID: task.ID, VulnClass: marker, Name: "scanner hit", Severity: SeverityHigh,
		Summary: "deterministic", Evidence: "scanner output", ArtifactRef: "scan/nmap.xml",
	})
	if err != nil {
		t.Fatal(err)
	}
	v, err := d.GetFindingView(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if v.FoundBy != "tool" || v.LifecycleState != LifecycleCandidate || v.EvidenceCount < 1 {
		t.Fatalf("tool finding view = %+v, want found_by=tool/candidate/>=1 artifact", v)
	}

	// Same review path as a human-found finding.
	ok, reason, err := d.WriteReviewAndTransition(ctx, &ReviewWrite{
		FindingID: id, Actor: "critic-actor", Role: "critic", Verdict: "survives",
		KillConditions: `[{"condition":"clean repro fails"}]`,
		Target:         LifecycleCritiqued, Reason: "critique",
	})
	if err != nil || !ok {
		t.Fatalf("peer critique of tool finding: ok=%v reason=%q err=%v", ok, reason, err)
	}
	v, _ = d.GetFindingView(ctx, id)
	if v.LifecycleState != LifecycleCritiqued {
		t.Fatalf("state after critique = %q", v.LifecycleState)
	}
}
