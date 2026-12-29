package db

import (
	"context"
	"testing"
)

// The key has to be stable across spellings and specific enough that one
// template firing on two paths is two findings.
func TestToolFindingKey(t *testing.T) {
	base := ToolFindingKey("app.example", "CVE-2021-44228", "https://app.example/login/")
	if base == "" {
		t.Fatal("key is empty")
	}
	if got := ToolFindingKey("HTTPS://App.Example:443/", "cve-2021-44228", "app.example/login"); got != base {
		t.Fatalf("spelling changed the key: %q vs %q", got, base)
	}
	if got := ToolFindingKey("app.example", "CVE-2021-44228", "https://app.example/admin"); got == base {
		t.Fatal("two match locations collapsed into one key")
	}
	// No matched-at: the coarser key is still one key for the same hit.
	coarse := ToolFindingKey("app.example", "CVE-2021-44228", "")
	if coarse == "" || coarse == base {
		t.Fatalf("coarse key wrong: %q", coarse)
	}
	if got := ToolFindingKey("app.example", "CVE-2021-44228", "  "); got != coarse {
		t.Fatalf("whitespace matched-at produced a different key: %q vs %q", got, coarse)
	}
	if ToolFindingKey("", "", "") != "" {
		t.Fatal("an empty hit produced a key")
	}
}

// T014: a re-ingest lands on the same candidate; a different match location does
// not.
func TestAddToolFindingDedupes(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	ctx := context.Background()
	task, err := d.CreateTask("019d tool dedupe", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })

	hit := ToolFinding{
		TaskID: task.ID, VulnClass: "RCE", Name: "Log4Shell", Severity: "critical",
		Summary: "nuclei: CVE-2021-44228 on /login", Evidence: "nuclei result line",
		Host: "app.example", TemplateID: "CVE-2021-44228", MatchedAt: "https://app.example/login",
	}
	first, err := d.AddToolFinding(ctx, hit)
	if err != nil {
		t.Fatal(err)
	}
	// Same hit again, spelled differently: one candidate, the same id.
	hit.MatchedAt = "app.example/login/"
	again, err := d.AddToolFinding(ctx, hit)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("re-ingest created a second candidate: %d then %d", first, again)
	}
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM findings WHERE task_id=$1`, task.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("findings for the run = %d, want 1", count)
	}
	// A second match location on the same host is a second finding.
	hit.MatchedAt = "https://app.example/admin"
	other, err := d.AddToolFinding(ctx, hit)
	if err != nil {
		t.Fatal(err)
	}
	if other == first {
		t.Fatal("a different match location collapsed into the first candidate")
	}
	// It entered the candidate path, not draft, with its tool evidence.
	var state string
	if err := d.QueryRow(`SELECT lifecycle_state FROM findings WHERE id=$1`, first).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != LifecycleCandidate {
		t.Fatalf("tool finding state = %q, want candidate", state)
	}
}
