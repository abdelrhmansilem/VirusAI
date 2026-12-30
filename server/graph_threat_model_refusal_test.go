package server

import (
	"context"
	"encoding/json"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
)

// 018 FR-004, second gate: the threat-model refusal on create_agent is a
// contract refusal like a scope widening, so it must record the same row shape
// (outcome=refused plus a reason code) rather than reading as a plain failure.
func TestThreatModelRefusalIsAuditedWithReasonCode(t *testing.T) {
	s, _, _, taskID := squadTestHarness(t)

	var spawn actool.CoreTool
	for _, tl := range s.squadTools() {
		if tl.Name() == "create_agent" {
			spawn = tl
		}
	}
	if spawn == nil {
		t.Fatal("create_agent not in squadTools")
	}
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID})
	// A hunter role with no threat model saved for this run.
	res, err := spawn.Call(ctx, json.RawMessage(`{"name":"hunter","task":"hunt the login flow","role":"recon","skills":["s"]}`), nil)
	if err != nil {
		t.Fatalf("call error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("hunter spawn without a threat model was accepted: %s", res.Flatten())
	}

	var expID int64
	if err := s.m.PG().QueryRow(`SELECT exploration_id FROM tasks WHERE id=$1`, taskID).Scan(&expID); err != nil {
		t.Fatal(err)
	}
	var outcome, reason, code string
	if err := s.m.PG().QueryRow(`SELECT COALESCE(metadata->>'outcome',''), COALESCE(metadata->>'reason',''),
		COALESCE(metadata->>'error_code','')
		FROM activity WHERE exploration_id=$1 AND tool='create_agent' ORDER BY id DESC LIMIT 1`, expID).
		Scan(&outcome, &reason, &code); err != nil {
		t.Fatal(err)
	}
	if outcome != "refused" {
		t.Fatalf("audit outcome=%q want refused", outcome)
	}
	if reason != "threat_model_required" {
		t.Fatalf("audit reason=%q want threat_model_required", reason)
	}
	if code != reason {
		t.Fatalf("audit error_code=%q want it to match the reason %q", code, reason)
	}
}
