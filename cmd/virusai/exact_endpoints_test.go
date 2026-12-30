package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 024 T050 follow-up: a profile file is validated before it is stored, so a
// malformed rule is refused at the operator's keyboard rather than left in the
// database to refuse every call later.

func writeRules(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rules.txt")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadRuleFileSkipsCommentsAndBlankLines(t *testing.T) {
	path := writeRules(t, "# the endpoints this engagement may touch\n\nhttps://api.example.com/v1/orders\n\n# and one more\nhttps://api.example.com/v1/health\n")
	rules, err := loadRuleFile(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(rules) != 2 || rules[0] != "https://api.example.com/v1/orders" || rules[1] != "https://api.example.com/v1/health" {
		t.Fatalf("rules = %v", rules)
	}
}

func TestLoadRuleFileRefusesAMalformedRule(t *testing.T) {
	path := writeRules(t, "https://api.example.com/v1/orders\nftp://api.example.com/x\n")
	if _, err := loadRuleFile(path); err == nil {
		t.Fatal("a malformed rule was accepted")
	} else if !strings.Contains(err.Error(), "does not load") || !strings.Contains(err.Error(), "rule 2") {
		t.Fatalf("the error does not name the rule: %v", err)
	}
}

func TestLoadRuleFileRefusesAnEmptyFile(t *testing.T) {
	if _, err := loadRuleFile(writeRules(t, "\n# only a comment\n")); err == nil {
		t.Fatal("an empty profile was accepted; -clear is how a profile is removed")
	}
}

// The command refuses a missing -task and conflicting intentions before it opens
// a database at all.
func TestExactEndpointsCommandArgumentChecks(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := exactEndpointsCommand(nil, &out, &errOut); code != 2 {
		t.Fatalf("no -task: exit %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "-task is required") {
		t.Fatalf("no -task: stderr = %q", errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if code := exactEndpointsCommand([]string{"-task", "7", "-set", "x.txt", "-clear"}, &out, &errOut); code != 2 {
		t.Fatalf("-set with -clear: exit %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "different intentions") {
		t.Fatalf("-set with -clear: stderr = %q", errOut.String())
	}
}
