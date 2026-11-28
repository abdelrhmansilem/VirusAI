package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// openTestPG opens the package test database. Unconfigured PG skips; a
// configured-but-unreachable one skips too (matches TestOpenSeed).
func openTestPG(t *testing.T) *DB {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func uniqueName(tag string) string {
	return fmt.Sprintf("p4a-%s-%d", tag, time.Now().UnixNano())
}

// newTestProject creates a project and deletes it (sessions, facts and lesson
// rows cascade) when the test ends.
func newTestProject(t *testing.T, d *DB, tag string) *Project {
	t.Helper()
	p, err := d.CreateProject(uniqueName(tag), "", "")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM projects WHERE id=$1`, p.ID) })
	return p
}

// clearActiveProjects deactivates every project and restores the previous
// active one when the test ends, so the one-active index is free for the test
// without leaking a state change into other tests.
func clearActiveProjects(t *testing.T, d *DB) {
	t.Helper()
	var prior int64
	if err := d.QueryRow(`SELECT COALESCE((SELECT id FROM projects WHERE active LIMIT 1),0)`).Scan(&prior); err != nil {
		t.Fatalf("read active project: %v", err)
	}
	if _, err := d.Exec(`UPDATE projects SET active=false WHERE active`); err != nil {
		t.Fatalf("clear active projects: %v", err)
	}
	t.Cleanup(func() {
		if prior > 0 {
			_, _ = d.Exec(`UPDATE projects SET active=true WHERE id=$1`, prior)
		}
	})
}

func TestProjectCRUD(t *testing.T) {
	d := openTestPG(t)
	name := uniqueName("crud")
	p, err := d.CreateProject("  "+name+"  ", " initial ", " /workspace/a ")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM projects WHERE id=$1`, p.ID) })

	if p.Name != name {
		t.Fatalf("name=%q want trimmed %q", p.Name, name)
	}
	if p.Description != "initial" || p.WorkspaceRoot != "/workspace/a" {
		t.Fatalf("untrimmed fields: desc=%q root=%q", p.Description, p.WorkspaceRoot)
	}
	if p.Active {
		t.Fatal("a new project must not be active")
	}
	if p.CreatedAt.IsZero() || p.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not set: created=%v updated=%v", p.CreatedAt, p.UpdatedAt)
	}
	if p.SessionCount != 0 || p.FactCount != 0 {
		t.Fatalf("counts=%d/%d want 0/0", p.SessionCount, p.FactCount)
	}

	got, err := d.GetProject(p.ID)
	if err != nil || got == nil || got.Name != name {
		t.Fatalf("get project: %v %+v", err, got)
	}

	list, err := d.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range list {
		if item.ID == p.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("list does not contain project %d", p.ID)
	}

	desc := "renamed"
	upd, err := d.UpdateProject(p.ID, ProjectPatch{Description: &desc})
	if err != nil || upd == nil {
		t.Fatalf("update project: %v %+v", err, upd)
	}
	if upd.Description != "renamed" || upd.Name != name {
		t.Fatalf("patch touched the wrong fields: name=%q desc=%q", upd.Name, upd.Description)
	}
	if upd.UpdatedAt.Before(p.UpdatedAt) {
		t.Fatalf("updated_at went backwards: %v -> %v", p.UpdatedAt, upd.UpdatedAt)
	}

	if _, err := d.UpdateProject(p.ID, ProjectPatch{Name: ptr("   ")}); !errors.Is(err, ErrProjectNameEmpty) {
		t.Fatalf("blank rename err=%v want ErrProjectNameEmpty", err)
	}
	if missing, err := d.UpdateProject(-1, ProjectPatch{Description: &desc}); err != nil || missing != nil {
		t.Fatalf("update unknown project = %+v, %v want nil, nil", missing, err)
	}
	if missing, err := d.GetProject(-1); err != nil || missing != nil {
		t.Fatalf("get unknown project = %+v, %v want nil, nil", missing, err)
	}
}

func TestProjectNameRules(t *testing.T) {
	d := openTestPG(t)
	if _, err := d.CreateProject("  ", "", ""); !errors.Is(err, ErrProjectNameEmpty) {
		t.Fatalf("blank create err=%v want ErrProjectNameEmpty", err)
	}
	if _, err := d.CreateProject("", "", ""); !errors.Is(err, ErrProjectNameEmpty) {
		t.Fatalf("empty create err=%v want ErrProjectNameEmpty", err)
	}

	first := newTestProject(t, d, "name")
	if _, err := d.CreateProject(strings.ToUpper(first.Name), "", ""); !errors.Is(err, ErrProjectNameDuplicate) {
		t.Fatalf("case-insensitive duplicate err=%v want ErrProjectNameDuplicate", err)
	}

	second := newTestProject(t, d, "name2")
	if _, err := d.UpdateProject(second.ID, ProjectPatch{Name: &first.Name}); !errors.Is(err, ErrProjectNameDuplicate) {
		t.Fatalf("rename onto existing err=%v want ErrProjectNameDuplicate", err)
	}
}

