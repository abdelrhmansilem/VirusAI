package db

import (
	"encoding/json"
	"testing"
)

// 018 T-003: the agent graph store round-trips nodes, edges, mailboxes and the
// crash-safety snapshot against a real database (FR-001, FR-006, FR-015).
func TestGraphStoreRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer d.Close()

	task, err := d.CreateTask("agent graph round trip", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)

	root := &AgentNode{
		ID: "root0001", TaskID: task.ID, Name: "root", RoleKey: "manager",
		RoleSnapshot: json.RawMessage(`{"role":"manager","tools":["create_agent"]}`),
		Status:       "running", Task: "decompose the scope",
		Skills: json.RawMessage(`["recon"]`), Scope: json.RawMessage(`{"kind":"domain","value":"example.com"}`),
	}
	if err := d.InsertNode(root); err != nil {
		t.Fatal(err)
	}
	parentID := root.ID
	child := &AgentNode{
		ID: "child001", TaskID: task.ID, ParentID: &parentID, Name: "recon-1", RoleKey: "recon",
		RoleSnapshot: json.RawMessage(`{"role":"recon"}`), Status: "running", Task: "map the login flow",
		Skills: json.RawMessage(`["recon","webapp"]`),
	}
	if err := d.InsertNode(child); err != nil {
		t.Fatal(err)
	}

	// Parent edge, copied role snapshot and JSON columns survive the insert.
	got, err := d.GetAgentNode(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ParentID == nil || *got.ParentID != root.ID {
		t.Fatalf("parent=%v, want %s", got.ParentID, root.ID)
	}
	if string(got.RoleSnapshot) != `{"role": "recon"}` && string(got.RoleSnapshot) != `{"role":"recon"}` {
		t.Fatalf("role snapshot=%s", got.RoleSnapshot)
	}
	if string(got.Skills) != `["recon", "webapp"]` && string(got.Skills) != `["recon","webapp"]` {
		t.Fatalf("skills=%s", got.Skills)
	}

	nodes, err := d.ListByTask(task.ID)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("nodes=%d err=%v, want 2", len(nodes), err)
	}
	if nodes[0].ID != root.ID {
		t.Fatalf("first node=%s, want the root %s (oldest first)", nodes[0].ID, root.ID)
	}

	// Status transitions: running counts a turn, terminal stamps finished_at.
	if _, err := d.UpdateStatus(child.ID, "running", ""); err != nil {
		t.Fatal(err)
	}
	waiting, err := d.UpdateStatus(child.ID, "waiting", "agents")
	if err != nil {
		t.Fatal(err)
	}
	if waiting.Status != "waiting" || waiting.WaitKind != "agents" || waiting.FinishedAt != nil {
		t.Fatalf("waiting node=%+v", waiting)
	}
	if waiting.TurnCount != 1 {
		t.Fatalf("turn_count=%d after one running transition, want 1", waiting.TurnCount)
	}
	done, err := d.UpdateStatus(child.ID, "completed", "")
	if err != nil {
		t.Fatal(err)
	}
	if done.FinishedAt == nil {
		t.Fatal("completed node has no finished_at")
	}
	if active, err := d.CountActiveByTask(task.ID); err != nil || active != 1 {
		t.Fatalf("active=%d err=%v, want 1 (the root)", active, err)
	}

	// Mailboxes: pending only, priority ordered, read state persists.
	for _, m := range []*AgentMessage{
		{TaskID: task.ID, Sender: root.ID, Recipient: child.ID, Type: "query", Priority: "normal", Body: "status?"},
		{TaskID: task.ID, Sender: root.ID, Recipient: child.ID, Type: "instruction", Priority: "urgent", Body: "stop and report"},
	} {
		if _, err := d.InsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	pending, err := d.PendingFor(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 || pending[0].Priority != "urgent" {
		t.Fatalf("pending=%d first=%v, want 2 with urgent first", len(pending), pending)
	}
	if err := d.MarkRead([]int64{pending[0].ID}); err != nil {
		t.Fatal(err)
	}
	left, err := d.PendingFor(child.ID)
	if err != nil || len(left) != 1 || left[0].ID != pending[1].ID {
		t.Fatalf("pending after read=%d err=%v, want the normal-priority message", len(left), err)
	}

	// Crash-safety snapshot: absent before the first save, identical after.
	if raw, err := d.LoadSnapshot(task.ID); err != nil || raw != nil {
		t.Fatalf("snapshot before save=%s err=%v, want nil", raw, err)
	}
	snap := json.RawMessage(`{"nodes":[{"id":"child001","status":"budget_paused","wait_kind":"agents"}],"pending":{}}`)
	if err := d.SaveSnapshot(task.ID, snap); err != nil {
		t.Fatal(err)
	}
	raw, err := d.LoadSnapshot(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("snapshot does not decode: %v (%s)", err, raw)
	}
	if nodes, ok := decoded["nodes"].([]any); !ok || len(nodes) != 1 {
		t.Fatalf("snapshot nodes=%v", decoded["nodes"])
	}

	// Unknown ids are a typed miss, never a silent zero row.
	if _, err := d.GetAgentNode("missing1"); err != ErrAgentNodeNotFound {
		t.Fatalf("missing node err=%v, want ErrAgentNodeNotFound", err)
	}
}
