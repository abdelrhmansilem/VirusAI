package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// p4aHarness starts a server with an already-cancelled context (so no
// background loops survive the test) and returns a JSON-decoding request helper
// authorized with a signed token.
func p4aHarness(t *testing.T) (*Server, *Manager, func(method, path, body string) (int, map[string]any)) {
	t.Helper()
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	s.archiveWG.Wait()
	<-s.side.done
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		var out map[string]any
		if w.Body.Len() > 0 {
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatalf("%s %s: body is not JSON: %v (%s)", method, path, err, w.Body.String())
			}
		}
		return w.Code, out
	}
	return s, m, request
}

func p4aName(tag string) string {
	return fmt.Sprintf("p4a-%s-%d", tag, time.Now().UnixNano())
}

type p4aRequestFunc func(method, path, body string) (int, map[string]any)

// p4aClearActive frees idx_projects_one_active for the test and restores the
// previously active project afterwards.
func p4aClearActive(t *testing.T, m *Manager) {
	t.Helper()
	var prior int64
	if err := m.pg.QueryRow(`SELECT COALESCE((SELECT id FROM projects WHERE active LIMIT 1),0)`).Scan(&prior); err != nil {
		t.Fatalf("read active project: %v", err)
	}
	if _, err := m.pg.Exec(`UPDATE projects SET active=false WHERE active`); err != nil {
		t.Fatalf("clear active projects: %v", err)
	}
	t.Cleanup(func() {
		if prior > 0 {
			_, _ = m.pg.Exec(`UPDATE projects SET active=true WHERE id=$1`, prior)
		}
	})
}

