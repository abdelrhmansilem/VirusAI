package server

import (
	"context"
	"encoding/json"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
)

// 018 FR-004: a refused spawn is evidence, not prose. The tool audit row must
// carry outcome=refused with the machine-readable reason code, so "how often
// was an escalation attempt refused" is a query over the audit trail rather
// than a grep through detail text.
func TestRefusedSpawnIsAuditedWithReasonCode(t *testing.T) {
	s, _, root, taskID := squadTestHarness(t)
	// Give the root a scope so the child can widen it.
	rootScope, _ := json.Marshal([]map[string]string{{"kind": "root_domain", "value": "example.com"}})
	if _, err := s.m.PG().Exec(`UPDATE agent_nodes SET scope=$2 WHERE id=$1`, root.ID, string(rootScope)); err != nil {
		t.Fatal(err)
	}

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
	args := `{"name":"wider-child","task":"widen the scope","role":"reporter","skills":["s"],
		"scope":[{"kind":"root_domain","value":"example.com"},{"kind":"root_domain","value":"other.net"}]}`
	res, err := spawn.Call(ctx, json.RawMessage(args), nil)
	if err != nil {
		t.Fatalf("call error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("widening spawn was accepted: %s", res.Flatten())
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
	if reason != "scope_widening" {
		t.Fatalf("audit reason=%q want scope_widening", reason)
	}
	if code != "scope_widening" {
		t.Fatalf("audit error_code=%q want scope_widening", code)
	}

	// A successful call keeps its existing outcome value.
	for _, tl := range s.squadTools() {
		if tl.Name() != "view_agent_graph" {
			continue
		}
		if _, err := tl.Call(ctx, json.RawMessage(`{}`), nil); err != nil {
			t.Fatal(err)
		}
	}
	var successOutcome string
	if err := s.m.PG().QueryRow(`SELECT COALESCE(metadata->>'outcome','') FROM activity
		WHERE exploration_id=$1 AND tool='view_agent_graph' ORDER BY id DESC LIMIT 1`, expID).Scan(&successOutcome); err != nil {
		t.Fatal(err)
	}
	if successOutcome != "success" {
		t.Fatalf("successful call outcome=%q want success (existing values must not change)", successOutcome)
	}
}
