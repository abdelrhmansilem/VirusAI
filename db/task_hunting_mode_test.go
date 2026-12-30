package db

import (
	"context"
	"testing"
)

// 024 T052: the mode is a flag on the engagement, default live, and the cached
// evidence count is what a misconfig-mode run is allowed to read.

func TestHuntingModeRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTaskWithOptions("hunting mode", "g", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	ctx := context.Background()

	if mode, err := d.HuntingMode(ctx, task.ID); err != nil || mode != HuntingLive {
		t.Fatalf("new task mode = %q (%v), want live", mode, err)
	}
	if err := d.SetHuntingMode(ctx, task.ID, "misconfig_cached"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if mode, err := d.HuntingMode(ctx, task.ID); err != nil || mode != HuntingMisconfigCached {
		t.Fatalf("after set: mode = %q (%v)", mode, err)
	}
	if err := d.SetHuntingMode(ctx, task.ID, "something_else"); err == nil {
		t.Fatal("an unknown mode was accepted")
	}
	if err := d.SetHuntingMode(ctx, task.ID, "live"); err != nil {
		t.Fatalf("back to live: %v", err)
	}

	// A task with nothing captured reports zero cached evidence.
	if n, err := d.CachedEvidenceCount(ctx, task.ID); err != nil || n != 0 {
		t.Fatalf("cached evidence = %d (%v), want 0", n, err)
	}
}

// A task the database has no row for is the default mode, not a failure: the
// engagements this column did not exist for are exactly the ones with no value.
func TestHuntingModeOfAMissingTaskIsLive(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	mode, err := d.HuntingMode(context.Background(), 987654321)
	if err != nil {
		t.Fatalf("a missing task must read as live, got %v", err)
	}
	if mode != HuntingLive {
		t.Fatalf("mode = %q, want %q", mode, HuntingLive)
	}
}
