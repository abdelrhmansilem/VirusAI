package server

// 023 T032 / issue 7: the workspace file API must not serve the engine's own
// directory. Listing hid those entries; every other surface served them by path.

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// engineInternalFixture gives a server whose workspace root is the engine dir
// (no project configured) with one file in each internal entry.
func engineInternalFixture(t *testing.T) (*Server, string, func(method, path, body string) (int, map[string]any)) {
	t.Helper()
	s, m, request := p4aHarness(t)
	prev, _ := m.pg.ActiveProject()
	if prev != nil {
		t.Cleanup(func() { _, _ = m.pg.ActivateProject(prev.ID) })
	}
	root := s.wsRootDir()
	for _, rel := range []string{"keys/app.key", "bridge.json", "pg/data/postgresql.conf", "traffic/x.db"} {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// One ordinary file that must keep working.
	if err := os.WriteFile(filepath.Join(root, "notes.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, root, request
}

func TestWorkspaceRefusesEngineInternalsOnEverySurface(t *testing.T) {
	_, dir, request := engineInternalFixture(t)

	// read, download, write, mkdir, delete and list of an internal path are all
	// refused with the same named message, not a 404 that would read as "absent".
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/workspace/read?path=keys/app.key", ""},
		{http.MethodGet, "/api/workspace/download?path=bridge.json", ""},
		{http.MethodGet, "/api/workspace/list?path=pg/data", ""},
		{http.MethodPost, "/api/workspace/write", `{"path":"keys/other.key","content":"x"}`},
		{http.MethodPost, "/api/workspace/mkdir", `{"path":"userdata/sub"}`},
		{http.MethodDelete, "/api/workspace/delete?path=traffic/x.db", ""},
		{http.MethodPost, "/api/workspace/upload?path=keys", ""},
	} {
		code, out := request(tc.method, tc.path, tc.body)
		if code != http.StatusForbidden {
			t.Fatalf("%s %s: code=%d, want 403: %v", tc.method, tc.path, code, out)
		}
		if msg, _ := out["error"].(string); !strings.Contains(msg, "engine's own directory") {
			t.Fatalf("%s %s: refusal is not the named one: %v", tc.method, tc.path, out)
		}
	}

	// The internal files are untouched: a refusal must not delete or truncate
	// anything on the way to saying no.
	for _, rel := range []string{"keys/app.key", "bridge.json", "pg/data/postgresql.conf", "traffic/x.db"} {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || string(body) != "secret" {
			t.Fatalf("%s was changed or removed by a refused request: %v", rel, err)
		}
	}
}

func TestWorkspaceStillServesOrdinaryFiles(t *testing.T) {
	_, _, request := engineInternalFixture(t)
	if code, out := request(http.MethodGet, "/api/workspace/read?path=notes.md", ""); code != http.StatusOK {
		t.Fatalf("an ordinary file was refused: code=%d out=%v", code, out)
	}
	if code, out := request(http.MethodPost, "/api/workspace/write", `{"path":"reports/a.md","content":"x"}`); code != http.StatusOK {
		t.Fatalf("writing an ordinary file was refused: code=%d out=%v", code, out)
	}
}

// A project root is the user's own directory: a folder named "keys" in it is
// theirs, and the guard must not touch it.
func TestWorkspaceProjectRootIsNotFiltered(t *testing.T) {
	s, m, request := p4aHarness(t)
	prev, _ := m.pg.ActiveProject()
	t.Cleanup(func() {
		if prev != nil {
			_, _ = m.pg.ActivateProject(prev.ID)
		}
	})
	root := t.TempDir()
	p, err := m.pg.CreateProject("023-ws-internal-"+t.Name(), "fixture", root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM projects WHERE id=$1`, p.ID) })
	if _, err := m.pg.ActivateProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.workspaceRootFor(""); got.Source != SourceProject {
		t.Fatalf("root source = %q, want project", got.Source)
	}
	if err := os.MkdirAll(filepath.Join(root, "keys"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keys", "my-notes.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := request(http.MethodGet, fmt.Sprintf("/api/workspace/read?path=%s", "keys/my-notes.txt"), "")
	if code != http.StatusOK {
		t.Fatalf("a project's own keys/ folder was refused: code=%d out=%v", code, out)
	}
}

// The upload guard has two branches: the target directory, and each
// destination name. A file named bridge.json uploaded into the root would land
// on the bridge file itself, so the per-name branch is checked here on its own.
func TestWorkspaceUploadRefusesAnInternalDestinationName(t *testing.T) {
	s, root, _ := engineInternalFixture(t)
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	upload := func(name string) (int, string) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("overwritten")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/api/workspace/upload?path=", &body)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, r)
		return rec.Code, rec.Body.String()
	}

	// A normal name still uploads.
	if code, out := upload("report.md"); code != http.StatusOK || !strings.Contains(out, `"uploaded":1`) {
		t.Fatalf("a normal upload failed: code=%d out=%s", code, out)
	}
	// An internal name is skipped, and the bridge file keeps its bytes.
	if code, out := upload("bridge.json"); code != http.StatusOK || !strings.Contains(out, `"uploaded":0`) {
		t.Fatalf("bridge.json upload: code=%d out=%s", code, out)
	}
	got, err := os.ReadFile(filepath.Join(root, "bridge.json"))
	if err != nil || string(got) != "secret" {
		t.Fatalf("the bridge file was overwritten: %q err=%v", got, err)
	}
}
