package db

import (
	"context"
	"testing"
	"time"
)

// 024 T041: a fence that died refuses the work, and the task goes back in the
// queue - but only when the dead fence is the newest one on the row. A worker
// that was overtaken must not drag the task out from under the worker that
// overtook it.

func fenceDB(t *testing.T) (*DB, int64) {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	task, err := d.CreateTaskWithOptions("fence", "g", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupErr(t, "task", d.DeleteTask(task.ID)) })
	return d, task.ID
}

func taskQueued(t *testing.T, d *DB, taskID int64) (queued bool, status string) {
	t.Helper()
	if err := d.QueryRow(`SELECT queued, COALESCE(status, '') FROM tasks WHERE id=$1`, taskID).Scan(&queued, &status); err != nil {
		t.Fatalf("read task %d: %v", taskID, err)
	}
	return queued, status
}

// PG: a live fence passes the check, and nothing is requeued.
func TestFenceLiveOnALiveLease(t *testing.T) {
	d, taskID := fenceDB(t)
	ctx := context.Background()
	lease, err := d.ClaimTask(ctx, taskID, "worker-a", time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	live, err := d.FenceLive(ctx, taskID, lease.Fence)
	if err != nil || !live {
		t.Fatalf("FenceLive = %v %v, want true", live, err)
	}
	requeued, err := d.RequeueDeadFence(ctx, taskID, lease.Fence, "nothing died")
	if err != nil {
		t.Fatalf("requeue: %v", err)
	}
	if requeued {
		t.Fatal("a live fence requeued its own task")
	}
	live, err = d.FenceLive(ctx, taskID, lease.Fence)
	if err != nil || !live {
		t.Fatalf("a refused requeue disturbed the lease: %v %v", live, err)
	}
}

// PG: an expired fence is dead, the submission is refused by FenceLive, and the
// requeue puts the task back in the queue with the reason recorded on the lease.
func TestRequeueDeadFenceRequeuesTheTask(t *testing.T) {
	d, taskID := fenceDB(t)
	ctx := context.Background()
	lease, err := d.ClaimTask(ctx, taskID, "worker-a", time.Millisecond)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if err := d.SetStatus(taskID, "running"); err != nil {
		t.Fatalf("running: %v", err)
	}
	time.Sleep(30 * time.Millisecond)

	live, err := d.FenceLive(ctx, taskID, lease.Fence)
	if err != nil || live {
		t.Fatalf("FenceLive on an expired lease = %v %v, want false", live, err)
	}
	requeued, err := d.RequeueDeadFence(ctx, taskID, lease.Fence, "worker stopped answering")
	if err != nil || !requeued {
		t.Fatalf("requeue = %v %v, want true", requeued, err)
	}
	queued, status := taskQueued(t, d, taskID)
	if !queued || status != "created" {
		t.Fatalf("task after requeue: queued=%v status=%q, want queued created", queued, status)
	}
	var reason string
	var requeuedAt *time.Time
	if err := d.QueryRow(`SELECT requeue_reason, requeued_at FROM leases WHERE task_id=$1`, taskID).Scan(&reason, &requeuedAt); err != nil {
		t.Fatalf("read lease: %v", err)
	}
	if reason != "worker stopped answering" || requeuedAt == nil {
		t.Fatalf("lease records reason=%q requeuedAt=%v", reason, requeuedAt)
	}
	// The next claim takes the task with a higher fence.
	next, err := d.ClaimTask(ctx, taskID, "worker-b", time.Minute)
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if next.Fence != lease.Fence+1 {
		t.Fatalf("fence after requeue = %d, want %d", next.Fence, lease.Fence+1)
	}
}

// PG: a worker that was overtaken is refused, and its dead fence does not pull
// the task away from the worker that holds it now.
func TestRequeueDeadFenceLeavesAnOvertakenTaskAlone(t *testing.T) {
	d, taskID := fenceDB(t)
	ctx := context.Background()
	old, err := d.ClaimTask(ctx, taskID, "worker-a", time.Millisecond)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	held, err := d.ClaimTask(ctx, taskID, "worker-b", time.Minute)
	if err != nil {
		t.Fatalf("takeover: %v", err)
	}

	live, err := d.FenceLive(ctx, taskID, old.Fence)
	if err != nil || live {
		t.Fatalf("the overtaken fence still reads live: %v %v", live, err)
	}
	requeued, err := d.RequeueDeadFence(ctx, taskID, old.Fence, "late submission")
	if err != nil {
		t.Fatalf("requeue: %v", err)
	}
	if requeued {
		t.Fatal("an overtaken worker requeued a task somebody else holds")
	}
	current, err := d.LiveLease(ctx, taskID)
	if err != nil || current == nil || current.Owner != "worker-b" || current.Fence != held.Fence {
		t.Fatalf("the live lease moved: %+v %v", current, err)
	}
}

// PG: a task that already ended is not requeued, though the dead lease is closed.
func TestRequeueDeadFenceDoesNotReviveAFinishedTask(t *testing.T) {
	d, taskID := fenceDB(t)
	ctx := context.Background()
	lease, err := d.ClaimTask(ctx, taskID, "worker-a", time.Millisecond)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if err := d.SetStatus(taskID, "done"); err != nil {
		t.Fatalf("done: %v", err)
	}
	time.Sleep(30 * time.Millisecond)

	requeued, err := d.RequeueDeadFence(ctx, taskID, lease.Fence, "late submission")
	if err != nil {
		t.Fatalf("requeue: %v", err)
	}
	if requeued {
		t.Fatal("a finished task was put back in the queue")
	}
	queued, status := taskQueued(t, d, taskID)
	if queued || status != "done" {
		t.Fatalf("finished task moved: queued=%v status=%q", queued, status)
	}
}
