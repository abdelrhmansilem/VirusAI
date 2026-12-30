package agent

import (
	"sync"
	"testing"
)

// 018 T-031, claim 2 (FR-008: a parent blocks at most once per turn). The
// critic pass attacks it where a check-then-act would fail: several waits for
// the same node racing in one turn must still produce exactly one blocking
// wait and duplicate_wait for the rest.
func TestSingleWaitHoldsUnderConcurrency(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child, err := graphSpawn(t, c, rootID, "concurrent wait job", "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}

	const callers = 5
	var wg sync.WaitGroup
	results := make([]*WaitResult, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = c.WaitForMessage(child.ID, 1)
		}(i)
	}
	close(start)
	wg.Wait()

	blocking, duplicate := 0, 0
	for i, res := range results {
		if errs[i] != nil {
			t.Fatalf("caller %d error: %v", i, errs[i])
		}
		if res == nil {
			t.Fatalf("caller %d got no result", i)
		}
		switch res.Status {
		case "timed_out", "delivered":
			blocking++
		case "duplicate_wait":
			duplicate++
		default:
			t.Fatalf("caller %d unexpected status %q", i, res.Status)
		}
	}
	if blocking != 1 || duplicate != callers-1 {
		t.Fatalf("blocking=%d duplicate=%d want 1 and %d", blocking, duplicate, callers-1)
	}
}
