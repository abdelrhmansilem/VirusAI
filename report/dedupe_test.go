package report

import (
	"strings"
	"testing"
)

// The key folds case, spacing and punctuation so two reports of the same defect
// land together, and keeps different targets apart.
func TestRootCauseKeyFolds(t *testing.T) {
	same := []struct{ target, class, name string }{
		{"app.example", "SQL Injection", "Union injection in id"},
		{" APP.EXAMPLE ", "sql  injection", "union  injection in ID"},
		{"app.example", "SQL-Injection", "Union injection in id!"},
	}
	first := RootCauseKey(same[0].target, same[0].class, same[0].name)
	if first == "" {
		t.Fatal("no key")
	}
	for _, c := range same[1:] {
		if got := RootCauseKey(c.target, c.class, c.name); got != first {
			t.Fatalf("%v produced a different key: %q vs %q", c, got, first)
		}
	}
	different := []struct{ target, class, name string }{
		{"other.example", "SQL Injection", "Union injection in id"},
		{"app.example", "Reflected XSS", "Union injection in id"},
		{"app.example", "SQL Injection", "Boolean injection in sort"},
	}
	for _, c := range different {
		if got := RootCauseKey(c.target, c.class, c.name); got == first {
			t.Fatalf("%v collided with the first finding", c)
		}
	}
	if RootCauseKey("", "", "") != "" {
		t.Fatal("an empty finding produced a key")
	}
}

// The prompt has to demand parseable JSON and name the candidates it was given.
func TestDedupePromptNamesCandidatesAndContract(t *testing.T) {
	prompt := DedupeCandidatesPrompt("Union injection in id", "SQL Injection", "app.example", "3 of 20 payloads returned rows",
		[]DedupeCandidate{
			{ID: 7, VulnClass: "SQL Injection", Name: "Boolean injection in sort", Severity: "medium", Summary: "sort is concatenated"},
			{ID: 9, VulnClass: "XSS", Name: "q echoed", Severity: "low"},
		})
	for _, want := range []string{"canonical_id", "reason", "id 7", "id 9", "root cause", "JSON only"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt does not mention %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(prompt, "Union injection in id") {
		t.Fatal("the prompt does not name the new finding")
	}
}
