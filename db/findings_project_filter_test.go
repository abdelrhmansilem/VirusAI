package db

import (
	"testing"
)

// TestFindingsProjectFilter is the 015 FR-005 db-level proof: ?project= narrows
// findings through the tasks join, an unknown project yields zero rows, and
// absent means global.
func TestFindingsProjectFilter(t *testing.T) {
	d := openTestPG(t)
	pa := newTestProject(t, d, "pf-a")
	pb := newTestProject(t, d, "pf-b")

	ta, err := d.CreateTask("pf-task-a", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	tb, err := d.CreateTask("pf-task-b", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE tasks SET project_id=$1 WHERE id=$2`, pa.ID, ta.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE tasks SET project_id=$1 WHERE id=$2`, pb.ID, tb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO findings (task_id, vulnclass, name, severity, summary, evidence) VALUES ($1,'sqli','A-sqli','high','s','e'), ($1,'xss','A-xss','low','s','e')`, ta.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO findings (task_id, vulnclass, name, severity, summary, evidence) VALUES ($1,'rce','B-rce','critical','s','e')`, tb.ID); err != nil {
		t.Fatal(err)
	}

	// The shared dev database retains rows from other tests, so the global
	// count is asserted relatively (subset semantics); the scoped counts are
	// exact because only this test binds findings to its own projects.
	count := func(project int64) int {
		t.Helper()
		_, total, err := d.ListFindingsPage(FindingFilter{ProjectID: project}, 1, 200)
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if got := count(0); got < 3 {
		t.Fatalf("global total=%d, want >= 3", got)
	}
	if got := count(pa.ID); got != 2 {
		t.Fatalf("project A total=%d, want 2", got)
	}
	if got := count(pb.ID); got != 1 {
		t.Fatalf("project B total=%d, want 1", got)
	}
	// Unknown project: empty result, not an error.
	if got := count(999999999); got != 0 {
		t.Fatalf("unknown project total=%d, want 0", got)
	}

	fs, _, err := d.ListFindingsPage(FindingFilter{ProjectID: pa.ID, Sort: "severity"}, 1, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].Severity != "high" {
		t.Fatalf("project A sorted=%+v", fs)
	}
}
