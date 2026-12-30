package db

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// An agent may widen a task's scope only inside what the operator authorised.
// task_scope is the fail-closed boundary the recording proxy enforces, so an
// agent that can add any row lifts its own ceiling and every downstream check
// becomes advisory.
func TestAgentScopeCannotWidenPastOperatorScope(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	as := d.Assets()

	newTask := func(name string) int64 {
		task, err := d.CreateTask(name, "goal", nil, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
		return task.ID
	}
	add := func(taskID int64, kind, value, source string) {
		t.Helper()
		if _, err := as.AddAgentScope(taskID, kind, value, "ceiling fixture", source); err != nil {
			t.Fatalf("seed %s %s (%s): %v", kind, value, source, err)
		}
	}
	check := func(taskID int64, kind, value string) error {
		t.Helper()
		return as.CheckAgentScopeWithinCeiling(taskID, kind, value)
	}
	mustRefuse := func(taskID int64, kind, value, why string) {
		t.Helper()
		err := check(taskID, kind, value)
		if err == nil {
			t.Fatalf("%s %q was allowed (%s)", kind, value, why)
		}
		if !errors.Is(err, ErrAgentScopeWidening) {
			t.Fatalf("%s %q refused with %v, want ErrAgentScopeWidening", kind, value, err)
		}
	}
	mustAllow := func(taskID int64, kind, value, why string) {
		t.Helper()
		if err := check(taskID, kind, value); err != nil {
			t.Fatalf("%s %q refused (%s): %v", kind, value, why, err)
		}
	}

	t.Run("a task with no operator scope refuses any agent row", func(t *testing.T) {
		id := newTask("scope ceiling empty")
		mustRefuse(id, "root_domain", "example.com", "no operator ceiling exists")
	})

	t.Run("hosts stay inside the operator domain", func(t *testing.T) {
		id := newTask("scope ceiling hosts")
		add(id, "root_domain", "example.com", "manual")
		mustAllow(id, "subdomain", "app.example.com", "subdomain of the authorised domain")
		mustAllow(id, "root_domain", "example.com", "the authorised row itself")
		mustRefuse(id, "root_domain", "other.net", "different root domain")
		mustRefuse(id, "subdomain", "app.example.com.evil.net", "suffix confusion")
	})

	t.Run("agent rows are not a ceiling of their own", func(t *testing.T) {
		id := newTask("scope ceiling agent row")
		add(id, "root_domain", "example.com", "manual")
		// A row an agent added earlier (e.g. before this check existed) must not
		// authorise the next widening.
		add(id, "root_domain", "other.net", "agent")
		mustRefuse(id, "root_domain", "other.net", "the only row covering it was added by an agent")
		mustRefuse(id, "subdomain", "deep.other.net", "widen from an agent-added row")
	})

	t.Run("cidr rows are contained, not merely adjacent", func(t *testing.T) {
		id := newTask("scope ceiling cidr")
		add(id, "cidr", "10.0.0.0/8", "manual")
		mustAllow(id, "cidr", "10.1.2.0/24", "narrower network inside the authorised range")
		mustAllow(id, "ip", "10.9.9.9", "address inside the authorised range")
		mustRefuse(id, "cidr", "192.168.0.0/16", "different network")
		mustRefuse(id, "cidr", "0.0.0.0/0", "the whole internet")
		mustRefuse(id, "ip", "192.168.1.5", "address outside the authorised range")
	})

	t.Run("selectors must match exactly", func(t *testing.T) {
		id := newTask("scope ceiling selectors")
		add(id, "icp", "12345", "manual")
		mustAllow(id, "icp", "12345", "the authorised selector")
		mustRefuse(id, "icp", "99999", "a selector the operator never declared")
		mustRefuse(id, "keyword", "anything", "a kind the operator never declared")
	})
}

// The ceiling must not cost the normal path: a task created for a company seeds
// only a company row, and the agent still has to be able to declare hosts that
// belong to that company. Three scenarios, in the order they matter.
func TestAgentScopeCeilingCompanyScenarios(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()
	as, cs := d.Assets(), d.Companies()

	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	xName := "Ceiling X " + tag
	xID, _, _, _, _, err := cs.CreateCompanyWithScope(xName, "", []ScopeInput{{Kind: "domain", Value: "example.com"}}, "ceiling fixture")
	if err != nil {
		t.Fatal(err)
	}
	yName := "Ceiling Y " + tag
	_, _, _, _, _, err = cs.CreateCompanyWithScope(yName, "", []ScopeInput{{Kind: "domain", Value: "other.net"}}, "ceiling fixture")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM companies WHERE name=$1 OR name=$2`, xName, yName)
	})
	companyTask := func(name string, companyID int64) int64 {
		task, err := d.CreateTaskWithOptions(name, "goal", TaskCreateOptions{CompanyIDs: []int64{companyID}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
		return task.ID
	}

	// Scenario 1: the operator authorised company X; a host inside X's own scope
	// is inside that authorisation and must be accepted.
	t.Run("host inside the authorised company is accepted", func(t *testing.T) {
		id := companyTask("ceiling company in", xID)
		rows, err := as.ListTaskScope(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Kind != "company" {
			t.Fatalf("fixture: task scope=%+v, want the single company row task creation seeds", rows)
		}
		if err := as.CheckAgentScopeWithinCeiling(id, "subdomain", "app.example.com"); err != nil {
			t.Fatalf("a host inside the authorised company was refused: %v", err)
		}
	})

	// Scenario 2: a host belonging to a different company is a widening.
	t.Run("host of another company is refused", func(t *testing.T) {
		id := companyTask("ceiling company out", xID)
		if err := as.CheckAgentScopeWithinCeiling(id, "root_domain", "other.net"); err == nil {
			t.Fatal("a host belonging to an unauthorised company was accepted")
		}
	})

	// Scenario 3: nothing authorised at all.
	t.Run("no operator row refuses and says why", func(t *testing.T) {
		task, err := d.CreateTask("ceiling none", "goal", nil, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
		err = as.CheckAgentScopeWithinCeiling(task.ID, "root_domain", "example.com")
		if err == nil {
			t.Fatal("a task with no operator row accepted an agent scope row")
		}
		if !strings.Contains(err.Error(), "no operator scope") {
			t.Fatalf("refusal does not say what is missing: %v", err)
		}
	})
}
