package server

import (
	"context"
	"fmt"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// SC-001: one scripted run delegates a >=3-role squad and every child carries
// the requested role with a manifest that matches that role.
func TestSquadThreeRolesManifestMatch(t *testing.T) {
	s, pg := delegateTestServer(t)
	parent := delegateParent(t, s, "manager")
	ctx := delegateCtx(parent, "manager")
	for _, role := range []string{"recon", "webapp", "critic"} {
		out, isErr := callDelegate(t, s, ctx,
			fmt.Sprintf(`{"role":%q,"goal":"squad role %s"}`, role, role))
		if isErr {
			t.Fatalf("delegate %s failed: %s", role, out)
		}
	}
	rows, err := pg.Query(`SELECT id, COALESCE(role,'') FROM tasks WHERE delegated_by=$1 AND deleted_at IS NULL ORDER BY id`, parent)
	if err != nil {
		t.Fatal(err)
	}
	children := map[string]int64{}
	for rows.Next() {
		var id int64
		var role string
		if err := rows.Scan(&id, &role); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		children[role] = id
	}
	rows.Close()
	if len(children) != 3 {
		t.Fatalf("want a 3-role squad, got %+v", children)
	}
	for _, role := range []string{"recon", "webapp", "critic"} {
		childID, ok := children[role]
		if !ok || childID <= 0 {
			t.Fatalf("missing child with role %s: %+v", role, children)
		}
		// The child's run header resolves the same role from the DB.
		dbRole, missing := roleResolverFromDB(pg)(childID)
		if missing || dbRole != role {
			t.Errorf("child %d role header = (%q, missing=%v), want %q", childID, dbRole, missing, role)
		}
		caps, families, err := s.ManifestForRole(context.Background(), role)
		if err != nil || len(caps) == 0 || len(families) == 0 {
			t.Errorf("manifest for %s = caps %v families %v err %v", role, caps, families, err)
		}
	}

	gates := map[string]struct{ allow, deny []string }{
		"recon":  {[]string{"fs_read_home"}, []string{"critique_finding", "update_finding_report"}},
		"webapp": {[]string{"fs_read_home"}, []string{"validate_finding"}},
		"critic": {[]string{"critique_finding", "validate_finding"}, []string{"report_finding", "WebFetch", "Bash"}},
	}
	for role, g := range gates {
		for _, tool := range g.allow {
			if !s.RoleAllowsTool(context.Background(), role, tool) {
				t.Errorf("role %s must be granted %s", role, tool)
			}
		}
		for _, tool := range g.deny {
			if s.RoleAllowsTool(context.Background(), role, tool) {
				t.Errorf("role %s must NOT be granted %s", role, tool)
			}
		}
	}
}

// SC-005: this is a MANIFEST-LEVEL proof, not a captured execution log. It
// inspects the tool list a critic task's run header would assemble, showing
// that no exploitation tool (finding registration, WebFetch, shell) survives
// the manifest filter. The live tool-call log remains a G-ship residual.
func TestCriticToolListHasNoExploitationTools(t *testing.T) {
	s, pg := delegateTestServer(t)
	task, err := s.m.CreateTaskWithOptions("critic task", "goal", db.TaskCreateOptions{Role: "critic"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID, Role: "critic"})

	tools := []actool.CoreTool{
		actool.Build(actool.Spec{Name: "report_finding"}),
		actool.Build(actool.Spec{Name: "WebFetch"}),
		actool.Build(actool.Spec{Name: "Bash"}),
		actool.Build(actool.Spec{Name: "fs_read_home"}),
		actool.Build(actool.Spec{Name: "critique_finding"}),
		actool.Build(actool.Spec{Name: "validate_finding"}),
	}
	out := filterToolsForRun(ctx, pg, tools)
	names := map[string]bool{}
	for _, tool := range out {
		names[tool.Name()] = true
	}
	for _, forbidden := range []string{"report_finding", "WebFetch", "Bash"} {
		if names[forbidden] {
			t.Errorf("critic tool list must not contain %s: %+v", forbidden, names)
		}
	}
	for _, required := range []string{"critique_finding", "validate_finding", "fs_read_home"} {
		if !names[required] {
			t.Errorf("critic tool list must contain %s: %+v", required, names)
		}
	}
}
