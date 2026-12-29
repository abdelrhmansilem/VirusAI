package server

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
)

// 015 FR-005 / FR-009 API-level proofs: the per-project dashboard snapshot,
// the confirm_tasks delete guard, and ?project= subset semantics on the
// findings / tasks / stats / activity / traffic endpoints.

// bindTaskToProject links a manager task to a project directly in PG, mirroring
// the one-context binding 015 introduced (tasks.project_id).
func bindTaskToProject(t *testing.T, m *Manager, taskID, projectID int64) {
	t.Helper()
	if _, err := m.pg.Exec(`UPDATE tasks SET project_id=$1 WHERE id=$2`, projectID, taskID); err != nil {
		t.Fatal(err)
	}
}

func insertScopedFinding(t *testing.T, m *Manager, taskID int64, name, severity string) {
	t.Helper()
	if _, err := m.pg.Exec(`INSERT INTO findings (task_id, vulnclass, name, severity, summary, evidence)
		VALUES ($1,'generic',$2,$3,'s','e')`, taskID, name, severity); err != nil {
		t.Fatal(err)
	}
}

func tasksID(t *Task) int64 {
	id, _ := strconv.ParseInt(t.ID, 10, 64)
	return id
}

func TestProjectsOverviewAndTaskGuard(t *testing.T) {
	_, m, request := p4aHarness(t)
	p4aClearActive(t, m)
	aID, _ := p4aNewProject(t, m, request, "ov-a")

	task, err := m.CreateTask("overview guard task", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	bindTaskToProject(t, m, tasksID(task), aID)
	insertScopedFinding(t, m, tasksID(task), "ov-finding", "high")

	code, out := request(http.MethodGet, fmt.Sprintf("/api/projects/%d/overview", aID), "")
	if code != http.StatusOK {
		t.Fatalf("overview status=%d body=%v", code, out)
	}
	ov := out
	if got, _ := ov["task_count"].(float64); got != 1 {
		t.Fatalf("overview task_count=%v want 1", out)
	}
	if got, _ := ov["finding_count"].(float64); got != 1 {
		t.Fatalf("overview finding_count=%v want 1", out)
	}
	if got, _ := ov["session_count"].(float64); got != 0 {
		t.Fatalf("overview session_count=%v want 0", out)
	}
	if got, _ := ov["asset_count"].(float64); got != 0 {
		t.Fatalf("overview asset_count=%v want 0", out)
	}

	code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d", aID), "")
	if code != http.StatusConflict {
		t.Fatalf("delete guard status=%d body=%v", code, out)
	}
	if got, _ := out["task_count"].(float64); got != 1 {
		t.Fatalf("delete guard task_count=%v want 1", out)
	}
	if code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_tasks=abc", aID), ""); code != http.StatusBadRequest {
		t.Fatalf("bad confirm_tasks status=%d body=%v", code, out)
	}
	code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_tasks=1", aID), "")
	if code != http.StatusOK || out["deleted"] != true {
		t.Fatalf("delete with confirm status=%d body=%v", code, out)
	}
	// Tasks survive project deletion (FK ON DELETE SET NULL).
	var unbound int
	if err := m.pg.QueryRow(`SELECT count(*) FROM tasks WHERE id=$1 AND project_id IS NULL`, tasksID(task)).Scan(&unbound); err != nil {
		t.Fatal(err)
	}
	if unbound != 1 {
		t.Fatalf("task still bound after project delete")
	}

	if code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/overview", aID), ""); code != http.StatusNotFound {
		t.Fatalf("overview of deleted project status=%d body=%v", code, out)
	}
}