// p4aNewProject creates a project through the API and deletes it at test end.
func p4aNewProject(t *testing.T, m *Manager, request p4aRequestFunc, tag string) (int64, map[string]any) {
	t.Helper()
	code, out := request(http.MethodPost, "/api/projects",
		fmt.Sprintf(`{"name":%q,"description":"p4a"}`, p4aName(tag)))
	if code != http.StatusOK {
		t.Fatalf("create project status=%d body=%v", code, out)
	}
	p, ok := out["project"].(map[string]any)
	if !ok {
		t.Fatalf("create project body=%v", out)
	}
	id := int64(p["id"].(float64))
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM projects WHERE id=$1`, id) })
	return id, p
}

func TestProjectsAPICRUD(t *testing.T) {
	_, m, request := p4aHarness(t)
	p4aClearActive(t, m)

	code, out := request(http.MethodGet, "/api/projects", "")
	if code != http.StatusOK {
		t.Fatalf("list status=%d body=%v", code, out)
	}
	if _, ok := out["projects"].([]any); !ok {
		t.Fatalf("list body=%v want a projects array", out)
	}

	id, project := p4aNewProject(t, m, request, "crud")
	name := project["name"].(string)
	if project["active"] != false || project["description"] != "p4a" {
		t.Fatalf("created project=%v", project)
	}
	if project["session_count"].(float64) != 0 || project["fact_count"].(float64) != 0 {
		t.Fatalf("created counts=%v", project)
	}

	code, out = request(http.MethodPost, "/api/projects", fmt.Sprintf(`{"name":%q}`, strings.ToUpper(name)))
	if code != http.StatusBadRequest || out["error"] != "project name already exists" {
		t.Fatalf("duplicate status=%d body=%v", code, out)
	}
	code, out = request(http.MethodPost, "/api/projects", `{"name":"   "}`)
	if code != http.StatusBadRequest || out["error"] != "name cannot be empty" {
		t.Fatalf("blank name status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodPost, "/api/projects", `{not json`); code != http.StatusBadRequest {
		t.Fatalf("bad json status=%d", code)
	}

	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d", id), "")
	if code != http.StatusOK || int64(out["project"].(map[string]any)["id"].(float64)) != id {
		t.Fatalf("get status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodGet, "/api/projects/abc", ""); code != http.StatusBadRequest {
		t.Fatalf("bad id status=%d", code)
	}
	if code, _ = request(http.MethodGet, "/api/projects/999999999", ""); code != http.StatusNotFound {
		t.Fatalf("missing project status=%d", code)
	}

	code, out = request(http.MethodPatch, fmt.Sprintf("/api/projects/%d", id), `{"description":"changed"}`)
	patch := out["project"].(map[string]any)
	if code != http.StatusOK || patch["description"] != "changed" || patch["name"] != name {
		t.Fatalf("patch status=%d body=%v", code, out)
	}
	code, out = request(http.MethodPatch, fmt.Sprintf("/api/projects/%d", id), `{"name":""}`)
	if code != http.StatusBadRequest || out["error"] != "name cannot be empty" {
		t.Fatalf("blank rename status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodPatch, "/api/projects/999999999", `{"description":"x"}`); code != http.StatusNotFound {
		t.Fatalf("patch missing status=%d", code)
	}
}

func TestProjectsAPIActivationAndDeleteGuard(t *testing.T) {
	_, m, request := p4aHarness(t)
	p4aClearActive(t, m)

	code, out := request(http.MethodGet, "/api/projects/active", "")
	if code != http.StatusOK || out["project"] != nil {
		t.Fatalf("no active project: status=%d body=%v", code, out)
	}

	aID, _ := p4aNewProject(t, m, request, "act-a")
	bID, _ := p4aNewProject(t, m, request, "act-b")

	code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/activate", aID), "")
	if code != http.StatusOK || out["project"].(map[string]any)["active"] != true {
		t.Fatalf("activate a status=%d body=%v", code, out)
	}
	code, out = request(http.MethodGet, "/api/projects/active", "")
	if int64(out["project"].(map[string]any)["id"].(float64)) != aID {
		t.Fatalf("active after a=%v", out)
	}

	code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/activate", bID), "")
	if code != http.StatusOK || out["project"].(map[string]any)["active"] != true {
		t.Fatalf("activate b status=%d body=%v", code, out)
	}
	code, out = request(http.MethodGet, "/api/projects/active", "")
	if int64(out["project"].(map[string]any)["id"].(float64)) != bID {
		t.Fatalf("active after b=%v", out)
	}
	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d", aID), "")
	if out["project"].(map[string]any)["active"] != false {
		t.Fatalf("a still active=%v", out)
	}
	if code, _ = request(http.MethodPost, "/api/projects/999999999/activate", ""); code != http.StatusNotFound {
		t.Fatalf("activate missing status=%d", code)
	}

	for i := 0; i < 2; i++ {
		code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/sessions", aID), fmt.Sprintf(`{"title":"s%d"}`, i))
		if code != http.StatusOK {
			t.Fatalf("create session status=%d body=%v", code, out)
		}
	}

	code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d", aID), "")
	if code != http.StatusConflict || out["error"] != "project has 2 sessions" || out["session_count"].(float64) != 2 {
		t.Fatalf("delete guard status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_sessions=abc", aID), ""); code != http.StatusBadRequest {
		t.Fatalf("bad confirm status=%d", code)
	}
	if code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_sessions=-1", aID), ""); code != http.StatusBadRequest {
		t.Fatalf("negative confirm status=%d body=%v", code, out)
	}
	code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_sessions=1", aID), "")
	if code != http.StatusConflict || out["session_count"].(float64) != 2 {
		t.Fatalf("wrong confirm status=%d body=%v", code, out)
	}

	code, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_sessions=2", aID), "")
	if code != http.StatusOK || out["deleted"] != true {
		t.Fatalf("delete status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodGet, fmt.Sprintf("/api/projects/%d", aID), ""); code != http.StatusNotFound {
		t.Fatalf("deleted project readable status=%d", code)
	}
	if _, out = request(http.MethodDelete, fmt.Sprintf("/api/projects/%d?confirm_sessions=0", aID), ""); out["error"] != "project not found" {
		t.Fatalf("delete twice body=%v", out)
	}
}

func TestProjectSessionsAPI(t *testing.T) {
	_, m, request := p4aHarness(t)
	// A shared dev DB restores the manager's active pointer to the newest
	// leftover task on Open; this test pins the no-active-task contract.
	{
		m.mu.Lock()
		m.active = ""
		m.mu.Unlock()
	}
	projectID, _ := p4aNewProject(t, m, request, "sess")

	// Empty body: no decode, snapshot {} because no task is active.
	code, out := request(http.MethodPost, fmt.Sprintf("/api/projects/%d/sessions", projectID), "")
	if code != http.StatusOK {
		t.Fatalf("empty session status=%d body=%v", code, out)
	}
	first := out["session"].(map[string]any)
	firstID := int64(first["id"].(float64))
	if first["title"] != "" || int64(first["project_id"].(float64)) != projectID {
		t.Fatalf("session=%v", first)
	}
	if first["closed_at"] != nil {
		t.Fatalf("new session closed: %v", first["closed_at"])
	}
	if snapshot, ok := first["scope_snapshot"].(map[string]any); !ok || len(snapshot) != 0 {
		t.Fatalf("snapshot=%v want {}", first["scope_snapshot"])
	}

	code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/sessions", projectID), `{"title":"  second  "}`)
	if code != http.StatusOK {
		t.Fatalf("titled session status=%d body=%v", code, out)
	}
	second := out["session"].(map[string]any)
	if second["title"] != "second" {
		t.Fatalf("title=%v want trimmed", second["title"])
	}
	secondID := int64(second["id"].(float64))

	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/sessions", projectID), "")
	list, _ := out["sessions"].([]any)
	if code != http.StatusOK || len(list) != 2 {
		t.Fatalf("sessions status=%d body=%v", code, out)
	}
	if int64(list[0].(map[string]any)["id"].(float64)) != secondID {
		t.Fatalf("newest first: %v", list)
	}

	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d", projectID), "")
	if count := out["project"].(map[string]any)["session_count"].(float64); count != 2 {
		t.Fatalf("session_count=%v want 2", count)
	}

	code, out = request(http.MethodPatch, fmt.Sprintf("/api/sessions/%d", firstID), `{"close":true}`)
	closed := out["session"].(map[string]any)["closed_at"]
	if code != http.StatusOK || closed == nil {
		t.Fatalf("close status=%d body=%v", code, out)
	}
	code, out = request(http.MethodPatch, fmt.Sprintf("/api/sessions/%d", firstID), `{"close":true}`)
	if again := out["session"].(map[string]any)["closed_at"]; code != http.StatusOK || again != closed {
		t.Fatalf("re-close status=%d closed_at %v -> %v", code, closed, again)
	}

	code, out = request(http.MethodPatch, fmt.Sprintf("/api/sessions/%d", secondID), `{"summary":"wrapped"}`)
	if code != http.StatusOK || out["session"].(map[string]any)["summary"] != "wrapped" {
		t.Fatalf("summary status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodPatch, "/api/sessions/abc", `{"close":true}`); code != http.StatusBadRequest {
		t.Fatalf("bad session id status=%d", code)
	}
	if code, _ = request(http.MethodPatch, "/api/sessions/999999999", `{"close":true}`); code != http.StatusNotFound {
		t.Fatalf("missing session status=%d", code)
	}
	if code, _ = request(http.MethodGet, "/api/projects/999999999/sessions", ""); code != http.StatusNotFound {
		t.Fatalf("sessions of missing project status=%d", code)
	}
	if code, _ = request(http.MethodPost, "/api/projects/999999999/sessions", ""); code != http.StatusNotFound {
		t.Fatalf("session on missing project status=%d", code)
	}

	if code, out = request(http.MethodDelete, fmt.Sprintf("/api/sessions/%d", firstID), ""); code != http.StatusOK || out["deleted"] != true {
		t.Fatalf("delete session status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodDelete, fmt.Sprintf("/api/sessions/%d", firstID), ""); code != http.StatusNotFound {
		t.Fatalf("delete session twice status=%d", code)
	}
}
