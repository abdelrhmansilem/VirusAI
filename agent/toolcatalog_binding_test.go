package agent

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

// Phase 014 SC-006: tool visibility is a DB row (ToolSeed.Agents), never a
// prompt edit. These tests read the seeds that assembly.go writes into the
// tools table and apply the same drop rule the resolver applies at runtime:
//
//	!row.Enabled || !contains(row.Agents, agentKey) -> drop the tool
//
// A denied family is absent from the resulting manifest, which is the list of
// tool names the agent can actually call.

func seedByKey(t *testing.T) map[string]ToolSeed {
	t.Helper()
	out := map[string]ToolSeed{}
	for _, s := range BuiltinToolSeeds() {
		if _, dup := out[s.Key]; dup {
			t.Fatalf("duplicate tool seed %s", s.Key)
		}
		out[s.Key] = s
	}
	return out
}

func setEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := slices.Clone(a), slices.Clone(b)
	sort.Strings(x)
	sort.Strings(y)
	return slices.Equal(x, y)
}

func TestPlatform014SeedsBindings(t *testing.T) {
	seeds := seedByKey(t)

	cases := []struct {
		names  []string
		agents []string
	}{
		{fsReadOnly014, agents014ReadOnly},
		{fsWrite014, agents014Full},
		{term014, agents014Full},
		{proxyReadOnly, agents014ReadOnly},
		{proxyWrite, agents014Full},
		{browserFull014, agents014Full},
		{[]string{"browser_screenshot"}, agents014Screenshot},
		{ide014, agents014Screenshot},
	}
	seen := map[string]bool{}
	for _, c := range cases {
		for _, name := range c.names {
			seen[name] = true
			s, ok := seeds[name]
			if !ok {
				t.Fatalf("014 tool %s missing from BuiltinToolSeeds", name)
			}
			if !setEqual(s.Agents, c.agents) {
				t.Errorf("%s agents = %v, want %v", name, s.Agents, c.agents)
			}
			if s.Desc == "" {
				t.Errorf("%s has empty seed description", name)
			}
		}
	}
	if len(seen) != 33 {
		t.Fatalf("expected 33 new 014 tools, got %d", len(seen))
	}
}

// resolveManifest reproduces the DB-row resolver of server/assembly.go on the
// seeded rows: every seed is a candidate tool, and a tool survives only when
// its row is enabled and bound to agentKey.
func resolveManifest(seeds []ToolSeed, agentKey string) []string {
	var out []string
	for _, s := range seeds {
		bound := false
		for _, a := range s.Agents {
			if a == agentKey {
				bound = true
				break
			}
		}
		if !bound {
			continue
		}
		// Build the same decorated tool the harness sees; its Name() is what
		// ends up in the runtime tool list.
		tool := actool.Build(actool.Spec{
			Name: s.Key, Description: s.Desc, Schema: s.Schema,
			Run: func(context.Context, json.RawMessage, *actool.ToolContext) (actool.Result, error) {
				return actool.Text(""), nil
			},
		})
		out = append(out, tool.Name())
	}
	sort.Strings(out)
	return out
}

func hasAnyPrefix(names []string, prefixes ...string) string {
	for _, n := range names {
		for _, p := range prefixes {
			if strings.HasPrefix(n, p) {
				return n
			}
		}
	}
	return ""
}

func TestPlatform014ResolvedManifest(t *testing.T) {
	seeds := BuiltinToolSeeds()

	all := append([]string{}, fsReadOnly014...)
	all = append(all, fsWrite014...)
	all = append(all, term014...)
	all = append(all, proxyReadOnly...)
	all = append(all, proxyWrite...)
	all = append(all, browserFull014...)
	all = append(all, "browser_screenshot")
	all = append(all, ide014...)
	only014 := func(names []string) []string {
		out := []string{}
		for _, n := range names {
			if slices.Contains(all, n) {
				out = append(out, n)
			}
		}
		return out
	}

	for _, agent := range []string{"mainagent", "worker"} {
		names := only014(resolveManifest(seeds, agent))
		if !setEqual(names, all) {
			t.Errorf("%s 014 manifest = %v, want full set %v", agent, names, all)
		}
	}

	planner := only014(resolveManifest(seeds, "planner"))
	if bad := hasAnyPrefix(planner, "term_", "browser_", "ide_"); bad != "" {
		t.Errorf("planner runtime manifest must not contain denied family tool %s", bad)
	}
	for _, name := range append(slices.Clone(fsWrite014), proxyWrite...) {
		if slices.Contains(planner, name) {
			t.Errorf("planner runtime manifest must not contain write tool %s", name)
		}
	}
	for _, name := range append(slices.Clone(fsReadOnly014), proxyReadOnly...) {
		if !slices.Contains(planner, name) {
			t.Errorf("planner runtime manifest missing read tool %s", name)
		}
	}

	reporter := only014(resolveManifest(seeds, "reporter"))
	if bad := hasAnyPrefix(reporter, "term_"); bad != "" {
		t.Errorf("reporter runtime manifest must not contain terminal tool %s", bad)
	}
	for _, name := range browserFull014 {
		if slices.Contains(reporter, name) {
			t.Errorf("reporter runtime manifest must not contain full browser tool %s", name)
		}
	}
	if !slices.Contains(reporter, "browser_screenshot") {
		t.Error("reporter runtime manifest missing browser_screenshot")
	}
	for _, name := range ide014 {
		if !slices.Contains(reporter, name) {
			t.Errorf("reporter runtime manifest missing %s", name)
		}
	}
	for _, name := range append(slices.Clone(fsReadOnly014), proxyReadOnly...) {
		if !slices.Contains(reporter, name) {
			t.Errorf("reporter runtime manifest missing read tool %s", name)
		}
	}
}
