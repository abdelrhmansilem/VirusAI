package agent

import (
	"context"
	"encoding/json"
	"sync"

	actool "github.com/Autumn-27/norma/tool"
)

// This file turns the "built-in tools" from pure code into an enumerable,
// DB-overridable catalog:
//   - BuiltinToolSeeds(): expands the three execution agents' built-in tool sets
//     into seed records (key + description + parameter schema + the agents they
//     bind to by default), for the server to idempotently seed into the tools table
//     on startup.
//   - The ToolResolve hook: at runtime, post-processes the assembled tools against
//     the tools rows in the DB ("filter by agent + override description/schema +
//     inject parameter defaults"). key/handler stay in the code layer; the DB only
//     changes the "prose and default values".
// The handler (Call behavior) always comes from code — the DB can't change it, only
// the descriptions and default inputs the model sees.

// ToolSeed is a seedable snapshot of a built-in tool: Key is CoreTool.Name() (hard
// bound to the handler, read-only in the UI); Desc/Schema come from the tool
// definition in code; Agents lists the agents it is given to by default.
type ToolSeed struct {
	Key    string         // = CoreTool.Name(), primary key, immutable
	Desc   string         // top-level description (overridable in the UI)
	Schema map[string]any // parameter JSON-Schema (structure read-only; description/default editable in the UI)
	Agents []string       // agent keys bound by default (worker/planner/mainagent)
}

// builtinToolsByAgent builds each execution agent's domain tool set with a
// "read-only shell" ToolSet (nil stores). The tool constructors only stuff closures
// into Spec and never dereference the store at construction time, so nil is safe —
// these tools are used here only to read Name()/Description()/InputSchema(), never
// Call.
//
// Deliberately EXCLUDES the SDK general tools actool.DefaultTools() (Read/Write/
// Edit/MultiEdit/LS/Glob/Grep/Bash): every agent always has them, there is no
// "bind to whom" trade-off, and most of their documentation lives in Prompt() (this
// table only covers Description(), which would create misleading half-coverage).
// Not seeded → no DB row → ToolResolve passes them through untouched, behavior
// identical to before. Only VirusAI's own domain tools enter the table as manageable.
func builtinToolsByAgent() map[string][]actool.CoreTool {
	ts := NewToolSet(nil, "")
	return map[string][]actool.CoreTool{
		"mainagent": ts.MainAgentTools(),
		"planner":   ts.PlannerTools(),
		"worker":    ts.WorkerTools(),
		// goals (the goal decomposer) binds set_goals + set_constraints by default: it
		// uses them to write the decomposed goals and extracted operation constraints
		// into the store. Shares the same managed tools with mainagent; the web UI can
		// edit description/schema and check them per agent.
		"goals": {ts.setGoals(), ts.setConstraints()},
		// auto binds the finding-reporting + asset-management tools by default; other
		// domain tools can be checked on demand in the UI.
		// New databases are seeded from here; old databases are migrated by seedAutoDefaultBindings.
		"auto": {ts.addFinding(), ts.addCandidate(), ts.insertAssets(), ts.addCompanyScope(), ts.listAssets(), ts.listCompanies()},
		// pentest (solo pentest agent) binds by default: list assets / insert assets /
		// report finding / list findings / list companies.
		// New databases are seeded from here; old databases are migrated by seedPentestDefaultBindings.
		"pentest": {ts.listAssets(), ts.insertAssets(), ts.addFinding(), ts.addCandidate(), ts.listFindings(), ts.listCompanies(), ts.saveTaskCredential(), ts.listTaskCredentials()},
	}
}

// defaultUnbound: these system tools still enter the catalog (visible in the web
// UI, manually checkable per agent), but are [bound to no agent] by default —
// ToolResolve drops tools with empty bindings for all agents; they need explicit
// opt-in. They still stay in some agent's base tool set (e.g. goal_met in
// PlannerTools): first so the seed can construct them to obtain desc/schema, second
// so that after the user manually binds them back, ToolResolve can keep them at
// runtime because the base set has them.
//
// goal_met: bypasses per-goal prove_goal and directly declares [the whole task
// complete] from the global level — heavyweight with misjudgment risk, and
// redundant with "prove_goal marks the last goal → automatic completion", so it is
// given to no agent by default; bind it manually when needed.
var defaultUnbound = map[string]bool{"goal_met": true}

