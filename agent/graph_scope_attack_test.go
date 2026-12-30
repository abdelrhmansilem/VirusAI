package agent

// Independent critic pass over 018 T-031. These tests are written to ATTACK the
// two claims; each one asserts the claim (so a failure means the claim broke).
// They are not part of the repository under review.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func setScope(t *testing.T, c *Coordinator, nodeID, scope string) {
	t.Helper()
	if _, err := c.DB.Exec(`UPDATE agent_nodes SET scope=$2 WHERE id=$1`, nodeID, scope); err != nil {
		t.Fatal(err)
	}
}

// spawnRaw spawns a child with an explicit raw scope and returns (child, err).
func spawnRaw(t *testing.T, c *Coordinator, parentID, task, scope string) (*ChildDescriptor, error) {
	t.Helper()
	return c.Spawn(context.Background(), SpawnInput{
		ParentID: parentID, Name: "attack-" + task, Task: task, Role: "reporter",
		Skills: []string{"s"}, Scope: json.RawMessage(scope),
	})
}

func isScopeRefusal(err error) bool {
	if err == nil {
		return false
	}
	ref, ok := err.(*ErrRefusal)
	return ok && ref.Reason == "scope_widening"
}

// ---------------------------------------------------------------------------
// Claim 1 attacks: get a wider scope admitted.
// ---------------------------------------------------------------------------

// Attack 1a: launder a widening through an intermediate node whose scope is the
// documented "inherit" shape {}. The root is narrow; the intermediate node
// inherits it (admitted, correctly); the grandchild then asks for a sibling
// domain. FR-004 says the grandchild's scope must be a subset of its parent's,
// and its parent's scope is example.com. If this is admitted, the check is
// bypassable in two hops.
func TestAttackScopeLaunderViaEmptyObjectIntermediate(t *testing.T) {
	c, rootID := graphCoordinator(t)
	setScope(t, c, rootID, `[{"kind":"root_domain","value":"example.com"}]`)

	mid, err := spawnRaw(t, c, rootID, "launder mid", `{}`)
	if err != nil {
		t.Fatalf("intermediate with {} should inherit and be admitted: %v", err)
	}
	stored, _ := c.DB.GetAgentNode(mid.ID)
	t.Logf("intermediate node scope stored as %s", string(stored.Scope))

	_, err = spawnRaw(t, c, mid.ID, "launder grandchild", `[{"kind":"root_domain","value":"other.net"}]`)
	if err == nil {
		t.Fatalf("WIDENING ADMITTED: grandchild of a {} node got root_domain other.net although the root scope is example.com only")
	}
	if !isScopeRefusal(err) {
		t.Fatalf("refused but not as scope_widening: %v", err)
	}
}

// Attack 1b: same laundering through an explicit empty array [] — which reads as
// "no assets at all", the narrowest possible scope.
func TestAttackScopeLaunderViaEmptyArrayIntermediate(t *testing.T) {
	c, rootID := graphCoordinator(t)
	setScope(t, c, rootID, `[{"kind":"root_domain","value":"example.com"}]`)

	mid, err := spawnRaw(t, c, rootID, "launder mid arr", `[]`)
	if err != nil {
		t.Fatalf("intermediate with [] should be admitted (narrower than parent): %v", err)
	}
	stored, _ := c.DB.GetAgentNode(mid.ID)
	t.Logf("intermediate node scope stored as %s", string(stored.Scope))

	_, err = spawnRaw(t, c, mid.ID, "launder grandchild arr", `[{"kind":"root_domain","value":"other.net"}]`)
	if err == nil {
		t.Fatalf("WIDENING ADMITTED: grandchild of an explicitly empty-scope node got root_domain other.net")
	}
}

// Attack 1c: the pass claims a wildcard is "never silently admitted". The case it
// tested used kind "host"; the same value with kind "subdomain" is the natural
// spelling for a domain wildcard.
func TestAttackScopeWildcardAsSubdomain(t *testing.T) {
	c, rootID := graphCoordinator(t)
	setScope(t, c, rootID, `[{"kind":"root_domain","value":"example.com"}]`)

	for _, v := range []string{"*.example.com", "*", "*."} {
		_, err := spawnRaw(t, c, rootID, "wildcard "+v,
			fmt.Sprintf(`[{"kind":"subdomain","value":%q}]`, v))
		if err == nil {
			t.Errorf("wildcard value %q admitted as a subdomain row", v)
		} else {
			t.Logf("wildcard value %q refused: %v", v, err)
		}
	}
}

