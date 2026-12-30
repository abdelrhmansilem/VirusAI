package report

import (
	"encoding/json"
	"strings"
	"testing"
)

// validPayload is the smallest report that should be accepted: every required
// field filled, eight metrics, nothing optional.
func validPayload() map[string]any {
	return map[string]any{
		"title":                      "Reflected XSS in search",
		"description":                "The q parameter is echoed unescaped into the results page.",
		"impact":                     "An attacker can run script in a victim's session.",
		"target":                     "https://app.example/search",
		"technical_analysis":         "q reaches the template without escaping.",
		"poc_description":            "Open the URL with a script payload in q.",
		"poc_script_code":            `curl -s 'https://app.example/search?q=<script>alert(1)</script>'`,
		"remediation_steps":          "Escape q in the template; add a regression test.",
		"evidence":                   "The response body contained <script>alert(1)</script> unescaped.",
		"assumptions":                "The victim visits the crafted URL.",
		"counterevidence":            "Tried CSP: no CSP header is set, so the payload runs.",
		"confidence":                 "high",
		"severity_change_conditions": "Becomes critical if the session cookie is readable.",
		"fix_effort":                 "low",
		"cvss_breakdown": map[string]string{
			"attack_vector": "N", "attack_complexity": "L", "privileges_required": "N",
			"user_interaction": "R", "scope": "C", "confidentiality": "L",
			"integrity": "L", "availability": "N",
		},
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	var verrs ValidationErrors
	if !asValidationErrors(err, &verrs) {
		t.Fatalf("error is not ValidationErrors: %v", err)
	}
	out := make([]string, 0, len(verrs))
	for _, e := range verrs {
		out = append(out, e.Field)
	}
	return out
}

func asValidationErrors(err error, out *ValidationErrors) bool {
	if verrs, ok := err.(ValidationErrors); ok {
		*out = verrs
		return true
	}
	return false
}

func TestParsePayloadAcceptsCompleteReport(t *testing.T) {
	p, err := ParsePayload(mustJSON(t, validPayload()), ValidationOptions{})
	if err != nil {
		t.Fatalf("complete report refused: %v", err)
	}
	if p.Vector == "" || p.Score <= 0 || p.Severity == "" {
		t.Fatalf("CVSS was not computed: vector=%q score=%v severity=%q", p.Vector, p.Score, p.Severity)
	}
	if !strings.HasPrefix(p.Vector, "CVSS:3.1/") {
		t.Fatalf("vector = %q, want a CVSS:3.1 string", p.Vector)
	}
}

func TestParsePayloadNamesEveryMissingField(t *testing.T) {
	_, err := ParsePayload(json.RawMessage(`{}`), ValidationOptions{})
	if err == nil {
		t.Fatal("an empty report was accepted")
	}
	fields := fieldsOf(t, err)
	want := []string{"title", "description", "impact", "target", "technical_analysis", "poc_description",
		"poc_script_code", "remediation_steps", "evidence", "assumptions", "counterevidence",
		"severity_change_conditions", "confidence", "fix_effort", "cvss_breakdown"}
	if len(fields) != len(want) {
		t.Fatalf("reported %d fields (%v), want %d", len(fields), fields, len(want))
	}
	seen := map[string]bool{}
	for _, f := range fields {
		seen[f] = true
	}
	for _, w := range want {
		if !seen[w] {
			t.Fatalf("%s was not reported; got %v", w, fields)
		}
	}
}

func TestParsePayloadBlankIsNotFilled(t *testing.T) {
	in := validPayload()
	in["counterevidence"] = "   \n\t "
	_, err := ParsePayload(mustJSON(t, in), ValidationOptions{})
	if err == nil {
		t.Fatal("whitespace-only counterevidence was accepted")
	}
	if fields := fieldsOf(t, err); len(fields) != 1 || fields[0] != "counterevidence" {
		t.Fatalf("reported %v, want only counterevidence", fields)
	}
}

func TestParsePayloadEnums(t *testing.T) {
	in := validPayload()
	in["confidence"] = "certain"
	in["fix_effort"] = "epic"
	_, err := ParsePayload(mustJSON(t, in), ValidationOptions{})
	fields := fieldsOf(t, err)
	// An invalid confidence is not "high", so the rationale is required too:
	// the caller gets both reasons in one call rather than one per retry.
	if len(fields) != 3 || fields[0] != "confidence" || fields[1] != "fix_effort" || fields[2] != "confidence_rationale" {
		t.Fatalf("reported %v, want confidence, fix_effort and confidence_rationale", fields)
	}
}

func TestParsePayloadRequiresRationaleBelowHigh(t *testing.T) {
	in := validPayload()
	in["confidence"] = "medium"
	_, err := ParsePayload(mustJSON(t, in), ValidationOptions{})
	fields := fieldsOf(t, err)
	if len(fields) != 1 || fields[0] != "confidence_rationale" {
		t.Fatalf("reported %v, want confidence_rationale", fields)
	}
	in["confidence_rationale"] = "Could not confirm the CSP header on the staging host."
	if _, err := ParsePayload(mustJSON(t, in), ValidationOptions{}); err != nil {
		t.Fatalf("rationale supplied but still refused: %v", err)
	}
}

func TestParsePayloadCVSSBreakdown(t *testing.T) {
	in := validPayload()
	delete(in["cvss_breakdown"].(map[string]string), "scope")
	_, err := ParsePayload(mustJSON(t, in), ValidationOptions{})
	if fields := fieldsOf(t, err); len(fields) != 1 || fields[0] != "cvss_breakdown" {
		t.Fatalf("a missing metric reported %v", fields)
	}
	if !strings.Contains(err.Error(), "S") {
		t.Fatalf("the message does not name the missing metric: %v", err)
	}

	in = validPayload()
	in["cvss_breakdown"].(map[string]string)["attack_vector"] = "X"
	_, err = ParsePayload(mustJSON(t, in), ValidationOptions{})
	if err == nil || !strings.Contains(err.Error(), "attack_vector") && !strings.Contains(err.Error(), "AV") {
		t.Fatalf("an invalid metric value was not named: %v", err)
	}

	in = validPayload()
	in["cvss_breakdown"].(map[string]string)["attackvector"] = "N"
	_, err = ParsePayload(mustJSON(t, in), ValidationOptions{})
	if err == nil || !strings.Contains(err.Error(), "attackvector") {
		t.Fatalf("a misspelled metric was silently ignored: %v", err)
	}
}

func TestParsePayloadExchangeIDs(t *testing.T) {
	exists := func(id string) (bool, error) { return id != "ghost", nil }
	base := validPayload()

	in := validPayload()
	in["http_exchange_ids"] = []string{"a", "a"}
	_, err := ParsePayload(mustJSON(t, in), ValidationOptions{ExchangeExists: exists})
	if err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatalf("a duplicate id was accepted: %v", err)
	}

	in = validPayload()
	in["http_exchange_ids"] = []string{"ghost"}
	_, err = ParsePayload(mustJSON(t, in), ValidationOptions{ExchangeExists: exists})
	if err == nil || !strings.Contains(err.Error(), "not traffic in this task") {
		t.Fatalf("an unknown id was accepted: %v", err)
	}

	in = validPayload()
	long := strings.Repeat("x", maxExchangeIDLen+1)
	in["http_exchange_ids"] = []string{long}
	_, err = ParsePayload(mustJSON(t, in), ValidationOptions{})
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("an oversized id was accepted: %v", err)
	}

	in = validPayload()
	ids := make([]string, 0, maxExchangeIDs+1)
	for i := 0; i <= maxExchangeIDs; i++ {
		ids = append(ids, "id-"+strings.Repeat("a", i+1))
	}
	in["http_exchange_ids"] = ids
	_, err = ParsePayload(mustJSON(t, in), ValidationOptions{})
	if err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("too many ids were accepted: %v", err)
	}

	in = validPayload()
	in["http_exchange_ids"] = []string{" ok-1 "}
	if _, err := ParsePayload(mustJSON(t, in), ValidationOptions{ExchangeExists: exists}); err != nil {
		t.Fatalf("a valid id was refused: %v", err)
	}
	_ = base
}