func TestActivateProjectKeepsExactlyOneActive(t *testing.T) {
	d := openTestPG(t)
	clearActiveProjects(t, d)

	a := newTestProject(t, d, "act-a")
	b := newTestProject(t, d, "act-b")

	got, err := d.ActivateProject(a.ID)
	if err != nil || got == nil || !got.Active {
		t.Fatalf("activate a: %v %+v", err, got)
	}
	if cur, err := d.ActiveProject(); err != nil || cur == nil || cur.ID != a.ID {
		t.Fatalf("active after a = %+v, %v", cur, err)
	}

	got, err = d.ActivateProject(b.ID)
	if err != nil || got == nil || !got.Active {
		t.Fatalf("activate b: %v %+v", err, got)
	}
	if cur, err := d.ActiveProject(); err != nil || cur == nil || cur.ID != b.ID {
		t.Fatalf("active after b = %+v, %v", cur, err)
	}
	if old, err := d.GetProject(a.ID); err != nil || old == nil || old.Active {
		t.Fatalf("a should be inactive: %+v, %v", old, err)
	}
	var active int
	if err := d.QueryRow(`SELECT count(*) FROM projects WHERE active`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 1 {
		t.Fatalf("active rows=%d want 1", active)
	}

	if missing, err := d.ActivateProject(-1); err != nil || missing != nil {
		t.Fatalf("activate unknown = %+v, %v want nil, nil", missing, err)
	}
}

func TestDeleteProjectRequiresSessionCount(t *testing.T) {
	d := openTestPG(t)
	p := newTestProject(t, d, "del")
	for i := 0; i < 2; i++ {
		if _, err := d.CreateProjectSession(p.ID, fmt.Sprintf("s%d", i), nil); err != nil {
			t.Fatal(err)
		}
	}

	var mismatch *ProjectSessionMismatch
	err := d.DeleteProject(p.ID, 0, 0)
	if !errors.As(err, &mismatch) || mismatch.Count != 2 {
		t.Fatalf("delete with 0 confirm err=%v want mismatch count 2", err)
	}
	if err.Error() != "project has 2 sessions" {
		t.Fatalf("mismatch message=%q", err.Error())
	}
	if err := d.DeleteProject(p.ID, 1, 0); !errors.As(err, &mismatch) || mismatch.Count != 2 {
		t.Fatalf("delete with 1 confirm err=%v want mismatch count 2", err)
	}
	if _, err := d.GetProject(p.ID); err != nil {
		t.Fatal(err)
	}

	if err := d.DeleteProject(p.ID, 2, 0); err != nil {
		t.Fatalf("delete with exact confirm: %v", err)
	}
	if got, err := d.GetProject(p.ID); err != nil || got != nil {
		t.Fatalf("deleted project still readable: %+v, %v", got, err)
	}
	if err := d.DeleteProject(p.ID, 0, 0); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("delete twice err=%v want ErrProjectNotFound", err)
	}
}

