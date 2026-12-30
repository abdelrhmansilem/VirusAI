package agent

// 018 T-031 follow-up: a run scoped only by an ICP registration or a keyword
// could not spawn at all (no_parent_scope) because taskScopeRows resolved
// companies to hosts but not ICP/keyword rows. The hosts come from the operator
// data those rows name - the companies that declare them - and are snapshotted
// at spawn time, exactly like the company case.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// icpScopedCoordinator builds a run whose only scope row is of the given kind
// (icp or keyword) naming a company that declares the given host.
func icpScopedCoordinator(t *testing.T, kind, value, host string) (*Coordinator, string) {
	t.Helper()
	d := testDB(t)
	task, err := d.CreateTask("018 icp scope test task", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })

	comp, added, _, invalid, verrs, err := d.Companies().CreateCompanyWithScope("ICP Test Co "+value, "", []db.ScopeInput{
		{Kind: "domain", Value: host},
		{Kind: kind, Value: value},
	}, "test fixture")
	if err != nil {
		t.Fatal(err)
	}
	if added != 2 || invalid != 0 {
		t.Fatalf("company scope not declared: added=%d invalid=%d errs=%v", added, invalid, verrs)
	}
	t.Cleanup(func() { _ = d.Companies().DeleteCompany(comp) })

	if _, err := d.Assets().AddAgentScope(task.ID, kind, value, "operator named the registration", "manual"); err != nil {
		t.Fatal(err)
	}

	c := NewCoordinator(d, task.ID)
	c.SetCancelContext(context.Background())
	root := &db.AgentNode{
		ID: newAgentID(), TaskID: task.ID, Name: "root", RoleKey: "manager",
		Status: AgentStatusRunning, Task: "root job",
	}
	root.RoleSnapshot, _ = roleSnapshotFor("manager")
	if err := d.InsertNode(root); err != nil {
		t.Fatal(err)
	}
	return c, root.ID
}

// TestSpawnFromICPScopeOnly: an ICP-only run can spawn, and the child's stored
// scope carries the host the declaring company declares.
func TestSpawnFromICPScopeOnly(t *testing.T) {
	c, rootID := icpScopedCoordinator(t, "icp", "beijingicpfiling123", "example.com")

	child, err := graphSpawn(t, c, rootID, "recon under the ICP", "recon", []string{"s"})
	if err != nil {
		t.Fatalf("spawn from an ICP-scoped run refused: %v", err)
	}
	if child.ID == "" {
		t.Fatal("no child id")
	}

	node, err := c.DB.GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Kind, Value string }
	if err := json.Unmarshal(node.Scope, &rows); err != nil {
		t.Fatalf("child scope is not scope rows: %v (%s)", err, node.Scope)
	}
	found := false
	for _, r := range rows {
		if r.Value == "example.com" {
			found = true
		}
	}
	if !found {
		t.Fatalf("child scope %s does not carry the ICP company's declared host", node.Scope)
	}
}

// TestSpawnFromKeywordScopeOnly: the keyword form takes the same path.
func TestSpawnFromKeywordScopeOnly(t *testing.T) {
	c, rootID := icpScopedCoordinator(t, "keyword", "acme logistics", "example.com")
	if _, err := graphSpawn(t, c, rootID, "recon under the keyword", "recon", []string{"s"}); err != nil {
		t.Fatalf("spawn from a keyword-scoped run refused: %v", err)
	}
}

// TestSpawnFromUnknownICPStillRefuses: an ICP no company declares owns no
// hosts, so a child asking for a host is still refused - the fix resolves
// operator data, it does not invent a host.
func TestSpawnFromUnknownICPStillRefuses(t *testing.T) {
	d := testDB(t)
	task, err := d.CreateTask("018 icp scope unknown", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })
	// An ICP no company declares: the operator named a group that owns no hosts.
	if _, err := d.Assets().AddAgentScope(task.ID, "icp", "nobodydeclaresthis999", "operator named it", "manual"); err != nil {
		t.Fatal(err)
	}
	c := NewCoordinator(d, task.ID)
	c.SetCancelContext(context.Background())
	root := &db.AgentNode{ID: newAgentID(), TaskID: task.ID, Name: "root", RoleKey: "manager",
		Status: AgentStatusRunning, Task: "root job"}
	root.RoleSnapshot, _ = roleSnapshotFor("manager")
	if err := d.InsertNode(root); err != nil {
		t.Fatal(err)
	}
	rootID := root.ID

	scope, _ := json.Marshal([]map[string]string{{"kind": "root_domain", "value": "elsewhere.example.com"}})
	_, err = c.Spawn(context.Background(), SpawnInput{
		ParentID: rootID, Name: "child-x", Task: "recon elsewhere", Role: "recon", Scope: scope,
	})
	ref, ok := err.(*ErrRefusal)
	if !ok || ref.Reason != "no_parent_scope" {
		t.Fatalf("err = %v, want a no_parent_scope refusal", err)
	}
}