func TestParsePayloadCodeLocations(t *testing.T) {
	root := t.TempDir()
	base := validPayload()

	for _, tc := range []struct{ name, file, want string }{
		{"absolute", "/etc/passwd", "absolute"},
		{"escape", "../../etc/passwd", "escapes"},
		{"home", "~/secrets", "absolute"},
	} {
		in := validPayload()
		in["code_locations"] = []any{map[string]any{"file": tc.file}}
		_, err := ParsePayload(mustJSON(t, in), ValidationOptions{WorkspaceRoot: root})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}

	in := validPayload()
	in["code_locations"] = []any{map[string]any{"file": "web/app.py", "start_line": 9, "end_line": 4}}
	if _, err := ParsePayload(mustJSON(t, in), ValidationOptions{WorkspaceRoot: root}); err == nil || !strings.Contains(err.Error(), "before it starts") {
		t.Fatalf("an inverted line range was accepted: %v", err)
	}

	in = validPayload()
	in["code_locations"] = []any{map[string]any{"file": "web/app.py", "fix_after": "escape(q)"}}
	if _, err := ParsePayload(mustJSON(t, in), ValidationOptions{WorkspaceRoot: root}); err == nil || !strings.Contains(err.Error(), "fix_verification") {
		t.Fatalf("fix_after without a verification was accepted: %v", err)
	}

	in = validPayload()
	in["code_locations"] = []any{map[string]any{"file": "web/app.py", "fix_after": "escape(q)"}}
	in["fix_verification"] = "done"
	if _, err := ParsePayload(mustJSON(t, in), ValidationOptions{WorkspaceRoot: root}); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Fatalf("a one-word verification was accepted: %v", err)
	}

	in = validPayload()
	in["code_locations"] = []any{map[string]any{"file": "web/app.py", "fix_after": "escape(q)"}}
	in["fix_verification"] = "The escape closes the sink; I reviewed the other call sites for bypasses and preserved the search behaviour, checked by running the regression suite and the payload again."
	p, err := ParsePayload(mustJSON(t, in), ValidationOptions{WorkspaceRoot: root})
	if err != nil {
		t.Fatalf("a real verification was refused: %v", err)
	}
	if len(p.CodeLocations) != 1 || p.CodeLocations[0].File != "web/app.py" {
		t.Fatalf("locations = %+v", p.CodeLocations)
	}
	_ = base
}

func TestParsePayloadRefusesNonObject(t *testing.T) {
	if _, err := ParsePayload(json.RawMessage(`"just a string"`), ValidationOptions{}); err == nil {
		t.Fatal("a non-object payload was accepted")
	}
}
