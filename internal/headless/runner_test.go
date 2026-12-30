package headless

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/server"
)

// fakeStatus hands out the statuses in order and then keeps repeating the last
// one, which is what a real run does once it settles.
type fakeStatus struct {
	seen []string
	i    int
	err  error
}

func (f *fakeStatus) status(string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if len(f.seen) == 0 {
		return "", nil
	}
	s := f.seen[f.i]
	if f.i < len(f.seen)-1 {
		f.i++
	}
	return s, nil
}

// TestRunnerWaitsForTerminal covers the ordinary run: the task starts once, the
// runner polls until the persisted status is terminal, and it reports that
// status rather than a guess.
func TestRunnerWaitsForTerminal(t *testing.T) {
	cases := []struct {
		name     string
		statuses []string
		want     string
	}{
		{"done", []string{"", "running", "done"}, "done"},
		{"failed", []string{"", "failed"}, "failed"},
		{"timeout", []string{"", "timeout"}, "timeout"},
		{"already terminal", []string{"done"}, "done"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			launches := 0
			st := &fakeStatus{seen: tc.statuses}
			r := Runner{
				Launch: func(*server.Task) { launches++ },
				Status: st.status,
				Poll:   time.Millisecond,
			}
			res, err := r.Run(context.Background(), &server.Task{ID: "42"})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.Status != tc.want {
				t.Fatalf("status = %q, want %q", res.Status, tc.want)
			}
			if res.TimedOut {
				t.Fatal("a finished run reported a timeout")
			}
			if launches != 1 {
				t.Fatalf("launched %d times, want 1", launches)
			}
		})
	}
}

// TestRunnerStopsAtDeadline covers the pipeline's own bound: when the run does
// not finish in time the runner stops waiting and says so, instead of hanging
// until the job's outer timeout kills it with no result at all.
func TestRunnerStopsAtDeadline(t *testing.T) {
	r := Runner{
		Launch: func(*server.Task) {},
		Status: (&fakeStatus{seen: []string{""}}).status,
		Poll:   time.Millisecond,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	res, err := r.Run(ctx, &server.Task{ID: "42"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.TimedOut {
		t.Fatalf("result %+v does not report the deadline", res)
	}
	if res.Status != "" {
		t.Fatalf("status = %q, want empty for a task that never settled", res.Status)
	}
}

// TestRunnerReportsStatusReadError covers the case that must never become a
// green run: the outcome cannot be read, so there is no outcome to report.
func TestRunnerReportsStatusReadError(t *testing.T) {
	boom := errors.New("database is gone")
	r := Runner{
		Launch: func(*server.Task) {},
		Status: (&fakeStatus{err: boom}).status,
		Poll:   time.Millisecond,
	}
	if _, err := r.Run(context.Background(), &server.Task{ID: "42"}); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
}

// TestRunnerRefusesIncompleteSetup covers the wiring mistakes: no task, no
// launcher and no status reader are errors, not silent no-ops.
func TestRunnerRefusesIncompleteSetup(t *testing.T) {
	st := (&fakeStatus{seen: []string{"done"}}).status
	launch := func(*server.Task) {}

	cases := []struct {
		name   string
		runner Runner
		task   *server.Task
	}{
		{"no task", Runner{Launch: launch, Status: st}, nil},
		{"no launcher", Runner{Status: st}, &server.Task{ID: "1"}},
		{"no status reader", Runner{Launch: launch}, &server.Task{ID: "1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.runner.Run(context.Background(), tc.task); err == nil {
				t.Fatal("Run accepted an incomplete runner")
			}
		})
	}
}
