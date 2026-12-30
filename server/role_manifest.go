package server

import (
	"context"
	"fmt"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// Phase 016 role manifest. A role is a DB row (db/roles.go); its capabilities and
// tool families are the ONLY source for what a run may call. The role header is
// captured in agent.RunInfo at run start (see RunInfoFor), so a model cannot set
// or widen it — G-auth. A task with no role keeps the pre-016 tool set and is
// flagged role_missing in that header (visible, not silent).

const (
	// RoleMissingMarker is the run-header flag for a legacy task with no role row.
	RoleMissingMarker = "role_missing"
	// DefaultTaskRole is the role a task gets when the operator does not name
	// one. It grants exactly what a role-less task receives today, so making the
	// role explicit moves nothing about what a normal run can do.
	DefaultTaskRole = "general"
	// RolelessFloorRole is the role a task with NO role row at all is held to.
	// Since creation assigns DefaultTaskRole, this covers only rows that predate
	// it: an old task must not keep the full pre-016 tool set just because it was
	// created before roles existed. It can spawn the task that will give it a
	// role, and report - nothing else.
	RolelessFloorRole = "unassigned"

	toolCritiqueFinding     = "critique_finding"
	toolValidateFinding     = "validate_finding"
	toolUpdateFindingReport = "update_finding_report"
	toolRecordCoverage      = "record_coverage"
)

// capabilityGatedTools maps the review/report tool keys to the capability that
// grants them. A role without validate must not receive the critique/validate
// tools; a role without report must not receive update_finding_report.
var capabilityGatedTools = map[string]string{
	toolCritiqueFinding:     db.CapabilityValidate,
	toolValidateFinding:     db.CapabilityValidate,
	toolUpdateFindingReport: db.CapabilityReport,
	// 019d: filing is the reporter's step. A find-only role records candidates
	// with add_finding instead, and a call to report_finding is refused with a
	// recorded violation.
	"report_finding": db.CapabilityReport,
}

// findGatedTools are finder-side tools: the `find` capability is required even
// if a role row lists the families that contain them.
var findGatedTools = map[string]bool{
	"add_finding":    true,
	"report_finding": true,
}

// finderFamilies are the families whose tools do the finding work. A role that
// lists one of them but lacks `find` does not receive it (a role cannot promote
// itself into a finder by editing its tool_families alone).
var finderFamilies = map[string]bool{
	"fs": true, "term": true, "proxy": true, "browser": true,
}

// familyToolPrefixes classifies a live tool name into the family that grants
// it. A tool with no matching prefix is "unclassified" and passes through
// untouched (legacy SDK tools, MCP/skill tools) so adding roles never silently
// drops tools we have no classification for. Review/report tools are classified
// by capabilityGatedTools above and never fall through.
var familyToolPrefixes = map[string][]string{
	"orchestration": {"spawn_task", "delegate", "list_tasks", "list_llm_profiles", "pause_task", "get_task_graph", "list_task_findings", "add_hint", "get_worker_trace", "list_worker_traces", "search_worker_traces", "get_task_node_detail", "get_finding_traffic", "bind_finding_traffic"},
	"fs":            {"fs_", "Write", "Edit", "MultiEdit"},
	"fs-read":       {"Read", "LS", "Glob", "Grep", "fs_read", "fs_list", "fs_get"},
	"term":          {"Bash", "shell_", "term_"},
	"proxy":         {"WebFetch", "web_", "proxy_"},
	"proxy-read":    {"web_read", "web_fetch", "proxy_read", "proxy_get"},
	"browser":       {"browser_"},
	"browser-read":  {"browser_read", "browser_get", "browser_snapshot"},
	"ide":           {"ide_"},
	// 018 agent-squad runtime: the six squad tools. Manager-only by default —
	// a role sees them when its tool_families includes "squad".
	"squad": {"create_agent", "send_message_to_agent", "wait_for_agents", "view_agent_graph", "agent_finish", "stop_agent", "squad_"},
	// 019c hunting family: the run's shared threat model, and the coverage,
	// notes and todo tools that join it in 019d/019e. Its own family so a role
	// gets them because it hunts, not because it carries "fs" or "orchestration".
	"hunting": {"add_finding", "get_threat_model", "save_threat_model", "amend_threat_model", "finish_scan", "list_coverage", "update_coverage", "record_coverage", "note_", "todo_", "think"},
}

func hasCapability(caps []string, cap string) bool {
	for _, c := range caps {
		if c == cap {
			return true
		}
	}
	return false
}

// knownRoleNames lists the active role names for refusal messages. If the role
// table is unavailable (pre-016 schema), the seed catalog names are used so the
// operator still gets a useful list.
func knownRoleNames(ctx context.Context, pg *db.DB) []string {
	rows, err := pg.ListRoles(ctx)
	if err == nil {
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Active {
				out = append(out, r.Name)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	// Fall back to the seed names so a refusal is never silent even when the
	// roles table is not readable. Kept local to avoid touching db/roles.go.
	return []string{"unassigned", "manager", "recon", "webapp", "api", "mobile", "cloud", "critic", "validator", "reporter", "qa"}
}

// manifestForRole loads a role and returns its capability + family sets. An
// unknown or inactive role is an error (with the known-role list for refusals).
// Families gated by `find` are removed when the role lacks that capability.
func manifestForRole(ctx context.Context, pg *db.DB, roleName string) (caps, families []string, err error) {
	role, err := pg.GetRole(ctx, roleName)
	if err != nil {
		return nil, nil, fmt.Errorf("load role %q: %w", roleName, err)
	}
	if role == nil {
		return nil, nil, fmt.Errorf("unknown role %q (known roles: %s)", roleName, strings.Join(knownRoleNames(ctx, pg), ", "))
	}
	if !role.Active {
		return nil, nil, fmt.Errorf("role %q is inactive (known roles: %s)", roleName, strings.Join(knownRoleNames(ctx, pg), ", "))
	}
	caps = append([]string(nil), role.Capabilities...)
	families = append([]string(nil), role.ToolFamilies...)
	if !hasCapability(caps, db.CapabilityFind) {
		kept := families[:0]
		for _, f := range families {
			if !finderFamilies[strings.ToLower(strings.TrimSpace(f))] {
				kept = append(kept, f)
			}
		}
		families = kept
	}
	// 018: the agent-squad family is capability-gated, not operator-editable.
	// Strip "squad" from every role without `manage` (an operator edit must not
	// promote a finder), then grant it to roles that carry `manage`. This is the
	// same shape as the finderFamilies rule above, in the other direction.
	managed := hasCapability(caps, db.CapabilityManage)
	kept := families[:0]
	for _, f := range families {
		if managed || !strings.EqualFold(strings.TrimSpace(f), "squad") {
			kept = append(kept, f)
		}
	}
	families = kept
	if managed && !hasFamily(families, "squad") {
		families = append(families, "squad")
	}
	return caps, families, nil
}

// hasFamily reports whether the manifest lists family (case/space-insensitive).
func hasFamily(families []string, family string) bool {
	for _, f := range families {
		if strings.EqualFold(strings.TrimSpace(f), family) {
			return true
		}
	}
	return false
}

// ManifestForRole is the DB-backed role manifest resolver: it loads the role by
// name and returns (capabilities, tool families, error). Unknown/inactive roles
// are errors. This is the method callers and tests use by role name.
func (s *Server) ManifestForRole(ctx context.Context, roleName string) (caps, families []string, err error) {
	return manifestForRole(ctx, s.m.PG(), roleName)
}

// RoleAllowsTool is the small helper the manifest test calls to assert tool
// presence/absence by role name. Unknown/inactive roles grant nothing.
func (s *Server) RoleAllowsTool(ctx context.Context, roleName, toolKey string) bool {
	caps, families, err := s.ManifestForRole(ctx, roleName)
	if err != nil {
		return false
	}
	return manifestAllows(caps, families, toolKey)
}

// manifestAllows is the pure capability + family gate over a resolved manifest.
func manifestAllows(caps, families []string, toolKey string) bool {
	// record_coverage is the one OR-gate: a finder OR a reviewer may record a
	// coverage cell (plan.md section 6). It is capability-gated exactly, so a
	// role cannot reach it through a family prefix.
	if toolKey == toolRecordCoverage {
		return hasCapability(caps, db.CapabilityFind) || hasCapability(caps, db.CapabilityValidate)
	}
	if capName, gated := capabilityGatedTools[toolKey]; gated {
		return hasCapability(caps, capName)
	}
	if findGatedTools[toolKey] && !hasCapability(caps, db.CapabilityFind) {
		return false
	}
	for _, family := range families {
		family = strings.ToLower(strings.TrimSpace(family))
		for _, prefix := range familyToolPrefixes[family] {
			if strings.HasPrefix(toolKey, prefix) {
				return true
			}
		}
	}
	return false
}

// filterToolsByManifest drops every classified tool the manifest does not
// grant. Unclassified tools pass through (legacy behavior). A role can never
// see a tool its manifest does not grant, even if the model knows the name.
func filterToolsByManifest(tools []actool.CoreTool, caps, families []string) []actool.CoreTool {
	out := make([]actool.CoreTool, 0, len(tools))
	for _, t := range tools {
		if manifestAllows(caps, families, t.Name()) || !classifiedTool(t.Name()) {
			out = append(out, t)
		}
	}
	return out
}

func classifiedTool(toolKey string) bool {
	if toolKey == toolRecordCoverage {
		return true
	}
	if _, gated := capabilityGatedTools[toolKey]; gated {
		return true
	}
	if findGatedTools[toolKey] {
		return true
	}
	for _, prefixes := range familyToolPrefixes {
		for _, prefix := range prefixes {
			if strings.HasPrefix(toolKey, prefix) {
				return true
			}
		}
	}
	return false
}

// roleResolverFromDB is the run-header resolver installed at wiring time: it
// reads tasks.role from the DB. No resolver / no row / empty role → missing, so
// legacy tasks keep today's tool set and are flagged role_missing.
func roleResolverFromDB(pg *db.DB) agent.RoleResolver {
	return func(taskID int64) (string, bool) {
		if taskID <= 0 {
			return "", true
		}
		var role string
		err := pg.QueryRow(`SELECT COALESCE(role, '') FROM tasks WHERE id=$1 AND deleted_at IS NULL`, taskID).Scan(&role)
		if err != nil || strings.TrimSpace(role) == "" {
			return "", true
		}
		return role, false
	}
}

// filterToolsForRun applies the run's role header to a tool list.
//
// A task with no role row fails CLOSED to a named minimal role rather than
// keeping today's full set. Default-open meant such a task took every tool,
// including the ones a role exists to withhold - the same class of hole as
// widening scope by default.
//
// The floor is the `unassigned` role: it can spawn (orchestration) and report,
// which is the least that lets a task bootstrap itself out of the state, but it
// cannot find or validate. It is not `manager`: a role-less task was never
// appointed to manage, and the audit would read that as if it had been.
// Dropping every gated tool instead was tried and is wrong for a different
// reason: a role-less run lost spawn_task and the report tools, so it could not
// even create the role-bearing task that would have given it a role. The header
// still reads role_missing, so the state stays visible.
func filterToolsForRun(ctx context.Context, pg *db.DB, tools []actool.CoreTool) []actool.CoreTool {
	ri := agent.RunInfoFrom(ctx)
	// No run header at all is not a legacy task: it is a tool build outside a
	// run (unit contexts, the chat path). Only a header that says "this run has
	// no role" is held to the floor.
	if !ri.RoleMissing && strings.TrimSpace(ri.Role) == "" && ri.TaskID <= 0 {
		return tools
	}
	if ri.RoleMissing || strings.TrimSpace(ri.Role) == "" {
		caps, families, err := manifestForRole(ctx, pg, RolelessFloorRole)
		if err != nil {
			return filterToolsByManifest(tools, nil, nil)
		}
		return filterToolsByManifest(tools, caps, families)
	}
	caps, families, err := manifestForRole(ctx, pg, ri.Role)
	if err != nil {
		// A role deleted mid-run must not grant a full tool set: fail closed by
		// dropping every classified tool (unclassified legacy tools still pass).
		return filterToolsByManifest(tools, nil, nil)
	}
	return filterToolsByManifest(tools, caps, families)
}

// RunHeaderMarker is the human-visible role marker on a run header. A legacy
// task with no role row reads "role_missing" — visible, not silent.
func RunHeaderMarker(ri agent.RunInfo) string {
	if ri.RoleMissing || ri.TaskID <= 0 {
		return RoleMissingMarker
	}
	if ri.Role != "" {
		return "role:" + ri.Role
	}
	return ""
}
