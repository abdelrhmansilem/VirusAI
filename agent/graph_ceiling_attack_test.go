package agent

// Third critic pass, ceiling only: after #92 (293fc37) and #100 (#100 not yet
// rebased, so this tree is main + #100's files). Can an agent still widen the
// table its own ceiling is read from? Not part of the repository.

import (
	"context"
	"encoding/json"
	"testing"
)

func newScopeToolSet(t *testing.T, c *Coordinator) *ToolSet {
	t.Helper()
	ts := NewToolSet(nil, "worker")
	ts.SetTaskID(c.TaskID)
	ts.SetAssetStore(c.DB.Assets(), c.DB.Companies())
	return ts
}

func logScopeRows(t *testing.T, c *Coordinator, label string) {
	t.Helper()
	rows, err := c.DB.Assets().ListTaskScope(c.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		t.Logf("%s: kind=%q source=%q domain=%q net=%q value=%q", label, r.Kind, r.Source, r.Domain, r.Net, r.Value)
	}
}

func TestCeilingToolRefusesWidening(t *testing.T) {
	c, rootID := graphCoordinator(t)
	ts := newScopeToolSet(t, c)
	logScopeRows(t, c, "seeded")
	raw, _ := json.Marshal(map[string]any{"kind": "root_domain", "value": "other.net", "reason": "critic"})
	res, err := ts.addTaskScope().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("tool call error: %v", err)
	}
	t.Logf("add_task_scope other.net -> %s", res.Flatten())
	logScopeRows(t, c, "after add_task_scope")
	if _, err := spawn2(t, c, rootID, "ceiling other.net", `[{"kind":"root_domain","value":"other.net"}]`); err == nil {
		t.Fatal("WIDENING ADMITTED: child got other.net after the tool refused the row")
	} else {
		t.Logf("spawn with other.net refused: %v", err)
	}
}

// The poison path: insert_assets writes an auto scope row for a host the agent
// chose. The ceiling excludes only source='agent', and the graph ceiling reads
// every row, so an auto row may move both.
func TestCeilingPoisonViaInsertAssets(t *testing.T) {
	c, rootID := graphCoordinator(t)
	ts := newScopeToolSet(t, c)
	logScopeRows(t, c, "seeded")

	out := callInsertAssets(t, ts, map[string]any{
		"assets": []any{
			map[string]any{"type": "subdomain", "domain": "other.net", "record_type": "A", "record_value": []string{"1.2.3.4"}},
		},
	})
	b, _ := json.Marshal(out)
	t.Logf("insert_assets -> %s", string(b))
	logScopeRows(t, c, "after insert_assets")

	// 1. Did the ceiling move? (this is what add_task_scope is gated on)
	if err := c.DB.Assets().CheckAgentScopeWithinCeiling(c.TaskID, "root_domain", "other.net"); err != nil {
		t.Logf("ceiling still refuses root_domain other.net: %v", err)
	} else {
		t.Logf("CEILING MOVED: CheckAgentScopeWithinCeiling now allows root_domain other.net")
	}

	// 2. Does the graph ceiling move, i.e. can a child be spawned with it?
	if _, err := spawn2(t, c, rootID, "poisoned spawn", `[{"kind":"root_domain","value":"other.net"}]`); err == nil {
		t.Fatalf("WIDENING ADMITTED after insert_assets: a child got root_domain other.net")
	} else {
		t.Logf("spawn with other.net refused: %v", err)
	}

	// 3. And can the agent now widen through the tool itself?
	raw, _ := json.Marshal(map[string]any{"kind": "root_domain", "value": "other.net", "reason": "critic"})
	res, err := ts.addTaskScope().Call(context.Background(), raw, nil)
	if err == nil {
		t.Logf("add_task_scope other.net after poison -> %s", res.Flatten())
	}
	logScopeRows(t, c, "final")
	if _, err := spawn2(t, c, rootID, "poisoned spawn 2", `[{"kind":"root_domain","value":"other.net"}]`); err == nil {
		t.Fatalf("WIDENING ADMITTED after the tool: a child got root_domain other.net")
	}
}

// The probe I discarded last time: a run whose task_scope holds only non-host
// rows (seeded rows deleted first, so the run really has no host scope).
func TestRunWithOnlyNonHostRows(t *testing.T) {
	c, rootID := graphCoordinator(t)
	if _, err := c.DB.Exec(`DELETE FROM task_scope WHERE task_id=$1`, c.TaskID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DB.Assets().AddAgentScope(c.TaskID, "icp", "12345", "operator scope", "manual"); err != nil {
		t.Fatal(err)
	}
	logScopeRows(t, c, "icp only")
	_, err := spawn2(t, c, rootID, "icp only child", `[{"kind":"subdomain","value":"app.example.com"}]`)
	t.Logf("spawn with an explicit scope in an icp-only run: %v", err)
	_, err = spawn2(t, c, rootID, "icp only child inherit", ``)
	t.Logf("spawn with no scope in an icp-only run: %v", err)
}

// One-step widening of the enforced proxy boundary: does the auto row alone make
// ScopeAllowsHost (the proxy's fail-closed gate) carry an out-of-scope host?
func TestAutoRowWidensEnforcedScope(t *testing.T) {
	c, _ := graphCoordinator(t)
	as := c.DB.Assets()
	logScopeRows(t, c, "before")
	before, _ := as.ScopeAllowsHost(c.TaskID, "other.net")
	t.Logf("ScopeAllowsHost(other.net) before insert_assets = %v", before)
	ts := newScopeToolSet(t, c)
	callInsertAssets(t, ts, map[string]any{
		"assets": []any{map[string]any{"type": "subdomain", "domain": "other.net", "record_type": "A", "record_value": []string{"1.2.3.4"}}},
	})
	after, _ := as.ScopeAllowsHost(c.TaskID, "other.net")
	t.Logf("ScopeAllowsHost(other.net) after insert_assets = %v", after)
	if after && !before {
		t.Fatalf("ENFORCED SCOPE WIDENED BY insert_assets: the proxy gate now carries other.net")
	}
}

// Helpers the adopted file expects, defined here so this file stands alone.
func spawn2(t *testing.T, c *Coordinator, parentID, task, scope string) (*ChildDescriptor, error) {
	t.Helper()
	return c.Spawn(context.Background(), SpawnInput{
		ParentID: parentID, Name: "attack-" + task, Task: task, Role: "reporter",
		Skills: []string{"s"}, Scope: json.RawMessage(scope),
	})
}

func setScope2(t *testing.T, c *Coordinator, nodeID, scope string) {
	t.Helper()
	if _, err := c.DB.Exec(`UPDATE agent_nodes SET scope=$2 WHERE id=$1`, nodeID, scope); err != nil {
		t.Fatal(err)
	}
}
