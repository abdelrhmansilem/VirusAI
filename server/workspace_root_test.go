package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

// TestSafeJoinEscapePayloads covers the 8 escape payloads from P-01 / 015 SC-005.
func TestSafeJoinEscapePayloads(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A symlink/junction that points outside the root.
	link := filepath.Join(root, "escape-link")
	linked := makeEscapeLink(t, outside, link)

	cases := []struct {
		name string
		rel  string
	}{
		{"absolute unix", "/etc/passwd"},
		{"absolute windows", `C:\Windows\win.ini`},
		{"parent", "../outside"},
		{"nested parent", "a/../../outside"},
		{"backslash parent", `..\..\outside`},
		{"backslash nested parent", `notes\..\..\outside`},
		{"absolute backslash", `\etc\passwd`},
		{"encoded backslash traversal", `..%5c..%5coutside`},
		{"device prefix question", `\\?\C:\x`},
		{"device prefix dot", `\\.\pipe\x`},
		{"symlink escape", filepath.Join("escape-link", "secret.txt")},
		{"encoded traversal", "..%2foutside"},
		{"nul byte", "notes\x00/scope.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "symlink escape" && !linked {
				t.Skip("could not create a symlink/junction on this host")
			}
			got, err := safeJoin(root, tc.rel)
			if err == nil {
				t.Fatalf("safeJoin(%q) = %q, want refusal", tc.rel, got)
			}
			if !strings.Contains(err.Error(), tools_fs.EscapeMessage) {
				t.Fatalf("error = %q, want canonical escape message", err.Error())
			}
		})
	}
}

func makeEscapeLink(t *testing.T, target, link string) bool {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return true
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
		if out, err := cmd.CombinedOutput(); err == nil {
			return true
		} else {
			t.Logf("mklink /J failed: %v (%s)", err, out)
		}
	}
	return false
}

// TestValidRelativeSeparatorSpellings pins the cross-platform contract: a path
// spelled with Windows separators is validated as a path on every OS, so a
// Windows-style traversal cannot pass the gate as an ordinary filename on
// Linux, while a literal filename that merely contains a backslash stays
// usable where backslash is not a separator.
func TestValidRelativeSeparatorSpellings(t *testing.T) {
	refused := []string{
		`..\..\secret`,
		`..\secret`,
		`notes\..\..\outside`,
		`\etc\passwd`,
		`C:\Windows\win.ini`,
		`..\..%2fsecret`,
	}
	for _, p := range refused {
		if validRelative(p) {
			t.Errorf("validRelative(%q) = true, want refusal", p)
		}
	}
	allowed := []string{"notes/scope.md", ".", "notes/img/1.png"}
	if runtime.GOOS != "windows" {
		// On Linux/macOS a backslash is an ordinary filename byte, so a name
		// that merely contains one must not be refused.
		allowed = append(allowed, `notes\scope.md`)
	}
	for _, p := range allowed {
		if !validRelative(p) {
			t.Errorf("validRelative(%q) = false, want allowed", p)
		}
	}
}

func TestSafeJoinAllowsInside(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := safeJoin(root, "notes/scope.md")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.Abs(filepath.Join(root, "notes", "scope.md"))
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// "." is the root itself and must be allowed (fs_list default).
	if _, err := safeJoin(root, "."); err != nil {
		t.Fatalf("root path refused: %v", err)
	}
}

// TestWorkspaceRootFallbackNoDB exercises task → engine fallback without PG.
func TestWorkspaceRootFallbackNoDB(t *testing.T) {
	root := t.TempDir()
	s := &Server{m: &Manager{dir: root}}

	got := s.workspaceRootFor("")
	if got.Source != SourceEngine || !sameWorkspacePath(got.Path, filepath.Join(root, "workspace")) {
		t.Fatalf("no task: got %+v, want engine=%s", got, filepath.Join(root, "workspace"))
	}

	got = s.workspaceRootFor("42")
	if got.Source != SourceTask || !strings.Contains(filepath.ToSlash(got.Path), "/tasks/42") {
		t.Fatalf("with task: got %+v, want task work dir", got)
	}
}

