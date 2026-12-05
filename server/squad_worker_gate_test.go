package server

import (
	"context"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
)

// 018 T-020 / FR-003: the six squad tools are capability-gated on `manage`.
// A finder, reviewer or reporter role must never receive create_agent — not by
// its seed manifest and not by editing its role row to list the squad family.
// This is the "worker cannot spawn" proof the task file asks for.
func TestWorkerCannotSpawn(t *testing.T) {
	s, pg := delegateTestServer(t)
	ctx := context.Background()

	squadTools := []string{
		"create_agent", "send_message_to_agent", "wait_for_agents",
		"view_agent_graph", "agent_finish", "stop_agent",
	}
	for _, tool := range squadTools {
		if !s.RoleAllowsTool(ctx, "manager", tool) {
			t.Errorf("manager must be granted %s", tool)
		}
	}
	for _, role := range []string{"recon", "webapp", "api", "mobile", "cloud", "critic", "validator", "reporter", "qa"} {
		for _, tool := range squadTools {
			if s.RoleAllowsTool(ctx, role, tool) {
				t.Errorf("%s must NOT be granted %s", role, tool)
			}
		}
	}

	// A finder run header assembles its tool list through filterToolsForRun; the
	// squad tools must not survive even when a caller hands them in.
	names := append(append([]string{}, squadTools...), "Bash")
	tools := make([]actool.CoreTool, 0, len(names))
	for _, name := range names {
		tools = append(tools, actool.Build(actool.Spec{Name: name}))
	}
	runCtx := agent.WithRunInfo(ctx, agent.RunInfo{TaskID: 1, Role: "recon"})
	for _, tool := range filterToolsForRun(runCtx, pg, tools) {
		for _, squadTool := range squadTools {
			if tool.Name() == squadTool {
				t.Errorf("recon run tool list contains %s", squadTool)
			}
		}
	}

	// Editing the role row must not promote a finder: the capability is the gate.
	if _, err := pg.Exec(`UPDATE roles SET tool_families = array_append(tool_families, 'squad') WHERE name = 'recon'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`UPDATE roles SET tool_families = array_remove(tool_families, 'squad') WHERE name = 'recon'`)
	})
	if s.RoleAllowsTool(ctx, "recon", "create_agent") {
		t.Error("recon gained create_agent by editing tool_families; the manage capability must gate it")
	}
}
