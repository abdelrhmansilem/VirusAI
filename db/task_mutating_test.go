package db

import (
	"context"
	"testing"
)

// 024 T051: the opt-in is two halves and neither implies the other.

func TestMutatingProbesRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTaskWithOptions("mutating", "g", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	ctx := context.Background()

	allow, methods, err := d.MutatingProbes(ctx, task.ID)
	if err != nil || allow || len(methods) != 0 {
		t.Fatalf("a new task: allow=%v methods=%v err=%v, want off and empty", allow, methods, err)
	}

	if err := d.SetMutatingProbes(ctx, task.ID, true, []string{" post ", "POST", "delete"}); err != nil {
		t.Fatalf("set: %v", err)
	}
	allow, methods, err = d.MutatingProbes(ctx, task.ID)
	if err != nil || !allow {
		t.Fatalf("read: allow=%v err=%v, want on", allow, err)
	}
	if len(methods) != 2 || methods[0] != "POST" || methods[1] != "DELETE" {
		t.Fatalf("methods = %v, want POST and DELETE once each", methods)
	}

	// The flag on its own names nothing, and that is stored as it is: the gate
	// then allows nothing rather than everything.
	if err := d.SetMutatingProbes(ctx, task.ID, true, nil); err != nil {
		t.Fatalf("set without methods: %v", err)
	}
	allow, methods, err = d.MutatingProbes(ctx, task.ID)
	if err != nil || !allow || len(methods) != 0 {
		t.Fatalf("allow=%v methods=%v err=%v, want on with no methods", allow, methods, err)
	}

	if err := d.SetMutatingProbes(ctx, task.ID, false, nil); err != nil {
		t.Fatalf("turn off: %v", err)
	}
	if allow, _, _ := d.MutatingProbes(ctx, task.ID); allow {
		t.Fatal("the opt-in could not be turned off")
	}
}

// A task the database has no row for has not opted in, which is the default. It
// is not a read failure: the engagements this column did not exist for have no
// row either.
func TestMutatingProbesOfAMissingTaskIsOff(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	allow, methods, err := d.MutatingProbes(context.Background(), 987654321)
	if err != nil {
		t.Fatalf("a missing task must read as not opted in, got %v", err)
	}
	if allow || len(methods) != 0 {
		t.Fatalf("allow=%v methods=%v, want off", allow, methods)
	}
}
