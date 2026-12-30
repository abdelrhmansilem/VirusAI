package server

import (
	"context"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// manifestTestServer is a lightweight server with only a DB handle — the
// manifest resolver needs nothing else.
func manifestTestServer(t *testing.T) *Server {
	t.Helper()
	skipWithoutDSN(t)
	dsn, _, err := db.DSN()
	if err != nil {
		t.Fatal(err)
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	return &Server{m: &Manager{pg: pg}}
}

func TestManifestForRoleCapabilityGates(t *testing.T) {
	s := manifestTestServer(t)
	ctx := context.Background()

	// US1 acceptance 1: recon is a finder, not a reviewer or reporter.
	for _, tool := range []string{"critique_finding", "validate_finding", "update_finding_report"} {
		if s.RoleAllowsTool(ctx, "recon", tool) {
			t.Errorf("recon must NOT be granted %s", tool)
		}
	}
	if !s.RoleAllowsTool(ctx, "recon", "fs_read_home") {
		t.Error("recon must be granted its fs family tools (fs_*)")
	}
	if !s.RoleAllowsTool(ctx, "recon", "web_fetch") {
		t.Error("recon must be granted its proxy family tools (web_*)")
	}

	// Review roles get the review tools but not the report tool.
	for _, role := range []string{"critic", "validator"} {
		for _, tool := range []string{"critique_finding", "validate_finding"} {
			if !s.RoleAllowsTool(ctx, role, tool) {
				t.Errorf("%s must be granted %s", role, tool)
			}
		}
		if s.RoleAllowsTool(ctx, role, "update_finding_report") {
			t.Errorf("%s must NOT be granted update_finding_report", role)
		}
	}

	// Reporter gets the report tool but no review tools.
	if !s.RoleAllowsTool(ctx, "reporter", "update_finding_report") {
		t.Error("reporter must be granted update_finding_report")
	}
	for _, tool := range []string{"critique_finding", "validate_finding"} {
		if s.RoleAllowsTool(ctx, "reporter", tool) {
			t.Errorf("reporter must NOT be granted %s", tool)
		}
	}

	// ManifestForRole returns the DB caps/families, not a hardcoded map.
	caps, families, err := s.ManifestForRole(ctx, "recon")
	if err != nil {
		t.Fatal(err)
	}
	if len(caps) != 1 || caps[0] != db.CapabilityFind {
		t.Fatalf("recon capabilities = %v, want [find]", caps)
	}
	if !contains(families, "fs") || !contains(families, "browser") {
		t.Fatalf("recon families = %v, want fs/browser", families)
	}
}

func TestManifestForRoleUnknownAndInactive(t *testing.T) {
	s := manifestTestServer(t)
	ctx := context.Background()

	_, _, err := s.ManifestForRole(ctx, "does-not-exist")
	if err == nil {
		t.Fatal("unknown role must be an error")
	}
	if !strings.Contains(err.Error(), "recon") || !strings.Contains(err.Error(), "known roles") {
		t.Fatalf("unknown-role error must list known roles, got %q", err)
	}

	const inactive = "zz_test_inactive_role"
	pg := s.m.PG()
	_, _ = pg.Exec(`DELETE FROM roles WHERE name=$1`, inactive)
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM roles WHERE name=$1`, inactive) })
	if _, err := pg.Exec(`INSERT INTO roles(name,prompt_key,capabilities,tool_families,active)
VALUES ($1,$1,ARRAY['find'],ARRAY['fs'],false)`, inactive); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ManifestForRole(ctx, inactive); err == nil || !strings.Contains(err.Error(), "inactive") {
		t.Fatalf("inactive role must be an error, got %v", err)
	}
	if s.RoleAllowsTool(ctx, inactive, "fs_read_x") {
		t.Error("inactive role must grant no tools")
	}
}

func TestManifestFindCapabilityGatesFinderFamilies(t *testing.T) {
	s := manifestTestServer(t)
	ctx := context.Background()
	pg := s.m.PG()

	// A role row that lists a finder family but lacks `find` must not receive
	// the finder tools — a role cannot promote itself by editing its families.
	const noFind = "zz_test_nofind_role"
	_, _ = pg.Exec(`DELETE FROM roles WHERE name=$1`, noFind)
	t.Cleanup(func() { _, _ = pg.Exec(`DELETE FROM roles WHERE name=$1`, noFind) })
	if _, err := pg.Exec(`INSERT INTO roles(name,prompt_key,capabilities,tool_families,active)
VALUES ($1,$1,ARRAY['report'],ARRAY['fs'],true)`, noFind); err != nil {
		t.Fatal(err)
	}
	caps, families, err := s.ManifestForRole(ctx, noFind)
	if err != nil {
		t.Fatal(err)
	}
	if len(caps) != 1 || caps[0] != db.CapabilityReport {
		t.Fatalf("caps = %v", caps)
	}
	if len(families) != 0 {
		t.Fatalf("find-gated family must be stripped without find capability, got %v", families)
	}
	if s.RoleAllowsTool(ctx, noFind, "fs_read_x") {
		t.Error("role without find must not receive fs finder tools")
	}
}

func TestRoleMissingFailsClosedAndIsFlagged(t *testing.T) {
	s := manifestTestServer(t)
	ctx := context.Background()
	pg := s.m.PG()

	// A task with no role row: resolver reports missing, and the run fails closed.
	task, err := pg.CreateTask("no role", "legacy task", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTask(task.ID) })
	role, missing := agent.ResolveTaskRole(task.ID)
	if role != "" || !missing {
		t.Fatalf("no-role task header = (%q, %v), want ('', true)", role, missing)
	}

	ri := agent.RunInfo{TaskID: task.ID, Role: role, RoleMissing: missing}
	runCtx := agent.WithRunInfo(ctx, ri)
	tools := []actool.CoreTool{
		actool.Build(actool.Spec{Name: "validate_finding"}),
		actool.Build(actool.Spec{Name: "fs_read_home"}),
		actool.Build(actool.Spec{Name: "spawn_task"}),
	}
	out := filterToolsForRun(runCtx, pg, tools)
	// Fail closed to the named floor role: validate_finding needs the validate
	// capability, which the floor does not have; fs_read_home is inside its
	// fs-read family, so the run is not inert.
	kept := map[string]bool{}
	for _, tool := range out {
		kept[tool.Name()] = true
	}
	if kept["validate_finding"] {
		t.Fatal("a role-missing task reached validate_finding: default-open")
	}
	if kept["fs_read_home"] {
		t.Fatal("a role-missing task reached fs_read_home; the floor role is minimal, not manager")
	}
	if !kept["spawn_task"] {
		t.Fatal("a role-missing task lost spawn_task; it could never bootstrap a role of its own")
	}
	if got := RunHeaderMarker(ri); got != "role_missing" {
		t.Fatalf("run header marker = %q, want role_missing", got)
	}
	if got := RunHeaderMarker(agent.RunInfo{TaskID: 7, Role: "recon"}); got != "role:recon" {
		t.Fatalf("role run header marker = %q, want role:recon", got)
	}
}

func TestFilterToolsByManifestDropsUngranted(t *testing.T) {
	// Pure gate test: recon manifest must drop the review tools even when the
	// model knows their names, and keep a granted family tool.
	tools := []actool.CoreTool{
		actool.Build(actool.Spec{Name: "critique_finding"}),
		actool.Build(actool.Spec{Name: "validate_finding"}),
		actool.Build(actool.Spec{Name: "update_finding_report"}),
		actool.Build(actool.Spec{Name: "fs_read_home"}),
	}
	caps := []string{db.CapabilityFind}
	families := []string{"fs", "term", "proxy", "browser"}
	out := filterToolsByManifest(tools, caps, families)
	if len(out) != 1 || out[0].Name() != "fs_read_home" {
		names := []string{}
		for _, t := range out {
			names = append(names, t.Name())
		}
		t.Fatalf("filtered tools = %v, want [fs_read_home]", names)
	}
}
