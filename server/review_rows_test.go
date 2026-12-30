package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 024 T031: every review writes its row, and the row carries what the ladder
// needs to read it later - the verdict, the evidence paths, the kill conditions
// the reviewer stated, and the tier the review was about.

func findingTier(t *testing.T, pg *db.DB, id int64) string {
	t.Helper()
	var tier string
	if err := pg.QueryRow(`SELECT COALESCE(validation_tier, '') FROM findings WHERE id=$1`, id).Scan(&tier); err != nil {
		t.Fatalf("read tier: %v", err)
	}
	return tier
}

func tierEventCount(t *testing.T, pg *db.DB, id int64, eventType string) int {
	t.Helper()
	events, err := pg.TierHistory(context.Background(), id)
	if err != nil {
		t.Fatalf("tier history: %v", err)
	}
	var n int
	for _, e := range events {
		if e.EventType == eventType {
			n++
		}
	}
	return n
}

// A critique writes its row with the verdict, the kill conditions and the
// evidence paths the critic pointed at. No tier claim, so the tier is empty.
func TestCritiqueWritesItsReviewRow(t *testing.T) {
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t031 critique", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)

	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"reproduces only with a stale cookie"}],"verdict":"survives",`+
			`"evidence":[{"kind":"path","ref":"critique/headers.txt"},{"kind":"traffic","ref":"critique/req.http"}]}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d out=%v", code, out)
	}

	rows, err := pg.ListFindingReviews(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("want one review row, got %d", len(rows))
	}
	r := rows[0]
	if r.Stage != "critique" || r.Verdict != "survives" {
		t.Fatalf("row = %+v", r)
	}
	if r.KillConditions == "" || r.KillConditions == "[]" {
		t.Fatalf("critique row lost its kill condition: %q", r.KillConditions)
	}
	if r.Evidence == "" || r.Evidence == "[]" {
		t.Fatalf("critique row lost its evidence paths: %q", r.Evidence)
	}
	if r.Tier != "" {
		t.Fatalf("a critique makes no tier claim, row tier = %q", r.Tier)
	}
	if got := findingTier(t, pg, id); got != "" {
		t.Fatalf("a critique must not move the tier, got %q", got)
	}
}

// A validation that names a tier writes the row and moves the tier in the same
// transaction, so the row and the tier event cannot disagree.
func TestValidationWritesItsReviewRowWithTheTier(t *testing.T) {
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t031 validate", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)
	// The ladder starts at the finder's own assertion; a validator may not jump
	// from no tier straight to a proof tier.
	if ok, reason, err := pg.SetTier(context.Background(), id, "finder", "recon", db.TierSpecialistValidated, "specialist claim", "[]", true); err != nil || !ok {
		t.Fatalf("assert specialist_validated: ok=%v reason=%q err=%v", ok, reason, err)
	}

	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"replay fails clean"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d out=%v", code, out)
	}
	code, out = request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
		`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"},`+
			`{"name":"control","result":"the control returns 200 with no error"}],`+
			`"poc_artifact":"poc/2","replay_artifact":"clean/2","control_artifact":"control/2",`+
			`"verdict":"reproduced","tier":"replay_stable"}`)
	if code != http.StatusOK {
		t.Fatalf("validate: code=%d out=%v", code, out)
	}

	rows, err := pg.ListFindingReviews(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want a critique and a validation row, got %d", len(rows))
	}
	v := rows[1]
	if v.Stage != "validation" || v.Tier != db.TierReplayStable {
		t.Fatalf("validation row = %+v", v)
	}
	if v.Evidence == "" || v.Evidence == "[]" {
		t.Fatalf("validation row lost its evidence paths: %q", v.Evidence)
	}
	if got := findingTier(t, pg, id); got != db.TierReplayStable {
		t.Fatalf("finding tier = %q, want %q", got, db.TierReplayStable)
	}
	events, err := pg.TierHistory(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].ToTier != db.TierSpecialistValidated || events[1].ToTier != db.TierReplayStable {
		t.Fatalf("tier events = %+v", events)
	}
	if events[1].EventType != "tier" {
		t.Fatalf("the review's tier event is %q, want tier", events[1].EventType)
	}
}