// BuiltinToolSeeds dedupes and merges each agent's built-in tool set into the seed
// list: tools with the same name (e.g. list_assets, which several agents have)
// merge into one record, with Agents as the union; tools in defaultUnbound are
// force-bound to empty.
func BuiltinToolSeeds() []ToolSeed {
	byAgent := builtinToolsByAgent()
	order := []string{"mainagent", "goals", "planner", "worker", "auto", "pentest"}

	type acc struct {
		tool   actool.CoreTool
		agents []string
	}
	m := map[string]*acc{}
	var keys []string
	for _, ak := range order {
		for _, t := range byAgent[ak] {
			a, ok := m[t.Name()]
			if !ok {
				a = &acc{tool: t}
				m[t.Name()] = a
				keys = append(keys, t.Name())
			}
			a.agents = append(a.agents, ak)
		}
	}

	out := make([]ToolSeed, 0, len(keys))
	for _, k := range keys {
		a := m[k]
		agents := a.agents
		if defaultUnbound[k] {
			agents = []string{} // enters the catalog, manually bindable, but given to no agent by default (stored as [] rather than null, consistent with other tools)
		}
		out = append(out, ToolSeed{
			Key:    k,
			Desc:   a.tool.Description(),
			Schema: a.tool.InputSchema(),
			Agents: agents,
		})
	}
	// Phase 014 platform-control-plane families. They are seeded as DB rows so
	// per-agent visibility comes from the binding table (FR-011), not from prompt
	// text. The real handlers live in server/{tools_fs,tools_proxy,...} and are
	// registered by server/assembly.go; a seed only needs a name, description
	// and schema, so a no-op CoreTool is enough to construct it here (the agent
	// package cannot import the server packages that own those tools).
	out = append(out, platform014Seeds()...)
	// Phase 018 agent-squad runtime: the six graph tools. Seeded unbound ([]) —
	// per-agent visibility comes from the 016 role manifest ("squad" family,
	// manager-only by default), not from seed bindings.
	out = append(out, squad018Seeds()...)
	return out
}

// squad018Seeds seeds the 018 agent-squad runtime tools into the catalog so
// the roles table can grant them through the "squad" family. The real handlers
// live in server/graph_tools.go (they need the per-task coordinator).
func squad018Seeds() []ToolSeed {
	names := []string{
		"create_agent", "send_message_to_agent", "wait_for_agents",
		"view_agent_graph", "agent_finish", "stop_agent",
	}
	descs := map[string]string{
		"create_agent":          "Spawn one focused subagent: one job, a role, 1-3 skills and a scope subset of yours",
		"send_message_to_agent": "Message another agent (query/instruction/information/completion) with a priority",
		"wait_for_agents":       "Block once until any agent messages you or the timeout hits (default 300s)",
		"view_agent_graph":      "See the run's agent tree with roles, statuses and counts",
		"agent_finish":          "Finish your agent with the structured completion report to your parent",
		"stop_agent":            "Gracefully stop another agent, optionally cascading to descendants",
	}
	out := make([]ToolSeed, 0, len(names))
	for _, n := range names {
		out = append(out, tool014Seed(n, descs[n]+" ("+n+")", []string{}))
	}
	return out
}

// Agent binding sets of plan §6. A denied family is simply absent from the
// set, so the resolver drops it from that agent's runtime tool list.
var (
	agents014Full       = []string{"mainagent", "worker"}
	agents014ReadOnly   = []string{"mainagent", "planner", "worker", "reporter"}
	agents014Screenshot = []string{"mainagent", "worker", "reporter"}
)

// The exact 014 tool names. Kept here (not derived from constructors) so the
// catalog can be seeded before the families are wired, and so the per-agent
// manifest has one authoritative source.
var (
	fsReadOnly014  = []string{"fs_list", "fs_read", "fs_grep", "fs_glob"}
	fsWrite014     = []string{"fs_write", "fs_edit"}
	term014        = []string{"term_open", "term_run", "term_read", "term_resize", "term_close"}
	proxyReadOnly  = []string{"proxy_pending", "proxy_inspect", "proxy_rules_list"}
	proxyWrite     = []string{"proxy_decide", "proxy_rules_add", "proxy_rules_remove", "proxy_replay", "proxy_send"}
	browserFull014 = []string{"browser_navigate", "browser_click", "browser_type", "browser_key", "browser_scroll", "browser_wait", "browser_dom", "browser_text", "browser_console", "browser_network", "browser_tabs"}
	ide014         = []string{"ide_open_file", "ide_show_diff"}
)

// tool014Seed builds one seed record from a name/description/binding. The
// embedded CoreTool is a no-op: only Description()/InputSchema() are read when
// seeding, and the DB row can override both afterwards.
func tool014Seed(name, desc string, agents []string) ToolSeed {
	t := actool.Build(actool.Spec{
		Name: name, Description: desc,
		Schema: map[string]any{"type": "object", "properties": map[string]any{}},
	})
	return ToolSeed{Key: name, Desc: t.Description(), Schema: t.InputSchema(), Agents: agents}
}

