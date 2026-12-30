package db

import (
	"context"
	"testing"
)

// 024 T050: the profile is stored as written, in order, and an empty list turns
// the engagement back into a host-level one.

func TestExactEndpointsRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTaskWithOptions("exact endpoints", "g", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	ctx := context.Background()

	rules, err := d.ExactEndpoints(ctx, task.ID)
	if err != nil || len(rules) != 0 {
		t.Fatalf("a new task has rules %v (err %v), want none: the layer is opt-in", rules, err)
	}

	want := []string{"https://api.example.com/v1/orders?tenant=acme", "https://api.example.com/v1/health"}
	if err := d.SetExactEndpoints(ctx, task.ID, want); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := d.ExactEndpoints(ctx, task.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("rules = %v, want %v in order", got, want)
	}

	// Replacing is a replacement, not an append.
	if err := d.SetExactEndpoints(ctx, task.ID, want[:1]); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if got, _ := d.ExactEndpoints(ctx, task.ID); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("after replace: %v", got)
	}

	// An empty list removes the profile.
	if err := d.SetExactEndpoints(ctx, task.ID, nil); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if got, _ := d.ExactEndpoints(ctx, task.ID); len(got) != 0 {
		t.Fatalf("after clear: %v", got)
	}

	// An empty rule is refused rather than stored and skipped later.
	if err := d.SetExactEndpoints(ctx, task.ID, []string{"  "}); err == nil {
		t.Fatal("an empty rule was stored")
	}
}
