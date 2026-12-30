package agent

// 018 T-031 follow-up: a run whose operator scope is a company row must be able
// to spawn a child scoped to that company's hosts, without opening any widening.
// The company's hosts are operator data (the operator chose the company AND the
// company's scope), so they resolve at spawn time and are written into the
// child's rows as a snapshot: a host added to the company afterwards must never
// widen a run that was already spawned.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// companyTask builds a task whose only operator scope row is the given company,
// which is how a run scoped to a company is created in production.
func companyTask(t *testing.T, companyHosts ...string) (*Coordinator, string, int64) {
	t.Helper()
	d := testDB(t)
	task, err := d.CreateTask("018 company scope task", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID) })

	inputs := make([]db.ScopeInput, 0, len(companyHosts))
	for _, h := range companyHosts {
		inputs = append(inputs, db.ScopeInput{Value: h})
	}
	name := "018-company-" + NewNodeID()
	companyID, _, _, _, _, err := d.Companies().CreateCompanyWithScope(name, "", inputs, "test fixture")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Companies().DeleteCompany(companyID) })

	if _, err := d.Assets().AddAgentScope(task.ID, "company", name, "operator chose this company", "manual"); err != nil {
		t.Fatal(err)
	}

	c := NewCoordinator(d, task.ID)
	c.SetCancelContext(context.Background())
	root := &db.AgentNode{
		ID: NewNodeID(), TaskID: task.ID, Name: "root", RoleKey: "recon",
		RoleSnapshot: json.RawMessage(`{"name":"recon"}`), Status: AgentStatusRunning,
		Task: "root", Skills: json.RawMessage(`[]`), Scope: json.RawMessage(`{}`),
	}
	if err := d.InsertNode(root); err != nil {
		t.Fatal(err)
	}
	return c, root.ID, companyID
}

// TestSquadChildScopeFromCompanyRow pins the design: a company-scoped run can
// hand its child a host the company declares, and a child that inherits stores
// the RESOLVED host rows rather than the company row.
func TestSquadChildScopeFromCompanyRow(t *testing.T) {
	c, rootID, _ := companyTask(t, "example.com")

	child, err := spawnRaw(t, c, rootID, "company child", `[{"kind":"subdomain","value":"app.example.com"}]`)
	if err != nil {
		t.Fatalf("a host inside the company's declared scope must be spawnable: %v", err)
	}
	asked, err := c.DB.GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	askedRows, err := scopeRows(asked.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(askedRows) != 1 || askedRows[0].Kind != "subdomain" || askedRows[0].Value != "app.example.com" {
		t.Fatalf("child scope %+v, want exactly the row it asked for", askedRows)
	}

	// A child that declares no scope inherits the resolved company hosts: the
	// company row is a selector, and what the child keeps is the hosts.
	inherit, err := spawnRaw(t, c, rootID, "inheriting child", "")
	if err != nil {
		t.Fatalf("inheriting child: %v", err)
	}
	node, err := c.DB.GetAgentNode(inherit.ID)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := scopeRows(node.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("inheriting child scope is empty; the resolved company rows were not snapshotted")
	}
	for _, r := range rows {
		if r.Kind == "company" {
			t.Fatalf("child kept a company row instead of the resolved hosts: %+v", rows)
		}
		if r.Kind != "root_domain" || r.Value != "example.com" {
			t.Fatalf("child scope row %+v, want the company's root_domain example.com", r)
		}
	}
}

// TestCompanyWithoutHostsRefusesSpawn is the fallback: a company that declares
// no hosts authorises nothing, so the run can spawn nothing. Fail closed rather
// than treating "company chosen" as "anything inside it".
func TestCompanyWithoutHostsRefusesSpawn(t *testing.T) {
	c, rootID, _ := companyTask(t)

	_, err := spawnRaw(t, c, rootID, "company child", `[{"kind":"subdomain","value":"app.example.com"}]`)
	if err == nil {
		t.Fatal("spawn succeeded for a company that declares no hosts")
	}
	ref, ok := err.(*ErrRefusal)
	if !ok {
		t.Fatalf("want a structured refusal, got %T: %v", err, err)
	}
	if ref.Reason != "no_parent_scope" {
		t.Fatalf("reason=%q want no_parent_scope", ref.Reason)
	}
}

// TestCompanyHostAddedLaterDoesNotWidenChild is the snapshot rule: the child's
// rows are fixed when it is spawned, so a host the operator adds to the company
// afterwards cannot reach into a run that already exists.
func TestCompanyHostAddedLaterDoesNotWidenChild(t *testing.T) {
	c, rootID, companyID := companyTask(t, "example.com")

	child, err := spawnRaw(t, c, rootID, "company child", `[{"kind":"subdomain","value":"app.example.com"}]`)
	if err != nil {
		t.Fatal(err)
	}
	spawned, err := c.DB.GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := scopeRows(spawned.Scope)
	if err != nil {
		t.Fatal(err)
	}

	// The operator adds a second company host after the child was spawned.
	if _, _, _, _ = c.DB.Companies().AddScope(companyID, []string{"other.net"}, "added later"); err != nil {
		t.Fatal(err)
	}

	after, err := c.DB.GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	afterRows, err := scopeRows(after.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterRows) != len(before) {
		t.Fatalf("child scope changed after a company edit: %d -> %d rows", len(before), len(afterRows))
	}
	for i := range before {
		if before[i] != afterRows[i] {
			t.Fatalf("child scope row %d changed: %+v -> %+v", i, before[i], afterRows[i])
		}
	}

	// And a grandchild cannot claim the host the operator added later, because
	// the child's ceiling is its own snapshot.
	if _, err := spawnRaw(t, c, child.ID, "grandchild", `[{"kind":"subdomain","value":"x.other.net"}]`); err == nil {
		t.Fatal("a host added to the company after the spawn reached a grandchild")
	}
}
