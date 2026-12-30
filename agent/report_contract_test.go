package agent

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// contractTool builds a task-backed report_finding with the host checks a real
// run supplies: a workspace root and a traffic store that knows two ids.
func contractTool(t *testing.T, root string) (*ToolSet, *db.DB) {
	t.Helper()
	d := testDB(t)
	task, err := d.CreateTask("report contract", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.DeleteTask(task.ID) })
	ts := NewToolSet(nil, "")
	ts.ts, ts.taskID = d.Exploration(task.ExplorationID), task.ID
	ts.worker = "fixture"
	ts.notifyFinding = func(int64, string) {}
	ts.SetReportValidation(ReportValidation{
		WorkspaceRoot: func() string { return root },
		ExchangeExists: func(id string) (bool, error) {
			switch id {
			case "real-1", "real-2":
				return true, nil
			case "boom":
				return false, errors.New("traffic store unavailable")
			}
			return false, nil
		},
	})
	return ts, d
}

func callReport(t *testing.T, ts *ToolSet, payload map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ts.addFinding().Call(t.Context(), raw, nil)
	if err != nil {
		t.Fatalf("tool error: %v", err)
	}
	return res.Flatten()
}

// T010: a blank proof is refused, and the message says which field.
func TestBlankPocRefused(t *testing.T) {
	ts, _ := contractTool(t, t.TempDir())
	out := callReport(t, ts, completeReport(map[string]any{"poc_script_code": "  "}))
	if !strings.HasPrefix(out, "the finding was not filed") || !strings.Contains(out, "poc_script_code") {
		t.Fatalf("a blank PoC was not refused by name: %s", out)
	}
}

// T010: counterevidence is required, not optional.
func TestBlankCounterevidenceRefused(t *testing.T) {
	ts, _ := contractTool(t, t.TempDir())
	out := callReport(t, ts, completeReport(map[string]any{"counterevidence": ""}))
	if !strings.Contains(out, "counterevidence") || !strings.Contains(out, "ruled out") {
		t.Fatalf("blank counterevidence was not refused with its reason: %s", out)
	}
}

// T010 / FR-008: an id that is not this run's traffic is refused.
func TestFakeExchangeRefused(t *testing.T) {
	ts, _ := contractTool(t, t.TempDir())
	out := callReport(t, ts, completeReport(map[string]any{"http_exchange_ids": []any{"real-1", "made-up"}}))
	if !strings.Contains(out, "made-up") || !strings.Contains(out, "not traffic in this task") {
		t.Fatalf("a fabricated exchange id was accepted: %s", out)
	}
	// A store that cannot answer is a refusal, not a pass.
	out = callReport(t, ts, completeReport(map[string]any{"http_exchange_ids": []any{"boom"}}))
	if !strings.Contains(out, "could not check") {
		t.Fatalf("an unverifiable id was accepted: %s", out)
	}
	if out := callReport(t, ts, completeReport(map[string]any{"http_exchange_ids": []any{"real-1", "real-2"}})); !strings.HasPrefix(out, "finding recorded: ") {
		t.Fatalf("real ids were refused: %s", out)
	}
}

// T010 / FR-009: an absolute path or an escape is refused.
func TestAbsolutePathRefused(t *testing.T) {
	ts, _ := contractTool(t, t.TempDir())
	for _, file := range []string{"/etc/passwd", "../../secrets.env"} {
		out := callReport(t, ts, completeReport(map[string]any{"code_locations": []any{map[string]any{"file": file}}}))
		if !strings.HasPrefix(out, "the finding was not filed") {
			t.Fatalf("%s was accepted: %s", file, out)
		}
	}
	if out := callReport(t, ts, completeReport(map[string]any{"code_locations": []any{map[string]any{"file": "web/app.py"}}})); !strings.HasPrefix(out, "finding recorded: ") {
		t.Fatalf("a relative path was refused: %s", out)
	}
}

// T010 / FR-010: a fix without a verification is refused, and a real one passes.
func TestFixVerificationRequired(t *testing.T) {
	ts, _ := contractTool(t, t.TempDir())
	loc := []any{map[string]any{"file": "web/app.py", "fix_after": "escape(q)"}}
	out := callReport(t, ts, completeReport(map[string]any{"code_locations": loc}))
	if !strings.Contains(out, "fix_verification") {
		t.Fatalf("a fix with no verification was accepted: %s", out)
	}
	out = callReport(t, ts, completeReport(map[string]any{
		"code_locations":   loc,
		"fix_verification": "The escape closes the sink; I reviewed the sibling call sites for bypasses and preserved the search behaviour, checked by running the regression suite and replaying the payload.",
	}))
	if !strings.HasPrefix(out, "finding recorded: ") {
		t.Fatalf("a real verification was refused: %s", out)
	}
}

// T007: the finding carries the engine's vector, score and severity, and the
// severity column agrees with the score rather than with anything the caller said.
func TestReportStoresComputedCVSS(t *testing.T) {
	ts, d := contractTool(t, t.TempDir())
	out := callReport(t, ts, completeReport(map[string]any{"severity": "critical"}))
	if !strings.HasPrefix(out, "finding recorded: ") {
		t.Fatalf("complete report refused: %s", out)
	}
	var recorded struct {
		FindingID int64 `json:"finding_id,string"`
	}
	if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[1]), &recorded); err != nil {
		t.Fatal(err)
	}
	var vector, severity, confidence string
	var score float64
	if err := d.QueryRow(`SELECT cvss_vector, cvss_score, severity, confidence FROM findings WHERE id=$1`, recorded.FindingID).
		Scan(&vector, &score, &severity, &confidence); err != nil {
		t.Fatal(err)
	}
	// AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N is 7.5 - high, not the "critical" sent.
	if vector != "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N" || score != 7.5 {
		t.Fatalf("stored %s / %v, want the computed vector and 7.5", vector, score)
	}
	if severity != "high" {
		t.Fatalf("severity = %q, want the label computed from the score (high)", severity)
	}
	if confidence != "high" {
		t.Fatalf("confidence = %q, want high", confidence)
	}
}
