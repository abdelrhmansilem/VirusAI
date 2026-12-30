package headless

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestJSONLinesShape covers FR-003: one object per line, each with the four
// fields a wrapper can rely on, and nothing written to stdout when the run is
// attached to a terminal.
func TestJSONLinesShape(t *testing.T) {
	var lines, summary bytes.Buffer
	now := time.Date(2026, 12, 30, 15, 4, 5, 0, time.UTC)
	out := &Output{Lines: &lines, Summary: &summary, RunID: "run-7", JSON: true, Now: func() time.Time { return now }}

	if err := out.Event("run_started", map[string]any{"targets": 2}); err != nil {
		t.Fatalf("Event: %v", err)
	}
	if err := out.Event("finding", nil); err != nil {
		t.Fatalf("Event with no payload: %v", err)
	}
	got := strings.Split(strings.TrimSpace(lines.String()), "\n")
	if len(got) != 2 {
		t.Fatalf("wrote %d lines, want 2: %q", len(got), lines.String())
	}
	var ev Event
	if err := json.Unmarshal([]byte(got[0]), &ev); err != nil {
		t.Fatalf("line is not JSON: %v", err)
	}
	if ev.Type != "run_started" || ev.RunID != "run-7" || ev.Timestamp != now.Format(time.RFC3339) {
		t.Fatalf("event = %+v", ev)
	}
	if ev.Data == nil {
		t.Fatal("data is absent from the line")
	}
	var second Event
	if err := json.Unmarshal([]byte(got[1]), &second); err != nil {
		t.Fatalf("second line is not JSON: %v", err)
	}
	if second.Data == nil {
		t.Fatal("an event with no payload lost its data field")
	}

	// A terminal run writes no JSON lines at all.
	lines.Reset()
	terminal := &Output{Lines: &lines, Summary: &summary, RunID: "run-7", JSON: false}
	if err := terminal.Event("run_started", nil); err != nil {
		t.Fatalf("Event in terminal mode: %v", err)
	}
	if lines.Len() != 0 {
		t.Fatalf("terminal mode wrote %q to stdout", lines.String())
	}
}

// TestExitCodes pins every case of the rewritten FR-004, because the mapping is
// the one thing every consumer of this CLI reads: 0 only for a run that
// finished, closed its coverage and found nothing; 1 for a run that did not
// finish; 2 for findings; 3 for a finished run that covered less than it said.
func TestExitCodes(t *testing.T) {
	cases := []struct {
		name    string
		out     Outcome
		want    int
		summary string
	}{
		{"complete and clean", Outcome{}, ExitClean, "No findings in what was analyzed"},
		{"findings", Outcome{Findings: 3}, ExitNotPass, "3 finding(s)"},
		{"findings plus incomplete", Outcome{Findings: 1, CoverageIncomplete: true}, ExitNotPass, "Incomplete:"},
		{"incomplete and clean", Outcome{CoverageIncomplete: true}, ExitIncomplete, "Incomplete:"},
		{"budget exhausted", Outcome{BudgetExhausted: true}, ExitIncomplete, "Incomplete:"},
		{"did not finish", Outcome{TimedOut: true}, ExitNotFinished, "did not finish"},
		{"failed", Outcome{Failed: true}, ExitNotFinished, "failed"},
		{"failed with findings", Outcome{Failed: true, Findings: 2}, ExitNotFinished, "failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var summary bytes.Buffer
			code := tc.out.Summarize(&Output{Summary: &summary})
			if code != tc.want {
				t.Fatalf("code = %d, want %d", code, tc.want)
			}
			if !strings.Contains(summary.String(), tc.summary) {
				t.Fatalf("summary = %q, want it to mention %q", summary.String(), tc.summary)
			}
		})
	}
}

// TestExitZeroIsOnlyComplete pins the property the mapping exists for: no
// combination of findings, budget exhaustion or coverage gaps may produce a 0,
// so a green job is always a complete and clean run.
func TestExitZeroIsOnlyComplete(t *testing.T) {
	for _, out := range []Outcome{
		{Findings: 1},
		{BudgetExhausted: true},
		{CoverageIncomplete: true},
		{Findings: 1, BudgetExhausted: true, CoverageIncomplete: true},
	} {
		if code := out.ExitCode(); code == ExitClean {
			t.Fatalf("%+v exited 0", out)
		}
	}
}

// TestIncompleteReason covers the second question the summary answers: which
// reason made a finished run not pass. It is data, not the code, because the
// code cannot carry three reasons at once.
func TestIncompleteReason(t *testing.T) {
	cases := []struct {
		name string
		out  Outcome
		want string
	}{
		{"budget", Outcome{BudgetExhausted: true}, "budget was exhausted"},
		{"coverage", Outcome{CoverageIncomplete: true}, "coverage gaps"},
		{"timeout", Outcome{TimedOut: true}, "timeout"},
		{"complete", Outcome{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			incomplete, reason := tc.out.Incomplete()
			if tc.want == "" {
				if incomplete {
					t.Fatalf("a complete run reported %q", reason)
				}
				return
			}
			if !incomplete {
				t.Fatal("the run was not reported incomplete")
			}
			if !strings.Contains(reason, tc.want) {
				t.Fatalf("reason = %q, want it to mention %q", reason, tc.want)
			}
		})
	}
}
