package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// hasSkillTool reports whether the packed tool set contains the Skill meta-tool.
func hasSkillTool(tools []actool.CoreTool) bool {
	for _, t := range tools {
		if t.Name() == "Skill" {
			return true
		}
	}
	return false
}

// TestAssembleVisibleSkill verifies a filesystem skill made visible to an agent is
// packed into that agent's tool set (as the single Skill meta-tool) via the wired
// ToolAugment hook. Skills live on disk under skillDir; visibility is a per-agent
// (agent × skill_name) row keyed by the skill's directory name.
func TestAssembleVisibleSkill(t *testing.T) {
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skipf("no database config (%v) — skipping", err)
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer pg.Close()

	// Filesystem skill fixture: <skillDir>/t-assemble/SKILL.md. The directory name
	// (t-assemble) is the visibility key matched against AgentSkillNames.
	skillDir := t.TempDir()
	const skillName = "t-assemble"
	if err := os.MkdirAll(filepath.Join(skillDir, skillName), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: t-assemble\ndescription: do the thing\n---\ndo the thing"
	if err := os.WriteFile(filepath.Join(skillDir, skillName, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	wireAgentAugment(pg, skillDir, nil)
	t.Cleanup(func() { agent.SetToolAugment(nil) })

	ag, _ := pg.GetAgentByKey("planner")
	if ag == nil {
		t.Fatal("planner agent missing")
	}

	// Isolate this test from whatever skill visibility the planner already has in the
	// shared DB: clear it now, restore it on cleanup.
	orig, _ := pg.AgentSkillNames(ag.ID)
	if err := pg.SetAgentSkillVisibility(ag.ID, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.SetAgentSkillVisibility(ag.ID, orig) })

	// before: skill not visible → no Skill meta-tool
	extra, _, cleanup := agent.ToolAugment()(context.Background(), "planner")
	cleanup()
	if hasSkillTool(extra) {
		t.Fatalf("expected no Skill meta-tool before the skill is made visible")
	}

	// make the skill visible to planner
	if err := pg.ToggleSkillVisibility(ag.ID, skillName, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.ToggleSkillVisibility(ag.ID, skillName, false) })

	// after: the Skill meta-tool is packed in
	extra, _, cleanup = agent.ToolAugment()(context.Background(), "planner")
	defer cleanup()
	if !hasSkillTool(extra) {
		t.Fatalf("expected the Skill meta-tool after making the skill visible")
	}

	// AugmentTools appends extra to base without filtering base
	combined, _, c2 := agent.AugmentTools(context.Background(), "planner", nil)
	defer c2()
	if !hasSkillTool(combined) {
		t.Fatalf("AugmentTools should surface the Skill meta-tool")
	}
}

// TestSC002DisabledSkillAbsentFromNextSession proves SC-002 through the PRODUCTION
// wiring (db AgentSkillNames/ToggleSkillVisibility -> server wireAgentAugment ->
// agent.ToolAugment), not a hand-built tool list and not the UI visibility list.
//
// The fixture dir holds exactly ONE skill, so when it is disabled the Skill meta-tool
// is absent altogether: the test is non-vacuous — if visibility were ignored, the
// disabled "next session" would still pack the meta-tool and the test would fail.
// Two agents model "control still has it": worker is toggled OFF, planner stays ON.
func TestSC002DisabledSkillAbsentFromNextSession(t *testing.T) {
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skipf("no database config (%v) — skipping", err)
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	// Do NOT defer pg.Close(): t.Cleanup (restore) runs after defers, so closing
	// here would make the restore fail on a closed pool. Close inside the restore
	// cleanup below, matching db/skill_visibility_test.go.

	// Single skill in its own skillDir: disabling it removes the only skill, so
	// the packed Skill meta-tool must disappear for that agent.
	skillDir := t.TempDir()
	const skillName = "t-sc002"
	if err := os.MkdirAll(filepath.Join(skillDir, skillName), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: t-sc002\ndescription: sc002 next-session proof\n---\nsc002 body"
	if err := os.WriteFile(filepath.Join(skillDir, skillName, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	// Production wiring. Each call to agent.ToolAugment() builds a fresh tool set
	// from the CURRENT DB state — i.e. a new session.
	wireAgentAugment(pg, skillDir, nil)
	t.Cleanup(func() { agent.SetToolAugment(nil) })

	const controlAgent, attackAgent = "planner", "worker"
	ca, _ := pg.GetAgentByKey(controlAgent)
	aa, _ := pg.GetAgentByKey(attackAgent)
	if ca == nil || aa == nil {
		t.Fatal("planner and/or worker agent missing")
	}

	// Save each agent's visible set; clear both so the fixture state is deterministic.
	// Restore in cleanup; Close is deferred on the pg handle above (runs after cleanup).
	type agentState struct {
		id    int64
		names []string
	}
	orig := []agentState{
		{id: ca.ID, names: mustAgentSkillNames(t, pg, ca.ID)},
		{id: aa.ID, names: mustAgentSkillNames(t, pg, aa.ID)},
	}
	t.Cleanup(func() {
		for _, st := range orig {
			if err := pg.SetAgentSkillVisibility(st.id, st.names); err != nil {
				t.Errorf("restore skill visibility for agent %d: %v", st.id, err)
			}
		}
		pg.Close() // last, after the restores (still inside this cleanup)
	})
	if err := pg.SetAgentSkillVisibility(ca.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := pg.SetAgentSkillVisibility(aa.ID, nil); err != nil {
		t.Fatal(err)
	}

	// CONTROL: skill enabled for both agents -> both sessions pack the Skill meta-tool.
	if err := pg.ToggleSkillVisibility(ca.ID, skillName, true); err != nil {
		t.Fatal(err)
	}
	if err := pg.ToggleSkillVisibility(aa.ID, skillName, true); err != nil {
		t.Fatal(err)
	}
	if !sessionHasSkillTool(controlAgent) {
		t.Fatalf("control agent %s: expected Skill meta-tool while skill enabled", controlAgent)
	}
	if !sessionHasSkillTool(attackAgent) {
		t.Fatalf("attack agent %s: expected Skill meta-tool BEFORE toggle-off (its own control)", attackAgent)
	}

	// ATTACK: toggle the skill OFF for the attack agent only, then start NEW sessions.
	if err := pg.ToggleSkillVisibility(aa.ID, skillName, false); err != nil {
		t.Fatal(err)
	}
	if sessionHasSkillTool(attackAgent) {
		t.Fatalf("SC-002 FAIL: %s still packed the disabled skill in the NEXT session", attackAgent)
	}
	if !sessionHasSkillTool(controlAgent) {
		t.Fatalf("SC-002 FAIL: control agent %s lost the skill — global break, not a scoped toggle", controlAgent)
	}
	// Non-vacuity guard: the disabled row must exist and be off (not deleted).
	names := mustAgentSkillNames(t, pg, aa.ID)
	for _, n := range names {
		if n == skillName {
			t.Fatalf("disabled skill %s still reported visible to %s: %v", skillName, attackAgent, names)
		}
	}
}

func mustAgentSkillNames(t *testing.T, pg *db.DB, agentID int64) []string {
	t.Helper()
	names, err := pg.AgentSkillNames(agentID)
	if err != nil {
		t.Fatalf("read skill visibility for agent %d: %v", agentID, err)
	}
	return names
}

// sessionHasSkillTool models one agent session: it asks the wired ToolAugment hook
// for the agent's available tools at this instant (fresh DB read) and reports whether
// the Skill meta-tool is among them.
func sessionHasSkillTool(agentKey string) bool {
	extra, _, cleanup := agent.ToolAugment()(context.Background(), agentKey)
	defer cleanup()
	return hasSkillTool(extra)
}

// d3bStubMCP is a local Streamable-HTTP MCP stub. It exposes exactly two tools
// (control_tool, disabled_tool) and answers only the handshake + list/call RPCs
// that the production assembly path uses. No external host is contacted.
func d3bStubMCP(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-11-25","capabilities":{},"serverInfo":{"name":"d3b-stub","version":"1"}}}`, req.ID)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"control_tool","description":"D3b control","inputSchema":{"type":"object"}},{"name":"disabled_tool","description":"D3b attack target","inputSchema":{"type":"object"}}]}}`, req.ID)
		case "tools/call":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"d3b-call-ok"}],"isError":false}}`, req.ID)
		default:
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"method not found"}}`, req.ID)
		}
	}))
}

