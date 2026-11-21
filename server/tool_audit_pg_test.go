package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
)

// TestActivityCoverage100PercentPG proves phase-014 SC-004 / FR-010 against a
// LIVE PostgreSQL: every wrapped tool call in a scripted sequence produces
// exactly one activity row, driven through the production
// serverToolAuditWriter -> toolaudit.DBWriter -> task.Store.AppendActivity path.
//
// The existing fakeAppender tests already prove one-row-per-call against an
// in-memory sink (and that a failed write logs but does not fail the tool).
// This test adds the missing LIVE table-count assertion and reports the
// coverage ratio. Skipped when no DSN is configured.
func TestActivityCoverage100PercentPG(t *testing.T) {
	skipWithoutDSN(t)

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	s := &Server{m: m}

	task, err := m.CreateTask("014-activity-coverage-PG", "prove 100% activity coverage", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	expID := task.Store.ID()
	t.Cleanup(func() {
		_, _ = m.pg.Exec(`DELETE FROM activity WHERE exploration_id=$1`, expID)
		_, _ = m.DeleteTask(task.ID, DeleteTaskOptions{})
	})

	tid, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: tid, ExplorationID: expID})

	// The fallback workspace root (m.dir/tasks/<id>) must exist before safeJoin
	// resolves it, otherwise its Windows symlink-containment check compares a
	// non-existent short path against the resolved temp dir and refuses writes.
	rootDir := filepath.Join(m.dir, "tasks", task.ID)
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Tools from the REAL production builder (s.fsTools wraps every tool with
	// serverToolAuditWriter). This is the same path agent runs take, not a fake.
	tools := s.fsTools()
	readTool := findTool(tools, "fs_read")
	writeTool := findTool(tools, "fs_write")
	listTool := findTool(tools, "fs_list")
	if readTool == nil || writeTool == nil || listTool == nil {
		t.Fatal("fs_read / fs_write / fs_list missing from s.fsTools() builder")
	}

	// Scripted sequence: at least one read-only tool (fs_read, fs_list) and at
	// least one target-touching tool (fs_write), via their real builder.
	steps := []struct {
		tool actool.CoreTool
		name string
		in   map[string]any
	}{
		{writeTool, "fs_write", map[string]any{"path": "notes/scope.md", "content": "hello-014"}},
		{readTool, "fs_read", map[string]any{"path": "notes/scope.md"}},
		{listTool, "fs_list", map[string]any{"path": "notes"}},
		{writeTool, "fs_write", map[string]any{"path": "notes/second.md", "content": "second-014"}},
		{readTool, "fs_read", map[string]any{"path": "notes/second.md"}},
	}
	n := len(steps)

	// Observe the real activity table shape (for evidence, not an assertion).
	if colRows, cerr := m.pg.Query(`SELECT column_name FROM information_schema.columns WHERE table_name='activity' ORDER BY ordinal_position`); cerr == nil {
		var cols []string
		for colRows.Next() {
			var c string
			_ = colRows.Scan(&c)
			cols = append(cols, c)
		}
		colRows.Close()
		t.Logf("activity columns observed: %v", cols)
	}

	var beforeMax int64
	if err := m.pg.QueryRow(`SELECT COALESCE(MAX(id),0) FROM activity WHERE exploration_id=$1`, expID).Scan(&beforeMax); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := m.pg.QueryRow(`SELECT COUNT(*) FROM activity WHERE exploration_id=$1`, expID).Scan(&before); err != nil {
		t.Fatal(err)
	}

	wantTools := make([]string, 0, n)
	for _, st := range steps {
		args, _ := json.Marshal(st.in)
		res, err := st.tool.Call(ctx, args, nil)
		if err != nil || res.IsError {
			t.Fatalf("%s call failed: res=%q err=%v", st.name, res.Flatten(), err)
		}
		wantTools = append(wantTools, st.name)
	}

	var after int
	if err := m.pg.QueryRow(`SELECT COUNT(*) FROM activity WHERE exploration_id=$1`, expID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if delta := after - before; delta != n {
		t.Fatalf("activity delta=%d want %d (before=%d after=%d)", delta, n, before, after)
	}

	// Read back exactly the new rows and verify every one of them.
	rows, err := m.pg.Query(`SELECT id, tool, worker, kind, COALESCE(metadata->>'actor',''), COALESCE(metadata->>'task_id',''), COALESCE(metadata->>'outcome','')
		FROM activity WHERE exploration_id=$1 AND id>$2 ORDER BY id`, expID, beforeMax)
	if err != nil {
		t.Fatal(err)
	}
	type gotRow struct {
		id                                         int64
		tool, worker, kind, actor, taskID, outcome string
	}
	var got []gotRow
	for rows.Next() {
		var g gotRow
		if err := rows.Scan(&g.id, &g.tool, &g.worker, &g.kind, &g.actor, &g.taskID, &g.outcome); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		got = append(got, g)
	}
	rows.Close()
	if len(got) != n {
		t.Fatalf("new activity rows=%d want %d", len(got), n)
	}

	// SC-004: 100% of target-touching (and read-only) tool calls have a row.
	for i, g := range got {
		if g.tool != wantTools[i] {
			t.Errorf("row %d tool=%q want %q", i, g.tool, wantTools[i])
		}
		// There is no physical 'actor' column: DBWriter maps Actor to the
		// worker column AND metadata.actor. Assert both representations.
		if g.worker != "model" || g.actor != "model" {
			t.Errorf("row %d worker=%q actor=%q, want model/model", i, g.worker, g.actor)
		}
		if g.kind != "tool_use" {
			t.Errorf("row %d kind=%q want tool_use", i, g.kind)
		}
		if g.taskID != task.ID {
			t.Errorf("row %d task_id=%q want %q", i, g.taskID, task.ID)
		}
		if g.outcome != "success" {
			t.Errorf("row %d outcome=%q want success", i, g.outcome)
		}
	}

	coverage := float64(len(got)) / float64(n) * 100
	t.Logf("ACTIVITY COVERAGE: %.1f%% (%d activity rows / %d wrapped tool calls), actor=model, task=%s, exploration=%d",
		coverage, len(got), n, task.ID, expID)
	if coverage != 100 {
		t.Fatalf("activity coverage %.1f%%, want 100%%", coverage)
	}
}
