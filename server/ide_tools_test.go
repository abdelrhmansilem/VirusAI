package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/server/toolaudit"
	"github.com/abdelrhmansilem/virusai/server/tools_ide"
)

// ideEventRecorder captures the renderer-facing events emitted by the tools.
type ideEventRecorder struct {
	events []tools_ide.Event
}

func (r *ideEventRecorder) Emit(_ context.Context, ev tools_ide.Event) error {
	r.events = append(r.events, ev)
	return nil
}

// ideAuditWriter is a toolaudit.Writer that keeps records in memory.
type ideAuditWriter struct {
	records []toolaudit.Record
}

func (w *ideAuditWriter) WriteAudit(_ context.Context, r toolaudit.Record) error {
	w.records = append(w.records, r)
	return nil
}

func ideFindTool(tools []actool.CoreTool, name string) actool.CoreTool {
	for _, t := range tools {
		if t.Name() == name {
			return t
		}
	}
	return nil
}

// ideTestDeps wires Resolve to the real server safeJoin (package-level, so the
// test exercises the same containment logic the host wires via s.failClosedJoin).
func ideTestDeps(root string, rec *ideEventRecorder) tools_ide.Deps {
	d := tools_ide.Deps{
		Resolve: func(_ string, rel string) (string, error) { return safeJoin(root, rel) },
		TaskID:  func(context.Context) string { return "42" },
	}
	if rec != nil {
		d.Emit = rec.Emit
	}
	return d
}

func ideArgs(t *testing.T, path string) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]any{"path": path})
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	return b
}

func TestIDEToolNames(t *testing.T) {
	tools := tools_ide.Tools(ideTestDeps(t.TempDir(), nil))
	if len(tools) != 2 {
		t.Fatalf("tools=%d want exactly 2", len(tools))
	}
	for _, name := range []string{"ide_open_file", "ide_show_diff"} {
		if ideFindTool(tools, name) == nil {
			t.Fatalf("missing tool %q", name)
		}
	}
}

// US5 acceptance 1: a path outside the root is refused with the canonical body
// for BOTH tools, and no renderer event is emitted.
func TestIDEOutsideRootRefused(t *testing.T) {
	root := t.TempDir()
	rec := &ideEventRecorder{}
	tools := tools_ide.Tools(ideTestDeps(root, rec))
	badPaths := []string{"../outside.txt", "/etc/passwd", `C:\Windows\win.ini`, `..\..\secret`}
	for _, name := range []string{"ide_open_file", "ide_show_diff"} {
		tool := ideFindTool(tools, name)
		if tool == nil {
			t.Fatalf("%s not registered", name)
		}
		for _, bad := range badPaths {
			res, err := tool.Call(context.Background(), ideArgs(t, bad), nil)
			if err != nil {
				t.Fatalf("%s(%q) returned transport error: %v", name, bad, err)
			}
			if !res.IsError {
				t.Fatalf("%s accepted outside-root path %q", name, bad)
			}
			if got := res.Flatten(); !strings.Contains(got, tools_ide.EscapeMessage) {
				t.Fatalf("%s(%q) body=%q, want canonical %q", name, bad, got, tools_ide.EscapeMessage)
			}
		}
	}
	if len(rec.events) != 0 {
		t.Fatalf("emitted %d events for refused paths: %+v", len(rec.events), rec.events)
	}
}

// US5 acceptance 2: after an edit, ide_show_diff emits a diff-open event whose
// path is the absolute root-resolved path and whose task id is the run's task.
func TestIDEShowDiffEmitsEvent(t *testing.T) {
	root := t.TempDir()
	rel := "src/edited.go"
	abs := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("after"), 0o644); err != nil { // the edit
		t.Fatal(err)
	}

	rec := &ideEventRecorder{}
	tool := ideFindTool(tools_ide.Tools(ideTestDeps(root, rec)), "ide_show_diff")
	res, err := tool.Call(context.Background(), ideArgs(t, rel), nil)
	if err != nil || res.IsError {
		t.Fatalf("ide_show_diff: res=%q err=%v", res.Flatten(), err)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events=%d want 1: %+v", len(rec.events), rec.events)
	}
	ev := rec.events[0]
	if ev.Action != tools_ide.ActionDiff || ev.Tool != "ide_show_diff" ||
		ev.Path != abs || ev.RawPath != rel || ev.TaskID != "42" {
		t.Fatalf("event=%+v want action=diff tool=ide_show_diff path=%q raw=%q task=42", ev, abs, rel)
	}
	if !filepath.IsAbs(ev.Path) {
		t.Fatalf("event path is not absolute: %q", ev.Path)
	}
}

func TestIDEOpenFileEmitsEvent(t *testing.T) {
	root := t.TempDir()
	rel := "notes/scope.md"
	abs := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("scope"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := &ideEventRecorder{}
	tool := ideFindTool(tools_ide.Tools(ideTestDeps(root, rec)), "ide_open_file")
	res, err := tool.Call(context.Background(), ideArgs(t, rel), nil)
	if err != nil || res.IsError {
		t.Fatalf("ide_open_file: res=%q err=%v", res.Flatten(), err)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events=%d want 1: %+v", len(rec.events), rec.events)
	}
	ev := rec.events[0]
	if ev.Action != tools_ide.ActionOpen || ev.Tool != "ide_open_file" || ev.Path != abs || ev.TaskID != "42" {
		t.Fatalf("event=%+v want action=open tool=ide_open_file path=%q task=42", ev, abs)
	}
}

// FR-010: once wired through toolaudit.Wrap exactly like the host does, each
// call writes exactly one audit row with actor=model and the run's task id.
func TestIDEToolAuditOneRowPerCall(t *testing.T) {
	root := t.TempDir()
	rel := "a.txt"
	if err := os.WriteFile(filepath.Join(root, rel), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	deps := ideTestDeps(root, &ideEventRecorder{})
	writer := &ideAuditWriter{}
	audit := toolaudit.Deps{
		Actor:  "model",
		TaskID: func(context.Context) string { return "42" },
		Writer: writer,
	}
	for _, name := range []string{"ide_open_file", "ide_show_diff"} {
		base := ideFindTool(tools_ide.Tools(deps), name)
		if base == nil {
			t.Fatalf("%s not registered", name)
		}
		res, err := toolaudit.Wrap(base, audit).Call(context.Background(), ideArgs(t, rel), nil)
		if err != nil || res.IsError {
			t.Fatalf("%s: res=%q err=%v", name, res.Flatten(), err)
		}
	}
	if len(writer.records) != 2 {
		t.Fatalf("audit rows=%d want 2 (one per call)", len(writer.records))
	}
	seen := map[string]bool{}
	for _, r := range writer.records {
		if r.Actor != "model" || r.TaskID != "42" || r.Target != rel || r.Outcome != "success" {
			t.Fatalf("audit row=%+v", r)
		}
		seen[r.Tool] = true
	}
	if !seen["ide_open_file"] || !seen["ide_show_diff"] {
		t.Fatalf("audit rows missing a tool: %v", seen)
	}
}
