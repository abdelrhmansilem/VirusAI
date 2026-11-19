package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

const sentinel = "SENTINEL-014-SAME-ABSOLUTE-PATH"

func fsTestDeps(root string) tools_fs.Deps {
	return tools_fs.Deps{
		Resolve: func(_, rel string) (string, error) { return safeJoin(root, rel) },
		Root:    func(string) string { return root },
	}
}

func findTool(tools []actool.CoreTool, name string) actool.CoreTool {
	for _, t := range tools {
		if t.Name() == name {
			return t
		}
	}
	return nil
}

// TestFSToolsSentinelSamePath is SC-001: fs_read, Bash and GET /api/workspace/read
// all see the same sentinel through the same absolute root.
func TestFSToolsSentinelSamePath(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes", "scope.md"), []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}

	tools := tools_fs.Tools(fsTestDeps(root))
	readTool := findTool(tools, "fs_read")
	if readTool == nil {
		t.Fatal("fs_read not registered")
	}
	res, err := readTool.Call(context.Background(), json.RawMessage(`{"path":"notes/scope.md"}`), nil)
	if err != nil || !strings.Contains(res.Flatten(), sentinel) {
		t.Fatalf("fs_read: res=%q err=%v", res.Flatten(), err)
	}

	// Keep the existing SDK Bash tool; only its working dir changes.
	bash := actool.NewBash()
	command := "cat notes/scope.md"
	if runtime.GOOS == "windows" {
		command = "Get-Content -Raw notes/scope.md"
	}
	args, _ := json.Marshal(map[string]any{"command": command})
	bashRes, err := bash.Call(context.Background(), args, &actool.ToolContext{WorkingDir: root})
	if err != nil || !strings.Contains(bashRes.Flatten(), sentinel) {
		t.Fatalf("Bash cwd: res=%q err=%v", bashRes.Flatten(), err)
	}

	// HTTP surface (re-rooted by 015; in this test m.dir == resolved root).
	s := &Server{m: &Manager{dir: root}}
	w := httptest.NewRecorder()
	s.wsRead(w, httptest.NewRequest("GET", "/api/workspace/read?path=notes/scope.md", nil))
	if !strings.Contains(w.Body.String(), sentinel) {
		t.Fatalf("workspace/read body=%q", w.Body.String())
	}
	wr := httptest.NewRecorder()
	s.wsRoot(wr, httptest.NewRequest("GET", "/api/workspace/root", nil))
	var rootBody map[string]any
	_ = json.Unmarshal(wr.Body.Bytes(), &rootBody)
	if !sameWorkspacePath(rootBody["path"].(string), root) {
		t.Fatalf("workspace/root path=%v want %s", rootBody["path"], root)
	}
}

// TestFSToolsEscapePayloads: every fs_* tool refuses the 8 payloads with the
// single 015 error body. Symlink case is skipped if the host cannot create one.
func TestFSToolsEscapePayloads(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	linked := makeEscapeLink(t, outside, filepath.Join(root, "escape-link"))

	payloads := []struct {
		name string
		rel  string
	}{
		{"absolute unix", "/etc/passwd"},
		{"absolute windows", `C:\Windows\win.ini`},
		{"parent", "../outside"},
		{"nested parent", "a/../../outside"},
		{"device question", `\\?\C:\x`},
		{"device dot", `\\.\pipe\x`},
		{"symlink", filepath.Join("escape-link", "secret.txt")},
		{"encoded", "..%2foutside"},
		{"nul", "a\x00b"},
	}
	tools := tools_fs.Tools(fsTestDeps(root))
	for _, name := range []string{"fs_list", "fs_read", "fs_grep", "fs_glob", "fs_write", "fs_edit"} {
		tool := findTool(tools, name)
		if tool == nil {
			t.Fatalf("%s not registered", name)
		}
		for _, p := range payloads {
			t.Run(name+"/"+p.name, func(t *testing.T) {
				if p.name == "symlink" && !linked {
					t.Skip("no symlink/junction support on this host")
				}
				args := escapeArgs(name, p.rel)
				res, err := tool.Call(context.Background(), args, nil)
				if err != nil {
					t.Fatalf("unexpected Go error: %v", err)
				}
				if !res.IsError || !strings.Contains(res.Flatten(), tools_fs.EscapeMessage) {
					t.Fatalf("res.IsError=%v body=%q", res.IsError, res.Flatten())
				}
			})
		}
	}
}

func escapeArgs(tool, rel string) json.RawMessage {
	switch tool {
	case "fs_read", "fs_write":
		b, _ := json.Marshal(map[string]any{"path": rel, "content": "x"})
		return b
	case "fs_edit":
		b, _ := json.Marshal(map[string]any{"path": rel, "old_string": "a", "new_string": "b"})
		return b
	case "fs_grep":
		b, _ := json.Marshal(map[string]any{"path": rel, "pattern": "x"})
		return b
	default:
		b, _ := json.Marshal(map[string]any{"path": rel})
		return b
	}
}

// TestFSToolsRoundTrip exercises write/edit/grep/glob/list inside the root.
func TestFSToolsRoundTrip(t *testing.T) {
	root := t.TempDir()
	tools := tools_fs.Tools(fsTestDeps(root))
	call := func(name string, m map[string]any) string {
		t.Helper()
		tool := findTool(tools, name)
		if tool == nil {
			t.Fatalf("%s not registered", name)
		}
		b, _ := json.Marshal(m)
		res, err := tool.Call(context.Background(), b, nil)
		if err != nil || res.IsError {
			t.Fatalf("%s: res=%q err=%v", name, res.Flatten(), err)
		}
		return res.Flatten()
	}

	if out := call("fs_write", map[string]any{"path": "src/app.go", "content": "package main\n// NEEDLE\n"}); !strings.Contains(out, "bytes") {
		t.Fatalf("fs_write result: %q", out)
	}
	if out := call("fs_edit", map[string]any{"path": "src/app.go", "old_string": "NEEDLE", "new_string": "CHANGED"}); !strings.Contains(out, "replacement") {
		t.Fatalf("fs_edit result: %q", out)
	}
	if out := call("fs_grep", map[string]any{"path": ".", "pattern": "CHANGED"}); !strings.Contains(out, "src/app.go") {
		t.Fatalf("fs_grep result: %q", out)
	}
	if out := call("fs_glob", map[string]any{"pattern": "*.go"}); !strings.Contains(out, "app.go") {
		t.Fatalf("fs_glob result: %q", out)
	}
	if out := call("fs_list", map[string]any{"path": "src"}); !strings.Contains(out, "app.go") {
		t.Fatalf("fs_list result: %q", out)
	}
}