// TestWorkspaceRootHTTP verifies GET /api/workspace/root reports the chosen root.
// TestBashCwdDecorator proves the SDK Bash tool's ToolContext.WorkingDir is
// replaced with the resolver's root, while its handler and result pass through.
func TestBashCwdDecorator(t *testing.T) {
	root := t.TempDir()
	s := &Server{m: &Manager{dir: root}}
	var got string
	fake := actool.Build(actool.Spec{
		Name: "Bash",
		Run: func(_ context.Context, _ json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
			if tc != nil {
				got = tc.WorkingDir
			}
			return actool.Text("ok"), nil
		},
	})
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: 0})
	res, err := s.bashWithWorkspaceRoot(fake).Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("call: res=%q err=%v", res.Flatten(), err)
	}
	if !sameWorkspacePath(got, filepath.Join(root, "workspace")) {
		t.Fatalf("Bash cwd = %q, want resolved root %q", got, root)
	}
}

func TestWorkspaceRootHTTP(t *testing.T) {
	root := t.TempDir()
	s := &Server{m: &Manager{dir: root}}
	r := httptest.NewRequest("GET", "/api/workspace/root?task_id=", nil)
	w := httptest.NewRecorder()
	s.wsRoot(w, r)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["source"] != SourceEngine || !sameWorkspacePath(out["path"].(string), filepath.Join(root, "workspace")) {
		t.Fatalf("body %v", out)
	}
}

func sameWorkspacePath(a, b string) bool {
	norm := func(p string) string {
		abs, err := filepath.Abs(p)
		if err != nil {
			return filepath.Clean(p)
		}
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			return real
		}
		return abs
	}
	return norm(a) == norm(b)
}

// TestWorkspaceRootProjectResolutionPG covers project → project-missing → empty
// fallback. Runs only with a configured database.
func TestWorkspaceRootProjectResolutionPG(t *testing.T) {
	skipWithoutDSN(t)
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	s := &Server{m: m}

	prev, _ := m.pg.ActiveProject()
	t.Cleanup(func() {
		if prev != nil {
			_, _ = m.pg.ActivateProject(prev.ID)
		}
		// best effort: deactivate the fixture so no active project is left behind
	})

	existing := t.TempDir()
	p, err := m.pg.CreateProject("014-root-fixture-"+t.Name(), "resolver fixture", existing)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		rows, _ := m.pg.Query(`SELECT id FROM projects WHERE name LIKE '014-root-fixture-%'`)
		var ids []int64
		for rows.Next() {
			var id int64
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			_, _ = m.pg.Exec(`DELETE FROM projects WHERE id=$1`, id)
		}
	})
	if _, err := m.pg.ActivateProject(p.ID); err != nil {
		t.Fatal(err)
	}

	got := s.workspaceRootFor("")
	if got.Source != SourceProject || !sameWorkspacePath(got.Path, existing) {
		t.Fatalf("project root: got %+v", got)
	}

	missing := filepath.Join(t.TempDir(), "gone")
	if _, err := m.pg.UpdateProject(p.ID, db.ProjectPatch{WorkspaceRoot: &missing}); err != nil {
		t.Fatal(err)
	}
	got = s.workspaceRootFor("")
	if got.Source != SourceProjectMissing {
		t.Fatalf("missing project root: got %+v, want project-missing", got)
	}

	empty := ""
	if _, err := m.pg.UpdateProject(p.ID, db.ProjectPatch{WorkspaceRoot: &empty}); err != nil {
		t.Fatal(err)
	}
	got = s.workspaceRootFor("")
	if got.Source != SourceEngine && got.Source != SourceTask {
		t.Fatalf("empty project root: got %+v, want fallback", got)
	}
}
