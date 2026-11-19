package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/server/toolaudit"
	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

type fakeAppender struct {
	rows []db.Activity
	fail bool
}

func (f *fakeAppender) AppendActivity(a db.Activity) (int64, error) {
	if f.fail {
		return 0, context.DeadlineExceeded
	}
	f.rows = append(f.rows, a)
	return int64(len(f.rows)), nil
}

func auditedFSTool(t *testing.T, root string, fake *fakeAppender, logs *[]string) actool.CoreTool {
	t.Helper()
	base := findTool(tools_fs.Tools(fsTestDeps(root)), "fs_write")
	if base == nil {
		t.Fatal("fs_write not registered")
	}
	deps := toolaudit.Deps{
		Actor:  "model",
		TaskID: func(context.Context) string { return "77" },
		Writer: toolaudit.NewDBWriter(fake),
	}
	if logs != nil {
		deps.Log = func(format string, args ...any) {
			*logs = append(*logs, format)
		}
	}
	return toolaudit.Wrap(base, deps)
}

func TestToolAuditOneRowPerCall(t *testing.T) {
	root := t.TempDir()
	fake := &fakeAppender{}
	tool := auditedFSTool(t, root, fake, nil)
	args, _ := json.Marshal(map[string]any{"path": "notes/scope.md", "content": "hello-world"})
	for i := 0; i < 2; i++ {
		res, err := tool.Call(context.Background(), args, nil)
		if err != nil || res.IsError {
			t.Fatalf("call %d: res=%q err=%v", i, res.Flatten(), err)
		}
	}
	if len(fake.rows) != 2 {
		t.Fatalf("rows=%d want 2 (one per call)", len(fake.rows))
	}
	row := fake.rows[0]
	if row.Tool != "fs_write" || row.Summary != "notes/scope.md" {
		t.Fatalf("row tool/summary = %q/%q", row.Tool, row.Summary)
	}
	if !strings.Contains(row.Detail, "11 bytes") {
		t.Fatalf("row detail = %q, want byte count", row.Detail)
	}
	var meta map[string]any
	_ = json.Unmarshal(row.Metadata, &meta)
	if meta["task_id"] != "77" || meta["actor"] != "model" || meta["outcome"] != "success" {
		t.Fatalf("metadata = %v", meta)
	}
	if _, ok := meta["duration_ms"]; !ok {
		t.Fatalf("metadata missing duration_ms: %v", meta)
	}
}

func TestToolAuditFailedWriteLogsButDoesNotFailTool(t *testing.T) {
	root := t.TempDir()
	fake := &fakeAppender{fail: true}
	var logs []string
	tool := auditedFSTool(t, root, fake, &logs)
	args, _ := json.Marshal(map[string]any{"path": "ok.txt", "content": "still works"})
	res, err := tool.Call(context.Background(), args, nil)
	if err != nil || res.IsError {
		t.Fatalf("tool failed because audit failed: res=%q err=%v", res.Flatten(), err)
	}
	if !strings.Contains(res.Flatten(), "ok.txt") {
		t.Fatalf("unexpected tool result: %q", res.Flatten())
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "[toolaudit] write failed") {
		t.Fatalf("expected one loud audit log, got %v", logs)
	}
}

func TestToolAuditRecordsErrorOutcome(t *testing.T) {
	root := t.TempDir()
	fake := &fakeAppender{}
	base := findTool(tools_fs.Tools(fsTestDeps(root)), "fs_read")
	tool := toolaudit.Wrap(base, toolaudit.Deps{
		Actor:  "model",
		Writer: toolaudit.NewDBWriter(fake),
	})
	args, _ := json.Marshal(map[string]any{"path": "missing.txt"})
	res, _ := tool.Call(context.Background(), args, nil)
	if !res.IsError {
		t.Fatal("precondition: fs_read of missing file should be a tool error")
	}
	if len(fake.rows) != 1 || !fake.rows[0].IsError {
		t.Fatalf("rows=%+v", fake.rows)
	}
	var meta map[string]any
	_ = json.Unmarshal(fake.rows[0].Metadata, &meta)
	if meta["outcome"] != "error" || meta["error_code"] == "" {
		t.Fatalf("metadata = %v", meta)
	}
}
