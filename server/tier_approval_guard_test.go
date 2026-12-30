package server

// Phase 024 T030: the structural half of "no automated path to approved".
//
// A comment saying agents cannot approve is not a guarantee; a test that fails
// when someone adds a tool is. Two checks, because there are two ways to break it:
// a new agent tool that writes the ladder, and a new caller of the one function
// that can set a decision.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
)

// TestNoAgentToolWritesTheLadder enumerates every tool the agent catalogs hand
// out and fails on one that looks like it writes the validation ladder. A tool
// added later that reaches approved or rejected fails here rather than in
// production.
func TestNoAgentToolWritesTheLadder(t *testing.T) {
	ts := agent.NewToolSet(nil, "")
	var names []string
	tools := ts.WorkerTools()
	tools = append(tools, ts.PlannerTools()...)
	tools = append(tools, ts.MainAgentTools()...)
	if len(tools) == 0 {
		t.Fatal("the tool catalogs returned nothing; the guard would pass vacuously")
	}
	for _, tool := range tools {
		name := tool.Name()
		names = append(names, name)
		lower := strings.ToLower(name)
		if strings.Contains(lower, "tier") || strings.Contains(lower, "approve") {
			t.Errorf("tool %q looks like it writes the validation ladder. approved and rejected are an operator decision: POST /api/findings/{id}/tier, behind an operator session", name)
		}
	}
	t.Logf("checked %d tools: %s", len(names), strings.Join(names, ", "))
}

// TestOnlyTheOperatorEndpointDecidesATier scans the source tree: db.DecideTier
// sets approved or rejected, and the only place that calls it is the operator
// endpoint. A second caller fails this test, which is the point: the rule is
// about which code exists, not about what a role is allowed to do at runtime.
func TestOnlyTheOperatorEndpointDecidesATier(t *testing.T) {
	// The definition and its one legitimate caller. Everything else must not
	// mention the function.
	allowed := map[string]bool{
		filepath.Join("db", "finding_tier.go"):         true, // the definition
		filepath.Join("server", "finding_tier_api.go"): true, // the operator endpoint
	}
	root := ".."
	var scanned int
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", ".next", "vendor", "dist", "build":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		if strings.Contains(string(raw), "DecideTier(") && !allowed[rel] {
			t.Errorf("%s calls DecideTier; only the operator endpoint may decide a tier, and it is the one thing that separates a scanner from an intruder", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the source tree: %v", err)
	}
	if scanned < 50 {
		t.Fatalf("scanned only %d files; the guard is not looking at the tree", scanned)
	}
	t.Logf("scanned %d Go files", scanned)
}
