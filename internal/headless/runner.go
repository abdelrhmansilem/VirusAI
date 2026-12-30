package headless

// The runner owns a headless run's lifecycle and nothing else (specs/022-headless-ci
// T003). It starts the task through the engine entry point the desktop app uses and
// waits for that task to reach a terminal state. It deliberately contains no hunt
// loop: FR-006 makes a second one a defect, and the only way to keep that promise is
// for the headless path to have no loop to run.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/server"
)

// Launcher starts one task's engine. In a real run this is
// (*server.Server).StartTaskRun - the same entry point the desktop app drives.
type Launcher func(t *server.Task)

// StatusFunc reads a task's persisted lifecycle status. The runner reads the
// status rather than the task handle because the handle's fields are guarded for
// concurrent readers and the persisted row is the one the desktop app shows.
type StatusFunc func(taskID string) (string, error)

// defaultPoll is how often the lifecycle is read while the run is in flight. The
// run is minutes to hours long, so a second of latency costs nothing and a
// tighter interval would only add queries.
const defaultPoll = 2 * time.Second

// Runner drives one headless run.
type Runner struct {
	Launch Launcher
	Status StatusFunc
	Poll   time.Duration // zero = defaultPoll
}

// Result is how a run ended, before the exit-code mapping of T007.
type Result struct {
	// Status is the terminal lifecycle status: "done", "failed" or "timeout".
	// It is empty when the run never started.
	Status string
	// TimedOut reports that the run's own deadline passed before the task
	// finished. The engine keeps its own task timeout as well; this is the outer
	// bound a pipeline sets, and hitting it means the run's result is incomplete.
	TimedOut bool
}

// Run starts the task and waits for it to finish or for ctx to end.
//
// A status read that fails is returned as an error rather than treated as "not
// finished": a run whose outcome cannot be read is not a clean run, and
// reporting one would be the false green this phase exists to prevent.
func (r Runner) Run(ctx context.Context, t *server.Task) (Result, error) {
	if t == nil {
		return Result{}, errors.New("headless: no task to run")
	}
	if r.Launch == nil {
		return Result{}, errors.New("headless: no engine launcher configured")
	}
	if r.Status == nil {
		return Result{}, errors.New("headless: no status reader configured")
	}
	if err := ctx.Err(); err != nil {
		return Result{TimedOut: true}, nil
	}
	poll := r.Poll
	if poll <= 0 {
		poll = defaultPoll
	}

	r.Launch(t)

	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	last := ""
	for {
		status, err := r.Status(t.ID)
		if err != nil {
			return Result{Status: last}, fmt.Errorf("headless: read task %s status: %w", t.ID, err)
		}
		last = status
		if db.IsTerminal(status) {
			return Result{Status: status}, nil
		}
		select {
		case <-ctx.Done():
			// The deadline is an outcome, not an error: the run happened, it just
			// did not finish, and the caller has to say so rather than fail blind.
			return Result{Status: last, TimedOut: true}, nil
		case <-ticker.C:
		}
	}
}
