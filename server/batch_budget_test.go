package server

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/intercept"
)

// 024 T043: the batch stops for one of two reasons, and the test has to show
// which one. A batch that only ever stopped on size would leave the window
// untested; a batch that only ever stopped on time would leave the count untested.

// A target counts once, and the batch stops when the count reaches the limit.
func TestBatchBudgetStopsOnTargetCount(t *testing.T) {
	b := newBatchBudget(2, time.Minute, time.Second, nil)
	ctx := context.Background()

	for _, host := range []string{"a.example", "a.example", "b.example"} {
		if _, cancel, err := b.Admit(ctx, host); err != nil {
			t.Fatalf("admit %s: %v", host, err)
		} else if cancel != nil {
			cancel()
		}
	}
	if got := b.Targets(); got != 2 {
		t.Fatalf("targets = %d, want 2 (a.example twice is one target)", got)
	}

	_, _, err := b.Admit(ctx, "c.example")
	if err == nil {
		t.Fatal("the third distinct target was admitted past a limit of 2")
	}
	var stop *BatchStop
	if !errors.As(err, &stop) || stop.Reason != BatchStoppedOnTargets {
		t.Fatalf("stop = %#v (%v), want the target-count stop", stop, err)
	}
	if !strings.Contains(err.Error(), "distinct targets") {
		t.Fatalf("the refusal does not say it was the count: %q", err)
	}
	// A target already counted does not slip through after the stop either.
	if _, _, err := b.Admit(ctx, "a.example"); err == nil {
		t.Fatal("a known target was admitted after the batch stopped")
	}
}

// The window stops new work and cancels what is running.
func TestBatchBudgetStopsOnWindow(t *testing.T) {
	var cancelled atomic.Bool
	b := newBatchBudget(100, 30*time.Millisecond, time.Second, func(cause error) {
		var stop *BatchStop
		if errors.As(cause, &stop) && stop.Reason == BatchStoppedOnWindow {
			cancelled.Store(true)
		}
	})
	ctx := context.Background()
	if _, cancel, err := b.Admit(ctx, "a.example"); err != nil {
		t.Fatalf("first admit: %v", err)
	} else {
		cancel()
	}
	time.Sleep(50 * time.Millisecond)

	_, _, err := b.Admit(ctx, "b.example")
	if err == nil {
		t.Fatal("a target was admitted after the window closed")
	}
	var stop *BatchStop
	if !errors.As(err, &stop) || stop.Reason != BatchStoppedOnWindow {
		t.Fatalf("stop = %#v (%v), want the window stop", stop, err)
	}
	if !strings.Contains(err.Error(), "window closed") {
		t.Fatalf("the refusal does not say it was the window: %q", err)
	}
	if !cancelled.Load() {
		t.Fatal("the window closed without cancelling the run")
	}
	// The two stops are different events and must not read the same.
	if (&BatchStop{Reason: BatchStoppedOnTargets, Limit: 25}).Error() == err.Error() {
		t.Fatal("the count stop and the window stop have the same message")
	}
}

// The per-target limit is a deadline on the target's context, and a target that
// finishes early gives its slot back rather than holding it for the full 15s.
func TestBatchBudgetPerTargetDeadline(t *testing.T) {
	b := newBatchBudget(10, time.Minute, 40*time.Millisecond, nil)
	ctx := context.Background()

	targetCtx, cancel, err := b.Admit(ctx, "a.example")
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	deadline, ok := targetCtx.Deadline()
	if !ok {
		t.Fatal("the admitted target has no deadline")
	}
	if remaining := time.Until(deadline); remaining > 40*time.Millisecond || remaining <= 0 {
		t.Fatalf("per-target deadline is %s away, want about 40ms", remaining)
	}
	cancel()

	// The same target again is a new piece of work with its own deadline.
	again, cancelAgain, err := b.Admit(ctx, "a.example")
	if err != nil {
		t.Fatalf("second admit: %v", err)
	}
	defer cancelAgain()
	if _, ok := again.Deadline(); !ok {
		t.Fatal("a second piece of work at the same target has no deadline")
	}
}

// The defaults are FR-009's numbers, read from the one place they live.
func TestBatchBudgetDefaults(t *testing.T) {
	b := newBatchBudget(0, 0, 0, nil)
	if b.limit != 25 || b.window != 240*time.Second || b.perTarget != 15*time.Second {
		t.Fatalf("defaults = %d targets, %s window, %s per target; FR-009 says 25, 240s, 15s",
			b.limit, b.window, b.perTarget)
	}
	if intercept.DefaultReconBatchTargets != 25 ||
		intercept.DefaultBatchWindow != 240*time.Second ||
		intercept.DefaultStrictPerTarget != 15*time.Second {
		t.Fatal("the defaults are not the ones in intercept/parallel.go")
	}
}
