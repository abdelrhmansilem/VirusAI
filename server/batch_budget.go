package server

// 024 T043 / FR-009: the recon batch budget.
//
// Three numbers, one place (intercept/parallel.go, next to the parallelism caps):
// at most 25 distinct targets per batch, 15s strict per target, and a 240s window
// for the batch to keep starting work.
//
// The rules that matter, and why each is written the way it is:
//
//   - Counting is from targets the run actually reached, not from a list it
//     declared. A declared target is the thing this engine does not have, and a
//     cap on a declared list measures the declaration.
//   - A target counts once. Fifty requests to one box are one target, and a batch
//     that counted requests would stop at 25 requests rather than 25 hosts.
//   - The window stops new work; it never pulls a request out of the middle of
//     its exchange. When it closes, the run's context is cancelled so nothing is
//     left running, and every later attempt is refused.
//   - The per-target limit is a deadline on that target's context, not a sleep:
//     a target that finishes in two seconds moves on in two seconds.
//
// The two stops are different events and they say so: a batch that hit the size
// and a batch that ran out of time are not the same problem for whoever reads the
// log.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/abdelrhmansilem/virusai/intercept"
)

// Batch stop reasons. They are the answer to "why did this batch stop", and they
// are deliberately different strings.
const (
	BatchStoppedOnTargets = "targets"
	BatchStoppedOnWindow  = "window"
)

// BatchStop is the refusal a batch gives once it has stopped starting work.
type BatchStop struct {
	Reason  string
	Targets int
	Limit   int
	Window  time.Duration
}

func (e *BatchStop) Error() string {
	switch e.Reason {
	case BatchStoppedOnTargets:
		return fmt.Sprintf("recon batch stopped: %d distinct targets reached, the configured limit", e.Limit)
	case BatchStoppedOnWindow:
		return fmt.Sprintf("recon batch stopped: the %s window closed before this target started", e.Window)
	default:
		return "recon batch stopped"
	}
}

// batchBudget is one run's batch rule.
type batchBudget struct {
	limit     int
	window    time.Duration
	perTarget time.Duration
	cancel    context.CancelCauseFunc // cancels the run when the window closes

	mu      sync.Mutex
	started time.Time
	targets map[string]struct{}
	stopped string
}

func newBatchBudget(limit int, window, perTarget time.Duration, cancel context.CancelCauseFunc) *batchBudget {
	if limit < 1 {
		limit = intercept.DefaultReconBatchTargets
	}
	if window <= 0 {
		window = intercept.DefaultBatchWindow
	}
	if perTarget <= 0 {
		perTarget = intercept.DefaultStrictPerTarget
	}
	return &batchBudget{limit: limit, window: window, perTarget: perTarget, cancel: cancel,
		started: time.Now(), targets: map[string]struct{}{}}
}

// Admit decides whether a request to host may start, and with what deadline.
func (b *batchBudget) Admit(ctx context.Context, host string) (context.Context, func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped != "" {
		return nil, nil, b.stopLocked(b.stopped)
	}
	if time.Since(b.started) >= b.window {
		b.stopped = BatchStoppedOnWindow
		if b.cancel != nil {
			// The window is closed: nothing is left running. This is the one place
			// the budget reaches into work already in flight, and it is a cancel of
			// the run, not of an individual exchange.
			b.cancel(&BatchStop{Reason: BatchStoppedOnWindow, Window: b.window})
		}
		return nil, nil, b.stopLocked(BatchStoppedOnWindow)
	}
	if _, seen := b.targets[host]; !seen {
		if len(b.targets) >= b.limit {
			b.stopped = BatchStoppedOnTargets
			return nil, nil, b.stopLocked(BatchStoppedOnTargets)
		}
		b.targets[host] = struct{}{}
	}
	targetCtx, cancel := context.WithTimeout(ctx, b.perTarget)
	return targetCtx, cancel, nil
}

func (b *batchBudget) stopLocked(reason string) error {
	return &BatchStop{Reason: reason, Targets: len(b.targets), Limit: b.limit, Window: b.window}
}

// Stopped reports why the batch stopped, or "" while it is still admitting work.
func (b *batchBudget) Stopped() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stopped
}

// Targets is how many distinct targets the batch has reached so far.
func (b *batchBudget) Targets() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.targets)
}