// A validation with no tier claim still writes its row; the lifecycle moves and
// the tier stays where it was.
func TestValidationWithoutATierStillWritesTheRow(t *testing.T) {
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t031 no tier", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)

	code, _ := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"no replay"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d", code)
	}
	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
		`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],`+
			`"poc_artifact":"poc/3","replay_artifact":"clean/3","verdict":"reproduced"}`)
	if code != http.StatusOK {
		t.Fatalf("validate: code=%d out=%v", code, out)
	}
	rows, err := pg.ListFindingReviews(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1].Tier != "" {
		t.Fatalf("rows = %+v", rows)
	}
	if got := findingTier(t, pg, id); got != "" {
		t.Fatalf("tier moved without a claim: %q", got)
	}
}

// The refusals: no agent path reaches approved, and a validator cannot assert
// the finder's own specialist_validated. Both are recorded as violations, and
// neither leaves a review row behind.
func TestReviewTierRefusalsWriteNoRow(t *testing.T) {
	for _, tc := range []struct {
		name string
		tier string
	}{
		{"approved is a human decision", db.TierApproved},
		{"specialist_validated is the finder's own claim", db.TierSpecialistValidated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, m, request := p4aHarness(t)
			pg := m.pg
			task, err := m.CreateTaskWithOptions("t031 refusal", "goal", db.TaskCreateOptions{Role: "validator"})
			if err != nil {
				t.Fatal(err)
			}
			id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)

			code, _ := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
				`{"kill_conditions":[{"condition":"x"}],"verdict":"survives"}`)
			if code != http.StatusOK {
				t.Fatalf("critique: code=%d", code)
			}
			code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
				fmt.Sprintf(`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],`+
					`"poc_artifact":"poc/4","replay_artifact":"clean/4","verdict":"reproduced","tier":%q}`, tc.tier))
			if code != http.StatusForbidden {
				t.Fatalf("tier %q must be refused: code=%d out=%v", tc.tier, code, out)
			}
			rows, err := pg.ListFindingReviews(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 {
				t.Fatalf("a refused review must write no row; rows = %+v", rows)
			}
			if got := findingTier(t, pg, id); got != "" {
				t.Fatalf("a refused review moved the tier to %q", got)
			}
			if n := tierEventCount(t, pg, id, "violation"); n != 1 {
				t.Fatalf("want one violation row for the attempt, got %d", n)
			}
		})
	}
}

// An unknown tier is refused before any write, so a typo never becomes a row.
func TestValidationRejectsAnUnknownTier(t *testing.T) {
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t031 unknown tier", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)
	code, _ := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"x"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d", code)
	}
	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
		`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],`+
			`"poc_artifact":"poc/5","replay_artifact":"clean/5","verdict":"reproduced","tier":"poc_verifed"}`)
	if code != http.StatusForbidden {
		t.Fatalf("typo tier must be refused: code=%d out=%v", code, out)
	}
	rows, _ := pg.ListFindingReviews(context.Background(), id)
	if len(rows) != 1 {
		t.Fatalf("typo tier wrote a row: %+v", rows)
	}
}

// A validator cannot skip the finder's own assertion and land straight on a
// proof tier. The ladder refuses the jump, and nothing is written.
func TestValidationCannotSkipSpecialistValidated(t *testing.T) {
	_, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("t031 skip", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	id := reviewFinding(t, pg, delegateTaskID(task.ID), "finder", db.LifecycleCandidate)
	code, _ := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/critique", id),
		`{"kill_conditions":[{"condition":"x"}],"verdict":"survives"}`)
	if code != http.StatusOK {
		t.Fatalf("critique: code=%d", code)
	}
	code, out := request(http.MethodPost, fmt.Sprintf("/api/findings/%d/validate", id),
		`{"gates":[{"name":"replay","result":"pass"},{"name":"impact","result":"pass"}],`+
			`"poc_artifact":"poc/6","replay_artifact":"clean/6","verdict":"reproduced","tier":"replay_stable"}`)
	if code != http.StatusForbidden {
		t.Fatalf("skip from no tier must be refused: code=%d out=%v", code, out)
	}
	rows, _ := pg.ListFindingReviews(context.Background(), id)
	if len(rows) != 1 {
		t.Fatalf("refused skip wrote a row: %+v", rows)
	}
	if got := findingTier(t, pg, id); got != "" {
		t.Fatalf("refused skip moved the tier to %q", got)
	}
}