// TestD3bPerToolMCPVisibility proves D3b through the PRODUCTION wiring
// (db.AgentMCPToolVisible -> server.wireAgentAugment -> agent.ToolAugment),
// not a hand-built tool list.
//
// One visible MCP server publishes two tools. CONTROL: with no per-tool row,
// both tools are present. ATTACK: a single enabled=false agent_visibility row
// for mcp_tool_name=<full tool name> removes ONLY that tool from extra, Deferred
// (allNames) and GlobalNames, while the control tool remains. The test is
// non-vacuous: if the per-tool filter were removed, the attack assertion
// (disabled tool absent) would fail because the stub still advertises it.
func TestD3bPerToolMCPVisibility(t *testing.T) {
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skipf("no database config (%v) — skipping", err)
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer pg.Close()
	// server.TestMain sets a fixed VIRUSAI_SECRET_KEY but does not initialise it
	// on a bare DB handle. SaveMCP seals env, so the key must be loaded first.
	if err := pg.InitSecrets(""); err != nil {
		t.Fatal(err)
	}

	stub := d3bStubMCP(t)
	defer stub.Close()

	const serverName = "d3b-stub"
	mcp := &db.MCPServer{
		Name: serverName, Transport: "http", URL: stub.URL, Enabled: true,
		Args: json.RawMessage("[]"), Env: json.RawMessage("{}"), TimeoutSeconds: 10,
	}
	id, err := pg.SaveMCP(mcp)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.DeleteMCP(id) // removes this server's agent_visibility rows too

	ag, _ := pg.GetAgentByKey("planner")
	if ag == nil {
		t.Fatal("planner agent missing")
	}
	// Keep the existing server-level gate in force: the server itself must be
	// visible to the agent before any per-tool decision is consulted.
	if err := pg.ToggleVisibility(ag.ID, "mcp", id, true); err != nil {
		t.Fatal(err)
	}

	// Empty skill dir -> no skills loaded, no skill gating; the server is a
	// directly-visible global MCP.
	wireAgentAugment(pg, t.TempDir(), nil)
	t.Cleanup(func() { agent.SetToolAugment(nil) })

	ctrlTool := "mcp__" + serverName + "__control_tool"
	offTool := "mcp__" + serverName + "__disabled_tool"

	session := func() (extraNames, allNames, globalNames []string) {
		extra, def, cleanup := agent.ToolAugment()(context.Background(), "planner")
		defer cleanup()
		for _, tl := range extra {
			extraNames = append(extraNames, tl.Name())
		}
		return extraNames, def.Deferred, def.GlobalNames
	}
	has := func(ss []string, name string) bool {
		for _, s := range ss {
			if s == name {
				return true
			}
		}
		return false
	}

	// CONTROL: no per-tool row -> both tools present in every view.
	ex, all, glob := session()
	for _, view := range []struct {
		name   string
		names  []string
		target string
	}{{"extra", ex, ctrlTool}, {"Deferred", all, ctrlTool}, {"GlobalNames", glob, ctrlTool},
		{"extra", ex, offTool}, {"Deferred", all, offTool}} {
		if !has(view.names, view.target) {
			t.Fatalf("CONTROL: %s missing from %s: ex=%v all=%v glob=%v", view.target, view.name, ex, all, glob)
		}
	}

	// ATTACK: one explicit enabled=false row for the disabled tool only.
	if _, err := pg.Exec(`INSERT INTO agent_visibility(agent_id,resource_kind,resource_id,mcp_tool_name,enabled)
		VALUES($1,'mcp',$2,$3,false)
		ON CONFLICT (agent_id,resource_kind,resource_id,mcp_tool_name) DO UPDATE SET enabled=false`,
		ag.ID, id, offTool); err != nil {
		t.Fatal(err)
	}

	ex, all, glob = session()
	if has(ex, offTool) || has(all, offTool) || has(glob, offTool) {
		t.Fatalf("D3b FAIL: disabled tool %s still present after enabled=false row: ex=%v all=%v glob=%v", offTool, ex, all, glob)
	}
	if !has(ex, ctrlTool) || !has(all, ctrlTool) || !has(glob, ctrlTool) {
		t.Fatalf("D3b FAIL: control tool %s disappeared — not a scoped per-tool filter: ex=%v all=%v glob=%v", ctrlTool, ex, all, glob)
	}
}