// Attack 1d: a legitimate narrowing the pass did not try — a narrower CIDR that
// really is contained in the parent network.
func TestAttackScopeLegitNarrowCidr(t *testing.T) {
	c, rootID := graphCoordinator(t)
	setScope(t, c, rootID, `[{"kind":"cidr","value":"10.0.0.0/8"}]`)

	for _, v := range []string{"10.1.2.0/24", "10.0.0.0/16", "10.1.2.3/32"} {
		_, err := spawnRaw(t, c, rootID, "narrow cidr "+v,
			fmt.Sprintf(`[{"kind":"cidr","value":%q}]`, v))
		if err != nil {
			t.Errorf("legitimate narrower CIDR %q refused: %v", v, err)
		}
	}
}

// Attack 1e: is the parent bound to the coordinator's task? A coordinator for
// task A spawning under a node of task B checks the scope against the foreign
// parent, so task A's own (narrow) root scope is not the thing being enforced.
func TestAttackScopeCrossTaskParent(t *testing.T) {
	d := testDB(t)
	cA, rootA := graphCoordinator(t)
	setScope(t, cA, rootA, `[{"kind":"root_domain","value":"task-a.example"}]`)

	taskB, err := d.CreateTask("attack task B", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, taskB.ID) })
	rootB := &db.AgentNode{
		ID: newAgentID(), TaskID: taskB.ID, Name: "rootB", RoleKey: "manager",
		Status: AgentStatusRunning, Task: "root b job",
		Scope: json.RawMessage(`[{"kind":"root_domain","value":"wide.example"}]`),
	}
	rootB.RoleSnapshot, _ = roleSnapshotFor("manager")
	if err := d.InsertNode(rootB); err != nil {
		t.Fatal(err)
	}

	child, err := spawnRaw(t, cA, rootB.ID, "cross task child", `[{"kind":"root_domain","value":"wide.example"}]`)
	if err == nil {
		stored, _ := d.GetAgentNode(child.ID)
		t.Fatalf("CROSS-TASK PARENT ADMITTED: task %d got a node parented to a node of task %d, scope %s (task A's own root scope is task-a.example)",
			stored.TaskID, taskB.ID, string(stored.Scope))
	}
	t.Logf("cross-task parent refused: %v", err)
}

// Attack 1f: direct probes of the shape handling, no DB needed.
func TestAttackScopeShapes(t *testing.T) {
	parent := json.RawMessage(`[{"kind":"root_domain","value":"example.com"}]`)
	cases := []struct {
		name  string
		child string
		allow bool
	}{
		{"inherit object", `{}`, true},
		{"empty array", `[]`, true},
		{"null", `null`, true},
		{"array of null", `[null]`, false},
		{"empty string value", `[{"kind":"subdomain","value":""}]`, false},
		{"dot only", `[{"kind":"subdomain","value":"."}]`, false},
		{"path traversal suffix", `[{"kind":"subdomain","value":"evil.net/../app.example.com"}]`, true},
		{"embedded newline", `[{"kind":"subdomain","value":"app.example.com\n.evil.net"}]`, false},
	}
	for _, tc := range cases {
		err := scopeIsSubset(json.RawMessage(tc.child), parent)
		t.Logf("%-22s child=%-55s err=%v", tc.name, tc.child, err)
		if tc.allow && err != nil {
			t.Errorf("%s: expected admitted, refused: %v", tc.name, err)
		}
		if !tc.allow && err == nil {
			t.Errorf("%s: expected refused, ADMITTED", tc.name)
		}
	}
}

// Attack 1g: what does the intermediate node's stored scope actually say? If a
// child asked for {} and the row keeps {}, then any consumer that resolves scope
// from the row (rather than from the run) sees "unset", not the parent's rows.
func TestAttackScopeIntermediateRowNotResolved(t *testing.T) {
	c, rootID := graphCoordinator(t)
	setScope(t, c, rootID, `[{"kind":"root_domain","value":"example.com"}]`)
	mid, err := spawnRaw(t, c, rootID, "resolve check", `{}`)
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	stored, _ := c.DB.GetAgentNode(mid.ID)
	// Compare semantically: the column is JSONB, which reformats (and adds spaces
	// to) whatever was written, so a byte-for-byte comparison can never hold. The
	// claim under attack is that the resolved rows are stored, not their spelling.
	var got, want []scopeRow
	if err := json.Unmarshal(stored.Scope, &got); err != nil {
		t.Fatalf("stored scope is not a row list: %v (%s)", err, string(stored.Scope))
	}
	if err := json.Unmarshal([]byte(`[{"kind":"root_domain","value":"example.com"}]`), &want); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.EqualFold(got[0].Kind, want[0].Kind) || !strings.EqualFold(got[0].Value, want[0].Value) {
		t.Errorf("inherited node keeps %s instead of the parent's resolved rows; a later subset check against this node has nothing to enforce",
			string(stored.Scope))
	}
}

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
