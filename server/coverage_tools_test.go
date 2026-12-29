package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// 019e T016: update_coverage changes a cell that exists, refuses to invent one,
// and list_coverage reads the ledger with its gaps.
func TestCoverageTools(t *testing.T) {
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTaskWithOptions("019e coverage", "goal", db.TaskCreateOptions{Role: "recon"})
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ctx := delegateCtx(taskID, "recon-actor")

	// A cell that was never recorded: refused, and the refusal says what to do.
	res, err := s.toolUpdateCoverage().Call(ctx, json.RawMessage(`{"surface":"api.example.com","risk_area":"sqli","outcome":"no_issue_found","evidence":"10 payloads, all 400"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "record it first with record_coverage") {
		t.Fatalf("update of a missing cell: %q", res.Flatten())
	}

	// Record the cell, then update it in place.
	if err := s.m.pg.Assets().RecordCoverage(taskID, db.CoverageEntry{
		Surface: "api.example.com", RiskArea: "sqli", Outcome: db.OutcomeReported, Evidence: "initial", Worker: "recon",
	}); err != nil {
		t.Fatal(err)
	}
	res, err = s.toolUpdateCoverage().Call(ctx, json.RawMessage(`{"surface":"api.example.com","risk_area":"sqli","outcome":"no_issue_found","evidence":"10 payloads, all 400"}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("update of an existing cell: err=%v %q", err, res.Flatten())
	}
	ledger, err := s.m.pg.Assets().CoverageLedger(taskID)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range ledger.Entries {
		if e.Surface == "api.example.com" && e.RiskArea == "sqli" {
			found = true
			if e.Outcome != db.OutcomeNoIssueFound || e.Evidence != "10 payloads, all 400" {
				t.Fatalf("cell not updated in place: %+v", e)
			}
		}
	}
	if !found {
		t.Fatal("cell missing from the ledger after the update")
	}

	// An unknown outcome is refused with the allowed set.
	res, err = s.toolUpdateCoverage().Call(ctx, json.RawMessage(`{"surface":"api.example.com","risk_area":"sqli","outcome":"probably-fine"}`), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "unknown outcome") {
		t.Fatalf("unknown outcome: err=%v %q", err, res.Flatten())
	}

	// list_coverage returns the ledger for the run.
	res, err = s.toolListCoverage().Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("list_coverage: err=%v %q", err, res.Flatten())
	}
	if !strings.Contains(res.Flatten(), "api.example.com") || !strings.Contains(res.Flatten(), "risk_area") {
		t.Fatalf("list_coverage does not show the cell: %q", res.Flatten())
	}

	// A reporter has neither find nor validate and cannot update coverage.
	rep, err := m.CreateTaskWithOptions("019e coverage reporter", "goal", db.TaskCreateOptions{Role: "reporter"})
	if err != nil {
		t.Fatal(err)
	}
	repID, err := strconv.ParseInt(rep.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	repCtx := delegateCtx(repID, "reporter-actor")
	res, err = s.toolUpdateCoverage().Call(repCtx, json.RawMessage(`{"surface":"api.example.com","risk_area":"sqli","outcome":"no_issue_found"}`), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "lacks find or validate capability") {
		t.Fatalf("reporter updated coverage: err=%v %q", err, res.Flatten())
	}
}