// platform014Seeds returns the new family seeds with the plan §6 default
// bindings:
//
//	mainagent: all families
//	planner:   read-only fs, read-only proxy
//	worker:    all families
//	reporter:  read-only fs, read-only proxy, screenshot-only browser, ide
func platform014Seeds() []ToolSeed {
	var out []ToolSeed
	add := func(names []string, desc string, agents []string) {
		for _, n := range names {
			out = append(out, tool014Seed(n, desc+" ("+n+")", agents))
		}
	}
	add(fsReadOnly014, "Read-only workspace file tool inside the resolved project root", agents014ReadOnly)
	add(fsWrite014, "Write workspace file tool inside the resolved project root", agents014Full)
	add(term014, "Drive the operator-visible PTY session bound to this task", agents014Full)
	add(proxyReadOnly, "Read proxy state: queue, exchange detail and intercept rules", agents014ReadOnly)
	add(proxyWrite, "Change proxy state or send a request through the gated client path", agents014Full)
	add(browserFull014, "Drive the operator-visible browser through the desktop bridge", agents014Full)
	add([]string{"browser_screenshot"}, "Capture a downscaled screenshot of the active tab", agents014Screenshot)
	add(ide014, "Open a file or show a diff in the IDE for a path inside the project root", agents014Screenshot)
	return out
}

// ToolResolveFunc is the ToolResolve hook. If set, it post-processes an agent's
// fully-assembled tool list against
// the DB tools table: it drops tools not bound to this agent (or globally disabled)
// and wraps the rest so the model sees the DB-overridden description/schema and
// default inputs get injected. Tools with no matching DB row (MCP/skill/host tools
// like traffic) pass through untouched. nil = tools unchanged. Wired in
// server/assembly.go.
type ToolResolveFunc func(ctx context.Context, agentKey string, tools []actool.CoreTool) []actool.CoreTool

// Guarded like toolAugment: wiring can run while tasks assemble tools.
var (
	toolResolveMu sync.RWMutex
	toolResolve   ToolResolveFunc
)

// SetToolResolve installs (or, with nil, removes) the ToolResolve hook.
func SetToolResolve(f ToolResolveFunc) {
	toolResolveMu.Lock()
	toolResolve = f
	toolResolveMu.Unlock()
}

// ToolResolve returns the current ToolResolve hook, or nil when none is set.
func ToolResolve() ToolResolveFunc {
	toolResolveMu.RLock()
	defer toolResolveMu.RUnlock()
	return toolResolve
}

// DecorateTool wraps t so Description()/InputSchema() report the DB overrides and
// Call() injects scalar parameter defaults (from schema's "default" props) whenever
// the model omitted them. Name/Prompt/permission/scheduler flags delegate to t, so
// the tool's identity and handler are unchanged. Empty desc/schema fall back to t's.
func DecorateTool(t actool.CoreTool, desc string, schema map[string]any) actool.CoreTool {
	if desc == "" {
		desc = t.Description()
	}
	if len(schema) == 0 {
		schema = t.InputSchema()
	}
	return &overriddenTool{CoreTool: t, desc: desc, schema: schema}
}

// overriddenTool is a CoreTool decorator: it embeds the original (so all behavioral
// methods — Prompt/IsReadOnly/IsConcurrencySafe/CheckPermissions/Name — delegate)
// and overrides only the model-facing description/schema plus default injection.
type overriddenTool struct {
	actool.CoreTool
	desc   string
	schema map[string]any
}

func (o *overriddenTool) Description() string         { return o.desc }
func (o *overriddenTool) InputSchema() map[string]any { return o.schema }

func (o *overriddenTool) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	return o.CoreTool.Call(ctx, injectDefaults(in, o.schema), tc)
}

// injectDefaults fills scalar parameter defaults declared in the (possibly edited)
// schema into the input JSON whenever the model omitted the field or left it empty/
// null. Structure (names/types/required) is untouched — only default values are
// merged in.
func injectDefaults(in json.RawMessage, schema map[string]any) json.RawMessage {
	defs := scalarDefaults(schema)
	if len(defs) == 0 {
		return in
	}
	m := map[string]json.RawMessage{}
	if len(in) > 0 {
		if err := json.Unmarshal(in, &m); err != nil {
			return in // non-object input: don't touch it
		}
	}
	changed := false
	for k, dv := range defs {
		if cur, ok := m[k]; !ok || isEmptyJSON(cur) {
			m[k] = dv
			changed = true
		}
	}
	if !changed {
		return in
	}
	b, err := json.Marshal(m)
	if err != nil {
		return in
	}
	return b
}

// scalarDefaults extracts properties[k]["default"] for scalar params (string/
// integer/number/boolean). Array/object defaults are skipped: merging them is
// ambiguous and not worth the surprise.
func scalarDefaults(schema map[string]any) map[string]json.RawMessage {
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		return nil
	}
	out := map[string]json.RawMessage{}
	for name, raw := range props {
		p, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		dv, ok := p["default"]
		if !ok || dv == nil {
			continue
		}
		switch p["type"] {
		case "string", "integer", "number", "boolean":
			if b, err := json.Marshal(dv); err == nil {
				out[name] = b
			}
		}
	}
	return out
}

func isEmptyJSON(raw json.RawMessage) bool {
	s := string(raw)
	return s == "null" || s == `""`
}
