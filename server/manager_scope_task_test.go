package server

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// TestScopeLoaderWithTaskFailClosed proves the fail-closed loader without a
// database: a missing hint, ResolveTask's "active" literal, and an unresolvable
// ID are all denied even while a different task is the global active one. A
// valid hint resolves THAT task and reaches its own scope check (reported here
// as "asset store unavailable"), never the ActiveTask() fallback.
func TestScopeLoaderWithTaskFailClosed(t *testing.T) {
	m := &Manager{
		tasks:  map[string]*Task{"1": {ID: "1"}, "2": {ID: "2"}},
		active: "1",
	}
	loader := m.scopeLoaderWithTask()

	for _, tc := range []struct {
		name, hint, wantReason string
	}{
		{"missing hint", "", "no task attribution"},
		{"literal active", "active", "stale task attribution"},
		{"unknown id", "999", "stale task attribution"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allowed, reason, err := loader("a.example", tc.hint)
			if err != nil {
				t.Fatalf("loader err: %v", err)
			}
			if allowed {
				t.Fatal("loader allowed an un-attributed request while task 1 is active")
			}
			if reason != tc.wantReason {
				t.Fatalf("reason = %q, want %q", reason, tc.wantReason)
			}
		})
	}

	// A valid hint resolves task 2 (not the active task 1) and proceeds to that
	// task's own scope check. With no asset store wired it denies there; the
	// point is that it did NOT fall back to task 1's identity.
	allowed, reason, err := loader("a.example", "2")
	if err != nil || allowed || reason != "asset store unavailable" {
		t.Fatalf("valid hint = allowed %v, reason %q, err %v; want denied at the task's own scope check", allowed, reason, err)
	}
}

// TestScopeLoaderWithTaskPerTaskScopesAndRescope proves, against real scope
// rows, that two disjoint tasks are judged on their own scopes and that
// switching the active task does not re-scope a still-running worker. It skips
// when the embedded PostgreSQL is unavailable (no live 8792 is read).
func TestScopeLoaderWithTaskPerTaskScopesAndRescope(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer m.Close()

	suffix := time.Now().UnixNano()
	hostA := fmt.Sprintf("scope-a-%d.example.test", suffix)
	hostB := fmt.Sprintf("scope-b-%d.example.test", suffix)

	taskA, err := m.CreateTask("scope A", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.pg.DeleteTask(scopeTaskID(t, taskA.ID)) }()
	taskB, err := m.CreateTask("scope B", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.pg.DeleteTask(scopeTaskID(t, taskB.ID)) }()

	if _, err := m.pg.Assets().RegisterTaskAssetScopes(scopeTaskID(t, taskA.ID), []db.ScopeInput{{Kind: "domain", Value: hostA}}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.pg.Assets().RegisterTaskAssetScopes(scopeTaskID(t, taskB.ID), []db.ScopeInput{{Kind: "domain", Value: hostB}}); err != nil {
		t.Fatal(err)
	}

	loader := m.scopeLoaderWithTask()
	check := func(host, hint string, want bool) {
		t.Helper()
		allowed, reason, err := loader(host, hint)
		if err != nil {
			t.Fatalf("loader(%q, %q) err: %v", host, hint, err)
		}
		if allowed != want {
			t.Fatalf("loader(%q, hint %q) allowed=%v reason=%q, want %v", host, hint, allowed, reason, want)
		}
	}

	// A is the active task. Each task is judged against its OWN scope.
	m.SetActive(taskA.ID)
	check(hostA, taskA.ID, true)  // A -> A allowed
	check(hostB, taskA.ID, false) // A -> B denied
	check(hostB, taskB.ID, true)  // B -> B allowed while A is active
	check(hostA, taskB.ID, false) // B -> A denied while A is active

	// Re-scope: the operator opens task B for viewing. A's worker still carries
	// A's ID and its decisions are unchanged — no ActiveTask() fallback.
	m.SetActive(taskB.ID)
	check(hostA, taskA.ID, true)
	check(hostB, taskA.ID, false)

	// Missing/stale hints stay denied even with task B active.
	check(hostA, "", false)
	check(hostA, "99999999", false)
}

func scopeTaskID(t *testing.T, id string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		t.Fatalf("task id %q: %v", id, err)
	}
	return n
}
