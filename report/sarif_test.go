package report

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

func sarifFixture() []*db.DBFinding {
	return []*db.DBFinding{
		{ID: 7, VulnClass: "SQL Injection", Name: "Union injection in id", Severity: "critical", Status: "confirmed", VerificationStatus: "verified", TaskDescription: "app.example"},
		{ID: 3, VulnClass: "SQL Injection", Name: "Boolean injection in sort", Severity: "medium", Status: "confirmed", TaskDescription: "app.example"},
		{ID: 5, VulnClass: "Reflected XSS", Name: "", Summary: "q is echoed unescaped", Severity: "low", Status: "pending"},
	}
}

// FR-016: a 2.1.0 document with a driver, one rule per class and a result per
// finding, each carrying a fingerprint a consumer can dedupe on.
func TestSarifValid(t *testing.T) {
	raw, err := SARIF(sarifFixture(), SarifOptions{Version: "0.2.0-beta.1", InformationURI: "https://example.invalid", GeneratedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if doc["version"] != "2.1.0" {
		t.Fatalf("version = %v, want 2.1.0", doc["version"])
	}
	if doc["$schema"] == nil {
		t.Fatal("no $schema")
	}
	runs, _ := doc["runs"].([]any)
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want 1", len(runs))
	}
	run := runs[0].(map[string]any)
	tool := run["tool"].(map[string]any)
	driver := tool["driver"].(map[string]any)
	if driver["name"] != "VirusAI" || driver["version"] != "0.2.0-beta.1" {
		t.Fatalf("driver = %v", driver)
	}
	rules, _ := driver["rules"].([]any)
	if len(rules) != 2 {
		t.Fatalf("rules = %d, want one per class (2)", len(rules))
	}
	results, _ := run["results"].([]any)
	if len(results) != 3 {
		t.Fatalf("results = %d, want one per finding (3)", len(results))
	}
	for _, r := range results {
		res := r.(map[string]any)
		fp, _ := res["partialFingerprints"].(map[string]any)
		if fp == nil || fp["virusaiFindingId/v1"] == nil {
			t.Fatalf("result has no fingerprint: %v", res)
		}
		if res["ruleId"] == nil || res["level"] == nil || res["message"] == nil {
			t.Fatalf("result is missing a required field: %v", res)
		}
		if _, ok := res["ruleIndex"]; !ok {
			t.Fatalf("result has no ruleIndex: %v", res)
		}
	}
}

func TestSarifLevelMapping(t *testing.T) {
	for _, tc := range []struct{ severity, want string }{
		{"critical", "error"}, {"high", "error"}, {"HIGH", "error"},
		{"medium", "warning"}, {"low", "note"}, {"", "note"}, {"nonsense", "note"},
	} {
		if got := SarifLevel(tc.severity); got != tc.want {
			t.Fatalf("SarifLevel(%q) = %q, want %q", tc.severity, got, tc.want)
		}
	}
}

func TestSarifRuleIDIsStableAndSafe(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"SQL Injection", "sql-injection"},
		{"  Reflected  XSS ", "reflected-xss"},
		{"CWE-79: XSS", "cwe-79-xss"},
		{"", "virusai-finding"},
		{"!!!", "virusai-finding"},
	} {
		if got := SarifRuleID(tc.in); got != tc.want {
			t.Fatalf("SarifRuleID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Two runs over the same data must produce byte-identical output, or a diff in
// CI is noise rather than a change.
func TestSarifIsDeterministic(t *testing.T) {
	at := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	a, err := SARIF(sarifFixture(), SarifOptions{GeneratedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	shuffled := sarifFixture()
	shuffled[0], shuffled[2] = shuffled[2], shuffled[0]
	b, err := SARIF(shuffled, SarifOptions{GeneratedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("the same findings in a different order produced different SARIF")
	}
}

// An empty run is still a valid document: a scan that found nothing has to be
// reportable.
func TestSarifEmptyRun(t *testing.T) {
	raw, err := SARIF(nil, SarifOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"results": []`) {
		t.Fatalf("empty run is not a valid document: %s", raw)
	}
	var doc SarifLog
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Runs) != 1 || len(doc.Runs[0].Results) != 0 {
		t.Fatalf("unexpected empty document: %+v", doc.Runs)
	}
}

// A finding with no target still gets a result; nothing is invented for it.
func TestSarifOmitsLocationWhenUnknown(t *testing.T) {
	raw, err := SARIF([]*db.DBFinding{{ID: 1, VulnClass: "XSS", Severity: "low"}}, SarifOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"locations"`) {
		t.Fatalf("a location was invented: %s", raw)
	}
}
