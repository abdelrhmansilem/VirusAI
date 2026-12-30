package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T033: replay_stable needs the exact replay and the control baseline, and
// the refusal names whichever one is missing. "replay_stable is refused" does not
// tell a validator what to go and capture.

func replayHarness(t *testing.T) (*db.DB, int64, func(string) (int, map[string]any)) {
	t.Helper()
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t033 replay", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)
	ctx := context.Background()
	if ok, reason, err := pg.SetTier(ctx, id, "finder", "recon", db.TierSpecialistValidated, "mine", "[]", true); err != nil || !ok {
		t.Fatalf("specialist_validated: %s %v", reason, err)
	}
	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"the control answers the same way"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d out=%v", code, out)
	}
	post := func(body string) (int, map[string]any) {
		return request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id), body)
	}
	return pg, id, post
}

// Missing the replay: the refusal says so.
func TestReplayStableNeedsTheReplay(t *testing.T) {
	_, id, post := replayHarness(t)
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"},{"name":"control","result":"200"}],` +
		`"poc_artifact":"poc/1","replay_artifact":"","control_artifact":"control/1",` +
		`"verdict":"reproduced","tier":"replay_stable"}`)
	if code != http.StatusForbidden {
		t.Fatalf("want 403, got %d (%v)", code, out)
	}
	reason, _ := out["error"].(string)
	if !strings.Contains(reason, "replay_artifact") {
		t.Fatalf("the refusal does not name the replay: %v", out)
	}
	if rows, _ := testPGReviews(t, id); len(rows) != 1 {
		t.Fatalf("a refused claim wrote a row: %+v", rows)
	}
}

// Missing the control: the refusal names the control, not the replay.
func TestReplayStableNeedsTheControl(t *testing.T) {
	pg, id, post := replayHarness(t)
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"},{"name":"control","result":"200"}],` +
		`"poc_artifact":"poc/2","replay_artifact":"clean/2",` +
		`"verdict":"reproduced","tier":"replay_stable"}`)
	if code != http.StatusForbidden {
		t.Fatalf("want 403, got %d (%v)", code, out)
	}
	reason, _ := out["error"].(string)
	if !strings.Contains(reason, "control_artifact") {
		t.Fatalf("the refusal does not name the control: %v", out)
	}
	if got := findingTier(t, pg, id); got != db.TierSpecialistValidated {
		t.Fatalf("tier moved on a refused claim: %q", got)
	}
}

// Missing the control gate: the artifacts alone are not the record of what the
// control showed.
func TestReplayStableNeedsTheControlGate(t *testing.T) {
	_, id, post := replayHarness(t)
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],` +
		`"poc_artifact":"poc/3","replay_artifact":"clean/3","control_artifact":"control/3",` +
		`"verdict":"reproduced","tier":"replay_stable"}`)
	if code != http.StatusForbidden {
		t.Fatalf("want 403, got %d (%v)", code, out)
	}
	reason, _ := out["error"].(string)
	if !strings.Contains(reason, "control") {
		t.Fatalf("the refusal does not name the control gate: %v", out)
	}
	if rows, _ := testPGReviews(t, id); len(rows) != 1 {
		t.Fatalf("a refused claim wrote a row: %+v", rows)
	}
}

// With both halves the tier lands, and the row carries both evidence kinds.
func TestReplayStableWithBothHalves(t *testing.T) {
	pg, id, post := replayHarness(t)
	code, out := post(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"},{"name":"control","result":"the control returns 200 with no error"}],` +
		`"poc_artifact":"poc/4","replay_artifact":"clean/4","control_artifact":"control/4",` +
		`"verdict":"reproduced","tier":"replay_stable"}`)
	if code != http.StatusOK {
		t.Fatalf("validate: code=%d out=%v", code, out)
	}
	if got, _ := out["tier"].(string); got != db.TierReplayStable {
		t.Fatalf("response tier = %v", out["tier"])
	}
	if got := findingTier(t, pg, id); got != db.TierReplayStable {
		t.Fatalf("finding tier = %q", got)
	}
	rows, err := pg.ListFindingReviews(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-1]
	if !strings.Contains(last.Evidence, `"kind": "control"`) && !strings.Contains(last.Evidence, `"kind":"control"`) {
		t.Fatalf("the row has no control evidence: %s", last.Evidence)
	}
}

func testPGReviews(t *testing.T, id int64) ([]db.FindingReview, error) {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Fatal(err)
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pg.Close() })
	return pg.ListFindingReviews(context.Background(), id)
}
