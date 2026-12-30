package db

import (
	"context"
	"errors"
	"testing"
	"time"
)

// 024 T040: the claim is one row and one statement. These tests are about the
// two things a claim has to get right: a live lease stops a second claim, and an
// expired one does not stop anything, but the fence goes up so the worker that
// let it expire is detectable.

func leaseDB(t *testing.T) (*DB, int64) {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTaskWithOptions("lease claim", "g", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	return d, task.ID
}

// PG: a live lease stops the second claim, and the refusal names the holder.
func TestClaimTaskRefusesWhileLeaseIsLive(t *testing.T) {
	d, taskID := leaseDB(t)
	ctx := context.Background()

	first, err := d.ClaimTask(ctx, taskID, "worker-a", time.Minute)
	if err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if first.Fence != 1 || first.Owner != "worker-a" {
		t.Fatalf("first claim = owner %q fence %d, want worker-a fence 1", first.Owner, first.Fence)
	}

	second, err := d.ClaimTask(ctx, taskID, "worker-b", time.Minute)
	if !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("second claim: err = %v, want ErrLeaseHeld", err)
	}
	if second != nil {
		t.Fatalf("second claim returned a lease: %+v", second)
	}
	var held *LeaseHeldError
	if !errors.As(err, &held) || held.Owner != "worker-a" {
		t.Fatalf("refusal does not name the holder: %v", err)
	}

	live, err := d.LiveLease(ctx, taskID)
	if err != nil || live == nil {
		t.Fatalf("live lease: %v %v", live, err)
	}
	if live.Owner != "worker-a" || live.Fence != 1 {
		t.Fatalf("live lease moved to owner %q fence %d", live.Owner, live.Fence)
	}
}

// PG: an expired lease is taken over by the next claim, and the fence goes up so
// the previous holder can be told its claim is gone.
func TestClaimTaskTakesOverExpiredLease(t *testing.T) {
	d, taskID := leaseDB(t)
	ctx := context.Background()

	first, err := d.ClaimTask(ctx, taskID, "worker-a", time.Millisecond)
	if err != nil {
		t.Fatalf("first claim: %v", err)
	}
	time.Sleep(30 * time.Millisecond)

	live, err := d.LiveLease(ctx, taskID)
	if err != nil {
		t.Fatalf("live lease: %v", err)
	}
	if live != nil {
		t.Fatalf("an expired lease still reads as live: %+v", live)
	}

	second, err := d.ClaimTask(ctx, taskID, "worker-b", time.Minute)
	if err != nil {
		t.Fatalf("claim over an expired lease: %v", err)
	}
	if second.Owner != "worker-b" || second.Fence != first.Fence+1 {
		t.Fatalf("takeover = owner %q fence %d, want worker-b fence %d", second.Owner, second.Fence, first.Fence+1)
	}
	if second.ID != first.ID {
		t.Fatalf("takeover made a new row (%d -> %d); the lease row carries the history", first.ID, second.ID)
	}
}

// PG: releasing frees the task for the next claim, and a release from the old
// fence is refused rather than silently freeing the new holder's claim.
func TestReleaseLeaseFreesTheTask(t *testing.T) {
	d, taskID := leaseDB(t)
	ctx := context.Background()

	first, err := d.ClaimTask(ctx, taskID, "worker-a", time.Minute)
	if err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if err := d.ReleaseLease(ctx, taskID, "worker-a", first.Fence); err != nil {
		t.Fatalf("release: %v", err)
	}
	live, err := d.LiveLease(ctx, taskID)
	if err != nil || live != nil {
		t.Fatalf("after release the lease is still live: %+v %v", live, err)
	}

	second, err := d.ClaimTask(ctx, taskID, "worker-b", time.Minute)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	if second.Owner != "worker-b" || second.Fence != first.Fence+1 {
		t.Fatalf("post-release claim = owner %q fence %d", second.Owner, second.Fence)
	}

	// The old holder's release names a fence that is no longer live.
	if err := d.ReleaseLease(ctx, taskID, "worker-a", first.Fence); !errors.Is(err, ErrLeaseStale) {
		t.Fatalf("stale release: err = %v, want ErrLeaseStale", err)
	}
	// And the wrong owner cannot release someone else's claim.
	if err := d.ReleaseLease(ctx, taskID, "worker-a", second.Fence); !errors.Is(err, ErrLeaseStale) {
		t.Fatalf("wrong-owner release: err = %v, want ErrLeaseStale", err)
	}
	live, err = d.LiveLease(ctx, taskID)
	if err != nil || live == nil || live.Owner != "worker-b" {
		t.Fatalf("a refused release disturbed the live lease: %+v %v", live, err)
	}
}

// PG: a claim that cannot be fenced is refused before it touches the table.
func TestClaimTaskRejectsUnfenceableClaims(t *testing.T) {
	d, taskID := leaseDB(t)
	ctx := context.Background()

	if _, err := d.ClaimTask(ctx, taskID, "  ", time.Minute); err == nil {
		t.Fatal("a claim with no owner was accepted")
	}
	if _, err := d.ClaimTask(ctx, taskID, "worker-a", 0); err == nil {
		t.Fatal("a claim with no ttl was accepted")
	}
	if _, err := d.ClaimTask(ctx, 0, "worker-a", time.Minute); err == nil {
		t.Fatal("a claim with no task was accepted")
	}
	live, err := d.LiveLease(ctx, taskID)
	if err != nil || live != nil {
		t.Fatalf("a refused claim left a lease behind: %+v %v", live, err)
	}
}
