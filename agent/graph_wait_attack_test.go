package agent

// Independent critic pass, 018 T-031, claim 2: get two blocking waits out of one
// turn. Adopted as regression tests; the claim under test is FR-008 ("block at
// most once per turn"), not "one of N concurrent waits blocks".

import (
	"context"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Claim 2 attacks: get two blocking waits out of one turn.
// ---------------------------------------------------------------------------

func newChildFor(t *testing.T, c *Coordinator, rootID, task string) *ChildDescriptor {
	t.Helper()
	ch, err := graphSpawn(t, c, rootID, task, "recon", []string{"s"})
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// Attack 2a: two blocking waits inside one turn. The first is satisfied by a
// message that is already queued (delivered, guard cleared); the second then
// blocks for its whole timeout. FR-008 says a turn blocks at most once.
func TestAttackTwoBlockingWaitsInOneTurn(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child := newChildFor(t, c, rootID, "two waits")

	if _, _, err := c.Send(child.ID, rootID, "instruction", "normal", "do the thing", false); err != nil {
		t.Fatal(err)
	}

	release := c.BeginTurn(rootID) // one turn, one node
	defer release()

	start := time.Now()
	r1, err := c.WaitForMessage(rootID, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("wait #1 status=%s after %v", r1.Status, time.Since(start))

	start2 := time.Now()
	r2, err := c.WaitForMessage(rootID, 2)
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start2)
	t.Logf("wait #2 status=%s after %v", r2.Status, elapsed)

	if r2.Status != "duplicate_wait" {
		t.Fatalf("TWO BLOCKING WAITS IN ONE TURN: wait #2 returned %q after blocking %v", r2.Status, elapsed)
	}
}

// Attack 2b: the mirror failure. After one wait times out, the guard is never
// cleared, so a wait in a LATER turn is refused as a duplicate even though the
// turn that blocked has ended.
func TestAttackWaitGuardNotTurnScoped(t *testing.T) {
	c, rootID := graphCoordinator(t)
	_ = newChildFor(t, c, rootID, "turn scoped")

	r1, err := c.WaitForMessage(rootID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r1.Status != "timed_out" {
		t.Fatalf("wait #1 status=%q", r1.Status)
	}
	release := c.BeginTurn(rootID)
	release() // the first turn is over

	r2, err := c.WaitForMessage(rootID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Status == "duplicate_wait" {
		t.Fatalf("FALSE DUPLICATE IN A NEW TURN: the guard survived a timed-out wait and outlived its turn")
	}
	t.Logf("new turn wait status=%s", r2.Status)
}

// Attack 2c: concurrent waves inside one turn. Wave 1 blocks one caller, then a
// delivery clears the guard, then wave 2 blocks another. Two callers block in
// the same turn (sequentially), which the pass's single-wave test cannot see.
func TestAttackTwoWavesOneTurn(t *testing.T) {
	c, rootID := graphCoordinator(t)
	child := newChildFor(t, c, rootID, "two waves")

	release := c.BeginTurn(rootID)
	defer release()

	wave := func(n int, timeout int) []*WaitResult {
		start := make(chan struct{})
		out := make([]*WaitResult, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				out[i], errs[i] = c.WaitForMessage(rootID, timeout)
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range errs {
			if errs[i] != nil {
				t.Fatalf("wave caller %d: %v", i, errs[i])
			}
		}
		return out
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		_, _, _ = c.Send(child.ID, rootID, "instruction", "normal", "wake up", false)
	}()
	w1 := wave(5, 3)
	blocking := 0
	for _, r := range w1 {
		if r.Status == "timed_out" || r.Status == "delivered" {
			blocking++
		}
	}
	t.Logf("wave 1: %d blocking", blocking)

	w2 := wave(5, 1)
	blocking2 := 0
	for _, r := range w2 {
		if r.Status == "timed_out" || r.Status == "delivered" {
			blocking2++
		}
	}
	t.Logf("wave 2: %d blocking", blocking2)

	if blocking+blocking2 > 1 {
		t.Fatalf("TWO BLOCKING WAITS IN ONE TURN: wave1=%d wave2=%d", blocking, blocking2)
	}
}

// Attack 2d: the guard lives in one Coordinator instance. Two coordinators over
// the same task (two server instances, or a coordinator rebuilt after a restart)
// each let one caller block, so the "single wait per node" invariant is
// process-local and not enforced by the database.
func TestAttackTwoCoordinatorsSameNode(t *testing.T) {
	c, rootID := graphCoordinator(t)
	c2 := NewCoordinator(c.DB, c.TaskID)
	c2.SetCancelContext(context.Background())

	var wg sync.WaitGroup
	results := make([]*WaitResult, 2)
	start := make(chan struct{})
	for i, cc := range []*Coordinator{c, c2} {
		wg.Add(1)
		go func(i int, cc *Coordinator) {
			defer wg.Done()
			<-start
			r, err := cc.WaitForMessage(rootID, 1)
			if err != nil {
				t.Errorf("coordinator %d: %v", i, err)
			}
			results[i] = r
		}(i, cc)
	}
	close(start)
	wg.Wait()

	blocking := 0
	for i, r := range results {
		if r == nil {
			continue
		}
		t.Logf("coordinator %d: %s", i, r.Status)
		if r.Status == "timed_out" || r.Status == "delivered" {
			blocking++
		}
	}
	if blocking > 1 {
		t.Fatalf("TWO BLOCKING WAITS FOR ONE NODE: %d coordinators blocked", blocking)
	}
}
