package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// 024 T051b: a staged request waits, is released only by a person, is spent once,
// and expires rather than waiting forever.

func stagedDB(t *testing.T) (*DB, int64) {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTaskWithOptions("staged", "g", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	return d, task.ID
}

func TestStageProbeRoundTripAndReleaseOnce(t *testing.T) {
	d, taskID := stagedDB(t)
	ctx := context.Background()

	id, err := d.StageProbe(ctx, StagedProbe{TaskID: taskID, Method: "post", URL: "https://api.example.com/v1/orders",
		Host: "api.example.com", Port: 443, Tool: "http", Request: []byte(`{"method":"POST"}`), Reason: "opted in"})
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	probes, err := d.ListStagedProbes(ctx, taskID)
	if err != nil || len(probes) != 1 {
		t.Fatalf("list = %v (err %v), want one", probes, err)
	}
	if probes[0].Status != StagedProbeStaged || probes[0].Method != "POST" {
		t.Fatalf("stored probe = %+v", probes[0])
	}
	var stored map[string]any
	if err := json.Unmarshal(probes[0].Request, &stored); err != nil || stored["method"] != "POST" {
		t.Fatalf("the request was not stored as written: %s (err %v)", probes[0].Request, err)
	}

	// Staging the same request again keeps one waiting row.
	again, err := d.StageProbe(ctx, StagedProbe{TaskID: taskID, Method: "POST", URL: "https://api.example.com/v1/orders", Reason: "opted in, again"})
	if err != nil || again != id {
		t.Fatalf("re-stage = %d (%v), want the same row %d", again, err, id)
	}

	// Nothing is spent before a release.
	if spent, err := d.TakeReleasedProbe(ctx, taskID, "POST", "https://api.example.com/v1/orders"); err != nil || spent {
		t.Fatalf("take before release = %v (%v), want false", spent, err)
	}

	if err := d.ReleaseStagedProbe(ctx, id, "abdelrhman"); err != nil {
		t.Fatalf("release: %v", err)
	}
	// A release with no name is not a decision.
	if err := d.ReleaseStagedProbe(ctx, id, "  "); err == nil {
		t.Fatal("a release with no operator name was accepted")
	}
	spent, err := d.TakeReleasedProbe(ctx, taskID, "POST", "https://api.example.com/v1/orders")
	if err != nil || !spent {
		t.Fatalf("take after release = %v (%v), want true", spent, err)
	}
	// Spent once.
	if spent, _ := d.TakeReleasedProbe(ctx, taskID, "POST", "https://api.example.com/v1/orders"); spent {
		t.Fatal("the released probe was spent twice")
	}
	// Releasing a used probe is refused.
	if err := d.ReleaseStagedProbe(ctx, id, "abdelrhman"); !errors.Is(err, ErrProbeNotStaged) {
		t.Fatalf("re-release of a used probe: %v, want ErrProbeNotStaged", err)
	}
}

func TestStagedProbeExpiresInsteadOfWaiting(t *testing.T) {
	d, taskID := stagedDB(t)
	ctx := context.Background()
	id, err := d.StageProbe(ctx, StagedProbe{TaskID: taskID, Method: "POST", URL: "https://api.example.com/x", Reason: "opted in"})
	if err != nil {
		t.Fatal(err)
	}
	// Age it past its expiry on the database clock the check uses.
	if _, err := d.Exec(`UPDATE staged_probes SET expires_at = now() - INTERVAL '1 minute' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	probes, err := d.ListStagedProbes(ctx, taskID)
	if err != nil || len(probes) != 1 {
		t.Fatalf("list = %v (%v)", probes, err)
	}
	if probes[0].Status != StagedProbeExpired {
		t.Fatalf("status = %q, want %q - an expired request must not read as staged", probes[0].Status, StagedProbeExpired)
	}
	// And it cannot be released, nor spent.
	if err := d.ReleaseStagedProbe(ctx, id, "abdelrhman"); !errors.Is(err, ErrProbeNotStaged) {
		t.Fatalf("releasing an expired probe: %v", err)
	}
	if spent, _ := d.TakeReleasedProbe(ctx, taskID, "POST", "https://api.example.com/x"); spent {
		t.Fatal("an expired probe was spent")
	}
}

func TestDiscardStagedProbe(t *testing.T) {
	d, taskID := stagedDB(t)
	ctx := context.Background()
	id, err := d.StageProbe(ctx, StagedProbe{TaskID: taskID, Method: "DELETE", URL: "https://api.example.com/x/1", Reason: "opted in"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DiscardStagedProbe(ctx, id, "abdelrhman"); err != nil {
		t.Fatalf("discard: %v", err)
	}
	probes, _ := d.ListStagedProbes(ctx, taskID)
	if len(probes) != 1 || probes[0].Status != StagedProbeDiscarded {
		t.Fatalf("after discard: %+v", probes)
	}
	if spent, _ := d.TakeReleasedProbe(ctx, taskID, "DELETE", "https://api.example.com/x/1"); spent {
		t.Fatal("a discarded probe was spent")
	}
	_ = time.Now()
}