func TestProjectScopedListEndpoints(t *testing.T) {
	s, m, request := p4aHarness(t)
	p4aClearActive(t, m)
	aID, _ := p4aNewProject(t, m, request, "sc-a")

	taskA, err := m.CreateTask("scoped task A", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskB, err := m.CreateTask("scoped task B", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = m.DeleteTask(taskA.ID, DeleteTaskOptions{})
		_, _ = m.DeleteTask(taskB.ID, DeleteTaskOptions{})
	})
	bindTaskToProject(t, m, tasksID(taskA), aID)
	insertScopedFinding(t, m, tasksID(taskA), "sc-a1", "high")
	insertScopedFinding(t, m, tasksID(taskA), "sc-a2", "low")
	insertScopedFinding(t, m, tasksID(taskB), "sc-b1", "critical")

	// Findings — paginated shape. (The bare-array dashboard shape is exercised
	// by the contract tests; request() here only decodes objects.)
	code, out := request(http.MethodGet, fmt.Sprintf("/api/exploration/findings?page=1&limit=50&project=%d", aID), "")
	if code != http.StatusOK {
		t.Fatalf("findings page status=%d body=%v", code, out)
	}
	if got, _ := out["total"].(float64); got != 2 {
		t.Fatalf("findings project total=%v want 2", out)
	}
	items, _ := out["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("findings project items=%d want 2", len(items))
	}

	// Unknown project → empty result, not an error (FR-005).
	code, out = request(http.MethodGet, "/api/exploration/findings?page=1&limit=50&project=999999999", "")
	if code != http.StatusOK {
		t.Fatalf("findings unknown project status=%d body=%v", code, out)
	}
	if got, _ := out["total"].(float64); got != 0 {
		t.Fatalf("unknown project total=%v want 0", out)
	}
	code, out = request(http.MethodGet, "/api/exploration/findings?page=1&limit=50&project=notanumber", "")
	if code != http.StatusOK {
		t.Fatalf("findings bad project status=%d body=%v", code, out)
	}
	if got, _ := out["total"].(float64); got != 0 {
		t.Fatalf("bad project total=%v want 0", out)
	}

	// Tasks: only the bound task comes back under ?project=A.
	code, out = request(http.MethodGet, fmt.Sprintf("/api/tasks?project=%d", aID), "")
	if code != http.StatusOK {
		t.Fatalf("tasks project status=%d body=%v", code, out)
	}
	tasks, _ := out["tasks"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("tasks project list=%d want 1", len(tasks))
	}
	if code, out = request(http.MethodGet, "/api/tasks?project=999999999", ""); code != http.StatusOK {
		t.Fatalf("tasks unknown project status=%d body=%v", code, out)
	}
	if ts, _ := out["tasks"].([]any); len(ts) != 0 {
		t.Fatalf("tasks unknown project len=%d want 0", len(ts))
	}

	// Stats: the per-project snapshot renders the same numbers as the overview.
	code, out = request(http.MethodGet, fmt.Sprintf("/api/stats?project=%d", aID), "")
	if code != http.StatusOK {
		t.Fatalf("stats project status=%d body=%v", code, out)
	}
	proj, _ := out["project"].(map[string]any)
	if proj == nil {
		t.Fatalf("stats missing project object: %v", out)
	}
	if got, _ := proj["task_count"].(float64); got != 1 {
		t.Fatalf("stats project task_count=%v want 1", proj)
	}
	if got, _ := proj["finding_count"].(float64); got != 2 {
		t.Fatalf("stats project finding_count=%v want 2", proj)
	}
	code, out = request(http.MethodGet, "/api/stats?project=999999999", "")
	if code != http.StatusOK {
		t.Fatalf("stats unknown project status=%d body=%v", code, out)
	}
	proj, _ = out["project"].(map[string]any)
	if proj == nil {
		t.Fatalf("stats unknown project missing object: %v", out)
	}
	if got, _ := proj["task_count"].(float64); got != 0 {
		t.Fatalf("stats unknown project task_count=%v want 0", proj)
	}

	// Activity: the aggregated feed answers with the same shape; a project whose
	// tasks have no activity yet is an empty list with cursor 0.
	code, out = request(http.MethodGet, fmt.Sprintf("/api/exploration/activity?project=%d", aID), "")
	if code != http.StatusOK {
		t.Fatalf("activity project status=%d body=%v", code, out)
	}
	if _, ok := out["cursor"]; !ok {
		t.Fatalf("activity missing cursor: %v", out)
	}
	code, out = request(http.MethodGet, "/api/exploration/activity?project=999999999", "")
	if code != http.StatusOK {
		t.Fatalf("activity unknown project status=%d body=%v", code, out)
	}
	if items, _ := out["items"].([]any); len(items) != 0 {
		t.Fatalf("activity unknown project items=%d want 0", len(items))
	}

	// Traffic: unknown project → an empty page, never an error.
	code, out = request(http.MethodGet, "/api/traffic?project=999999999", "")
	if code != http.StatusOK {
		t.Fatalf("traffic unknown project status=%d body=%v", code, out)
	}
	if ex, _ := out["exchanges"].([]any); len(ex) != 0 {
		t.Fatalf("traffic unknown project exchanges=%d want 0", len(ex))
	}
	if got, _ := out["total"].(float64); got != 0 {
		t.Fatalf("traffic unknown project total=%v want 0", out)
	}
	_ = s // harness owns lifecycle
}
