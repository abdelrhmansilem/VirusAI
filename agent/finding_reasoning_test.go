package agent

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// Pure: the strict contract (020b) requires counterevidence, and keeps
// confidence_rationale optional because it is only required below high.
func TestReportFindingSchemaStrictFields(t *testing.T) {
	schema := NewToolSet(nil, "").addFinding().InputSchema()
	props, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]string)
	for _, name := range []string{"title", "description", "impact", "target", "technical_analysis",
		"poc_description", "poc_script_code", "remediation_steps", "evidence", "assumptions",
		"counterevidence", "confidence", "severity_change_conditions", "fix_effort", "cvss_breakdown"} {
		if !slices.Contains(required, name) {
			t.Fatalf("%s must be required: %v", name, required)
		}
	}
	for _, name := range []string{"counterevidence", "confidence_rationale"} {
		p, ok := props[name].(map[string]any)
		if !ok {
			t.Fatalf("report_finding schema missing %s", name)
		}
		if p["type"] != "string" {
			t.Fatalf("%s type = %v, want string", name, p["type"])
		}
	}
	if slices.Contains(required, "confidence_rationale") {
		t.Fatalf("confidence_rationale must stay optional: %v", required)
	}
	if _, ok := props["severity"]; ok {
		t.Fatal("severity must not be a model-supplied field: it is derived from the score")
	}
}

// PG: the tool passes both fields into storage, and omitting them never blocks
// a finding.
func TestReportFindingStoresReasoningFields(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("reasoning fields", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	ts := NewToolSet(nil, "")
	ts.ts, ts.taskID = d.Exploration(task.ExplorationID), task.ID
	for _, tc := range []struct {
		extra     map[string]any
		counter   string
		rationale string
	}{
		{map[string]any{"counterevidence": "WAF blocked 4 of 5 encodings", "confidence": "medium", "confidence_rationale": "the 5th returned the other tenant's row"}, "WAF blocked 4 of 5 encodings", "the 5th returned the other tenant's row"},
		{map[string]any{"counterevidence": "only one encoding was tried, and it was rejected", "confidence": "high"}, "only one encoding was tried, and it was rejected", ""},
	} {
		res, err := ts.addFinding().Call(t.Context(), reportJSON(t, tc.extra), nil)
		if err != nil || !strings.HasPrefix(res.Flatten(), "finding recorded: ") {
			t.Fatalf("report_finding rejected: %v %s", err, res.Flatten())
		}
		var out db.RecordedFinding
		if err := json.Unmarshal([]byte(strings.SplitN(res.Flatten(), "\n", 2)[1]), &out); err != nil {
			t.Fatal(err)
		}
		f, err := d.GetFinding(out.FindingID)
		if err != nil || f == nil {
			t.Fatalf("GetFinding: %v %v", f, err)
		}
		if f.Counterevidence != tc.counter || f.ConfidenceRationale != tc.rationale {
			t.Fatalf("stored (%q, %q), want (%q, %q)", f.Counterevidence, f.ConfidenceRationale, tc.counter, tc.rationale)
		}
	}
}
