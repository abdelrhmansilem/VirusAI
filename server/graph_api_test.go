package server

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// 018 T-027: GET /api/tasks/{id}/agent-graph is a read-only operator view of the
// persisted squad graph. It must return an empty (not null, not 404) graph for a
// fresh task, the depth-preordered tree for a live one, and 404 for an unknown
// task id.
func TestAgentGraphAPI(t *testing.T) {
	_, m, request := p4aHarness(t)
	task, err := m.CreateTask("018 graph api", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	taskID, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	code, out := request("GET", "/api/tasks/"+task.ID+"/agent-graph", "")
	if code != 200 {
		t.Fatalf("empty graph status=%d out=%v", code, out)
	}
	if got := out["total"].(float64); got != 0 {
		t.Fatalf("empty graph total=%v want 0", got)
	}
	if tree, ok := out["tree"].([]any); !ok || len(tree) != 0 {
		t.Fatalf("empty graph tree=%v want []", out["tree"])
	}

	root := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: taskID, Name: "root",
		RoleKey: "manager", Status: agent.AgentStatusRunning, Task: "root job",
	}
	if err := m.PG().InsertNode(root); err != nil {
		t.Fatal(err)
	}
	child := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: taskID, ParentID: &root.ID, Name: "child",
		RoleKey: "recon", Status: agent.AgentStatusWaiting, Task: "recon job",
	}
	if err := m.PG().InsertNode(child); err != nil {
		t.Fatal(err)
	}

	code, out = request("GET", "/api/tasks/"+task.ID+"/agent-graph", "")
	if code != 200 {
		t.Fatalf("graph status=%d out=%v", code, out)
	}
	if got := out["total"].(float64); got != 2 {
		t.Fatalf("total=%v want 2", got)
	}
	if got := out["active"].(float64); got != 2 {
		t.Fatalf("active=%v want 2", got)
	}
	counts, ok := out["counts"].(map[string]any)
	if !ok {
		t.Fatalf("counts=%T", out["counts"])
	}
	if counts["running"].(float64) != 1 || counts["waiting"].(float64) != 1 {
		t.Fatalf("counts=%v", counts)
	}
	tree, ok := out["tree"].([]any)
	if !ok || len(tree) != 2 {
		t.Fatalf("tree=%v", out["tree"])
	}
	first := tree[0].(map[string]any)
	second := tree[1].(map[string]any)
	if first["id"] != root.ID || first["depth"].(float64) != 0 {
		t.Fatalf("first row=%v", first)
	}
	if second["id"] != child.ID || second["depth"].(float64) != 1 {
		t.Fatalf("second row=%v", second)
	}
	if second["parent_id"] != root.ID {
		t.Fatalf("child parent_id=%v want %s", second["parent_id"], root.ID)
	}
	if first["self"] == true {
		t.Fatalf("operator view must not mark a self node: %v", first)
	}

	code, _ = request("GET", "/api/tasks/99999999/agent-graph", "")
	if code != 404 {
		t.Fatalf("unknown task status=%d want 404", code)
	}
}

// 018 T-028: the operator stop route. Three invariants are asserted here, all of
// them security-relevant:
//   - a node of another task is a 404 (no cross-task stop);
//   - a valid stop persists stopped status for the target and its descendants;
//   - the accepted call leaves an audited activity row with actor="operator".
func TestAgentGraphStopAPI(t *testing.T) {
	_, m, request := p4aHarness(t)
	task, err := m.CreateTask("018 graph stop", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	other, err := m.CreateTask("018 graph stop other", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(other.ID, DeleteTaskOptions{}) })

	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	root := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: taskID, Name: "root",
		RoleKey: "manager", Status: agent.AgentStatusRunning, Task: "root job",
	}
	if err := m.PG().InsertNode(root); err != nil {
		t.Fatal(err)
	}
	child := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: taskID, ParentID: &root.ID, Name: "child",
		RoleKey: "recon", Status: agent.AgentStatusWaiting, Task: "recon job",
	}
	grand := &db.AgentNode{
		ID: agent.NewNodeID(), TaskID: taskID, ParentID: &child.ID, Name: "grand",
		RoleKey: "webapp", Status: agent.AgentStatusRunning, Task: "webapp job",
	}
	if err := m.PG().InsertNode(child); err != nil {
		t.Fatal(err)
	}
	if err := m.PG().InsertNode(grand); err != nil {
		t.Fatal(err)
	}

	crossBody := `{"node_id":"` + root.ID + `","cascade":false}`
	if code, _ := request("POST", "/api/tasks/"+other.ID+"/agent-graph/stop", crossBody); code != 404 {
		t.Fatalf("cross-task stop status=%d want 404", code)
	}
	if code, _ := request("POST", "/api/tasks/"+task.ID+"/agent-graph/stop", `{"node_id":"nope"}`); code != 404 {
		t.Fatalf("unknown node status=%d want 404", code)
	}
	if code, _ := request("POST", "/api/tasks/"+task.ID+"/agent-graph/stop", `{"node_id":""}`); code != 400 {
		t.Fatalf("empty node status=%d want 400", code)
	}

	body := `{"node_id":"` + child.ID + `","cascade":true,"reason":"operator review"}`
	code, out := request("POST", "/api/tasks/"+task.ID+"/agent-graph/stop", body)
	if code != 200 {
		t.Fatalf("stop status=%d out=%v", code, out)
	}
	stops, _ := out["stopped"].([]any)
	if len(stops) != 2 {
		t.Fatalf("stopped=%v want child+grandchild", out["stopped"])
	}
	for _, id := range []string{child.ID, grand.ID} {
		node, err := m.PG().GetAgentNode(id)
		if err != nil {
			t.Fatal(err)
		}
		if node.Status != agent.AgentStatusStopped {
			t.Errorf("node %s status=%q want stopped", id, node.Status)
		}
	}
	if node, err := m.PG().GetAgentNode(root.ID); err != nil || node.Status != agent.AgentStatusRunning {
		t.Errorf("root must stay running: node=%+v err=%v", node, err)
	}

	var actor, tool string
	err = m.PG().QueryRow(`SELECT worker, tool FROM activity WHERE tool='operator_stop_agent' ORDER BY id DESC LIMIT 1`).Scan(&actor, &tool)
	if err != nil {
		t.Fatalf("audit row missing: %v", err)
	}
	if actor != "operator" || tool != "operator_stop_agent" {
		t.Fatalf("audit row actor=%q tool=%q", actor, tool)
	}
}

// 018 T-027/T-028 G-auth: both routes sit behind the global JWT middleware. A
// request with no Authorization header must be refused before any handler runs,
// for the read view and for the operator stop alike.
func TestAgentGraphRequiresAuth(t *testing.T) {
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTask("018 graph auth", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/tasks/" + task.ID + "/agent-graph", ""},
		{http.MethodPost, "/api/tasks/" + task.ID + "/agent-graph/stop", `{"node_id":"x"}`},
		{http.MethodGet, "/api/v1/tasks/" + task.ID + "/agent-graph", ""},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without auth = %d, want 401", tc.method, tc.path, w.Code)
		}
	}
}