// TestDeleteProjectRequiresTaskCount is the 015 confirm_tasks guard: deleting a
// project with bound tasks needs the exact count, otherwise the caller sees
// ProjectTaskMismatch with the real count.
func TestDeleteProjectRequiresTaskCount(t *testing.T) {
	d := openTestPG(t)
	p := newTestProject(t, d, "del-tasks")
	t1, err := d.CreateTask("del-task-1", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	t2, err := d.CreateTask("del-task-2", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	for _, tk := range []*Task{t1, t2} {
		if _, err := d.Exec(`UPDATE tasks SET project_id=$1 WHERE id=$2`, p.ID, tk.ID); err != nil {
			t.Fatal(err)
		}
	}

	var taskMismatch *ProjectTaskMismatch
	if err := d.DeleteProject(p.ID, 0, 0); !errors.As(err, &taskMismatch) || taskMismatch.Count != 2 {
		t.Fatalf("delete without task confirm err=%v want ProjectTaskMismatch count 2", err)
	}
	if taskMismatch.Error() != "project has 2 tasks" {
		t.Fatalf("mismatch message=%q", taskMismatch.Error())
	}
	if err := d.DeleteProject(p.ID, 0, 1); !errors.As(err, &taskMismatch) || taskMismatch.Count != 2 {
		t.Fatalf("delete with wrong task confirm err=%v want mismatch count 2", err)
	}

	ov, err := d.ProjectOverviewCounts(p.ID)
	if err != nil || ov.TaskCount != 2 || ov.SessionCount != 0 || ov.Name != p.Name {
		t.Fatalf("overview %+v err=%v, want task_count 2 session_count 0", ov, err)
	}

	// Exact task confirm: the delete proceeds; tasks survive unbound (SET NULL).
	if err := d.DeleteProject(p.ID, 0, 2); err != nil {
		t.Fatalf("delete with exact task confirm: %v", err)
	}
	var orphan int
	if err := d.QueryRow(`SELECT count(*) FROM tasks WHERE id IN ($1,$2) AND project_id IS NULL`, t1.ID, t2.ID).Scan(&orphan); err != nil {
		t.Fatal(err)
	}
	if orphan != 2 {
		t.Fatalf("unbound tasks after delete=%d, want 2 (SET NULL)", orphan)
	}
	if _, err := d.ProjectOverviewCounts(p.ID); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("overview after delete err=%v want ErrProjectNotFound", err)
	}
}

func TestProjectSessionLifecycle(t *testing.T) {
	d := openTestPG(t)
	p := newTestProject(t, d, "sess")

	first, err := d.CreateProjectSession(p.ID, "  first  ", nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Title != "first" || first.ProjectID != p.ID {
		t.Fatalf("session=%+v", first)
	}
	if first.ClosedAt != nil || first.StartedAt.IsZero() {
		t.Fatalf("new session closed=%v started=%v", first.ClosedAt, first.StartedAt)
	}
	if string(first.ScopeSnapshot) != `{}` {
		t.Fatalf("empty snapshot=%s want {}", first.ScopeSnapshot)
	}

	snapshot := json.RawMessage(`{"task_id":7,"scope":[{"kind":"domain","value":"example.com"}]}`)
	second, err := d.CreateProjectSession(p.ID, "second", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	// jsonb reorders keys and adds spaces, so compare the decoded values.
	var gotSnap, wantSnap any
	if err := json.Unmarshal(second.ScopeSnapshot, &gotSnap); err != nil {
		t.Fatalf("snapshot is not JSON: %v (%s)", err, second.ScopeSnapshot)
	}
	if err := json.Unmarshal(snapshot, &wantSnap); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotSnap, wantSnap) {
		t.Fatalf("snapshot=%s want %s", second.ScopeSnapshot, snapshot)
	}

	list, err := d.ListProjectSessions(p.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("sessions=%d, %v want 2", len(list), err)
	}
	if list[0].ID != second.ID {
		t.Fatalf("newest first: got %d want %d", list[0].ID, second.ID)
	}

	fresh, err := d.GetProject(p.ID)
	if err != nil || fresh.SessionCount != 2 {
		t.Fatalf("session_count=%v, %v want 2", fresh, err)
	}

	closed, err := d.UpdateProjectSession(first.ID, ProjectSessionPatch{Close: true})
	if err != nil || closed == nil || closed.ClosedAt == nil {
		t.Fatalf("close: %v %+v", err, closed)
	}
	again, err := d.UpdateProjectSession(first.ID, ProjectSessionPatch{Close: true})
	if err != nil || again == nil || again.ClosedAt == nil {
		t.Fatalf("re-close: %v %+v", err, again)
	}
	if !closed.ClosedAt.Equal(*again.ClosedAt) {
		t.Fatalf("close re-stamped: %v -> %v", closed.ClosedAt, again.ClosedAt)
	}

	title, summary := "renamed", "wrapped up"
	patched, err := d.UpdateProjectSession(second.ID, ProjectSessionPatch{Title: &title, Summary: &summary})
	if err != nil || patched == nil || patched.Title != title || patched.Summary != summary {
		t.Fatalf("patch session: %v %+v", err, patched)
	}
	if patched.ClosedAt != nil {
		t.Fatalf("title patch closed the session: %v", patched.ClosedAt)
	}

	if missing, err := d.UpdateProjectSession(-1, ProjectSessionPatch{Close: true}); err != nil || missing != nil {
		t.Fatalf("patch unknown session = %+v, %v want nil, nil", missing, err)
	}
	if _, err := d.CreateProjectSession(-1, "", nil); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("create on unknown project err=%v want ErrProjectNotFound", err)
	}

	if ok, err := d.DeleteProjectSession(first.ID); err != nil || !ok {
		t.Fatalf("delete session = %v, %v want true, nil", ok, err)
	}
	if ok, err := d.DeleteProjectSession(first.ID); err != nil || ok {
		t.Fatalf("delete session twice = %v, %v want false, nil", ok, err)
	}
}

func TestProjectSessionSnapshotWithoutTask(t *testing.T) {
	d := openTestPG(t)
	for _, taskID := range []int64{0, -3} {
		if got := d.SessionScopeSnapshot(taskID); string(got) != `{}` {
			t.Fatalf("snapshot(%d)=%s want {}", taskID, got)
		}
	}
}

func ptr[T any](v T) *T { return &v }
