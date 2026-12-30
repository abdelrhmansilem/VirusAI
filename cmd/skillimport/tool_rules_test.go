package main

// Completeness of the conversion rules (005B T003).
//
// The failure this guards against is not a wrong rule, it is a missing one: a
// binary the pack names that nobody decided about. That skill imports clean,
// reaches an agent, and the command it runs answers "command not found" - or the
// skill is degraded for a reason nobody wrote down. Both are silent.
//
// So the pack's tool list is vendored (testdata/pack-tools.txt, measured from the
// upstream commit), and two things are enforced here:
//
//  1. every tool in strixBinaries has a rule heading in docs/strix-skill-conversion.md,
//  2. every tool the pack names is covered by strixBinaries.
//
// A tool added upstream, or added to the pack list without a rule, fails this test
// instead of shipping.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	// "### 14. `trivy` -> ..." and "### 20. `aws`, `terraform` -> ..."
	reRuleHeading = regexp.MustCompile("(?m)^### [0-9]+\\.[^\\n]*$")
	reBackticked  = regexp.MustCompile("`([^`]+)`")
)

// documentedTokens returns every tool name a rule heading mentions.
func documentedTokens(t *testing.T, doc string) map[string]bool {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "docs", "strix-skill-conversion.md"))
	if err != nil {
		t.Fatalf("read the conversion rules: %v", err)
	}
	tokens := map[string]bool{}
	for _, heading := range reRuleHeading.FindAllString(string(body), -1) {
		for _, m := range reBackticked.FindAllStringSubmatch(heading, -1) {
			tokens[strings.ToLower(strings.TrimSpace(m[1]))] = true
		}
	}
	if len(tokens) == 0 {
		t.Fatalf("no rule headings found in %s - the parser and the document disagree", doc)
	}
	return tokens
}

// packTools returns the tools the vendored pack list names.
func packTools(t *testing.T) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "pack-tools.txt"))
	if err != nil {
		t.Fatalf("read the pack tool list: %v", err)
	}
	var tools []string
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line != "" {
			tools = append(tools, strings.ToLower(line))
		}
	}
	if len(tools) == 0 {
		t.Fatal("the pack tool list is empty - regenerating it is not optional")
	}
	return tools
}

// TestEveryPackToolHasARule is the gate: no tool reaches a skill undecided.
func TestEveryPackToolHasARule(t *testing.T) {
	rules := documentedTokens(t, "docs/strix-skill-conversion.md")
	known := map[string]bool{}
	for _, b := range strixBinaries {
		known[strings.ToLower(b)] = true
	}
	for _, b := range strixContextTokens {
		known[strings.ToLower(b)] = true
	}

	for _, tool := range packTools(t) {
		if !known[tool] {
			t.Errorf("%q is named by the skill pack but is in neither strixBinaries nor strixContextTokens (cmd/skillimport/strix_tokens.go), so the importer never reports it and no rule applies", tool)
			continue
		}
		if !rules[tool] {
			t.Errorf("%q is named by the skill pack but has no rule in docs/strix-skill-conversion.md: decide keep, degrade or rewrite for it", tool)
		}
	}
}

// TestEveryBinaryHasARule keeps the code list and the document from drifting in the
// other direction: a binary the importer knows about with no written decision.
func TestEveryBinaryHasARule(t *testing.T) {
	rules := documentedTokens(t, "docs/strix-skill-conversion.md")
	for _, b := range strixBinaries {
		if !rules[strings.ToLower(b)] {
			t.Errorf("strixBinaries lists %q but docs/strix-skill-conversion.md has no rule for it", b)
		}
	}
}
