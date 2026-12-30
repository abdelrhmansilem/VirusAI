package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

// 020b T004 / FR-007: report_finding ignores a score the model sent, records the
// attempt, and says so in the result. The schema does not offer these fields, so
// a payload carrying them is a model writing past its tool - exactly the case the
// audit row exists for.
func TestReportFindingIgnoresModelSuppliedScore(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("score override", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	ts := NewToolSet(nil, "")
	ts.ts, ts.taskID = d.Exploration(task.ExplorationID), task.ID
	ts.worker = "fixture"
	ts.notifyFinding = func(int64, string) {}

	payload := completeReport(map[string]any{
		"cvss_score": 9.8,
		"cvss":       map[string]any{"score": 9.8, "vector": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"},
	})
	raw, merr := json.Marshal(payload)
	if merr != nil {
		t.Fatal(merr)
	}
	res, err := ts.addFinding().Call(t.Context(), raw, nil)
	if err != nil {
		t.Fatalf("report_finding rejected a payload it should have cleaned: %v %s", err, res.Flatten())
	}
	text := res.Flatten()
	if !strings.HasPrefix(text, "finding recorded: ") {
		t.Fatalf("report_finding did not record: %s", text)
	}
	var out struct {
		FindingID    int64                           `json:"finding_id,string"`
		ScoreIgnored []struct{ Field, Value string } `json:"score_ignored"`
		ScoreNote    string                          `json:"score_note"`
	}
	if err := json.Unmarshal([]byte(strings.SplitN(text, "\n", 2)[1]), &out); err != nil {
		t.Fatal(err)
	}
	if out.FindingID == 0 {
		t.Fatalf("no finding id in %s", text)
	}
	fields := make([]string, 0, len(out.ScoreIgnored))
	for _, sc := range out.ScoreIgnored {
		fields = append(fields, sc.Field)
	}
	want := map[string]bool{"cvss_score": true, "cvss": true, "cvss.score": true, "cvss.vector": true}
	if len(fields) != len(want) {
		t.Fatalf("score_ignored fields = %v, want %v", fields, want)
	}
	for _, f := range fields {
		if !want[f] {
			t.Fatalf("score_ignored fields = %v, want %v", fields, want)
		}
	}
	if out.ScoreNote == "" {
		t.Fatal("the model is not told its score was ignored")
	}

	var score *float64
	var vector string
	if err := d.QueryRow(`SELECT cvss_score, cvss_vector FROM findings WHERE id=$1`, out.FindingID).Scan(&score, &vector); err != nil {
		t.Fatal(err)
	}
	if score == nil || *score == 9.8 {
		t.Fatalf("the model's 9.8 was applied: score=%v", score)
	}
	// CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N is 7.5; the supplied 9.8
	// describes a different vector (integrity high) that was never in the payload.
	if vector != "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N" {
		t.Fatalf("stored vector = %q, want the one built from the validated metrics", vector)
	}
	if *score != 7.5 {
		t.Fatalf("stored score = %v, want 7.5 computed from the metrics", *score)
	}

	var rows int
	if err := d.QueryRow(`SELECT count(*) FROM finding_score_overrides WHERE finding_id=$1`, out.FindingID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 4 {
		t.Fatalf("recorded %d override rows, want 4", rows)
	}
}

// A clean payload stays clean: no audit row, no note. Otherwise the record would
// accuse every honest caller of the same thing.
func TestReportFindingWithoutScoreRecordsNothing(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("no score", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	ts := NewToolSet(nil, "")
	ts.ts, ts.taskID = d.Exploration(task.ExplorationID), task.ID
	ts.worker = "fixture"
	ts.notifyFinding = func(int64, string) {}

	res, err := ts.addFinding().Call(t.Context(), reportJSON(t, map[string]any{"description": "clean fixture"}), nil)
	if err != nil {
		t.Fatalf("clean report rejected: %v %s", err, res.Flatten())
	}
	if strings.Contains(res.Flatten(), "score_note") {
		t.Fatalf("a clean report carries a score note: %s", res.Flatten())
	}
	var rows int
	if err := d.QueryRow(`SELECT count(*) FROM finding_score_overrides o JOIN findings f ON f.id=o.finding_id WHERE f.summary='clean fixture'`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("%d override rows for a clean report", rows)
	}
}
