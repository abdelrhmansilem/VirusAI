package agent

// 019 T026 open question 1: the refusal at agent/tools.go:1487 had no test. A
// chat caller can reach report_finding with no task context; the tool must refuse
// with a hand-off it can act on, not write a finding that belongs to no task.

import (
	"strings"
	"testing"
)

// A payload that satisfies the required fields, so the only thing standing
// between it and a write is the missing task context.
const reportWithoutTaskPayload = `{
  "title": "IDOR on /api/invoices",
  "description": "invoice ids are sequential and not tenant-scoped",
  "impact": "one tenant reads another tenant's invoices",
  "target": "https://acme.example",
  "technical_analysis": "the handler selects by id without a tenant predicate",
  "poc_description": "request id 1002 as tenant B",
  "poc_script_code": "curl -H 'Cookie: t=B' https://acme.example/api/invoices/1002",
  "remediation_steps": "scope the query by tenant id",
  "evidence": "response body contained tenant A's invoice",
  "assumptions": "ids are guessable",
  "counterevidence": "none found",
  "confidence": "high",
  "severity_change_conditions": "none",
  "fix_effort": "low",
  "cvss_breakdown": {"attack_vector":"N","attack_complexity":"L","privileges_required":"L","user_interaction":"N","scope":"U","confidentiality":"H","integrity":"N","availability":"N"}
}`

func TestReportFindingWithoutTaskContextIsRefused(t *testing.T) {
	// No exploration store: this is the platform-conversation shape, where the
	// agent has tools but no task to write into.
	tsx := NewToolSet(nil, "worker")
	res := callGuardTool(t, tsx.addFinding(), reportWithoutTaskPayload)
	if !res.IsError {
		t.Fatalf("report_finding wrote a finding with no task context: %q", res.Flatten())
	}
	text := res.Flatten()
	if !strings.Contains(text, "requires a task context") {
		t.Fatalf("refusal does not name the cause: %q", text)
	}
	// The refusal has to be actionable: name the tool that carries the finding
	// into a task, and the one that binds evidence afterwards.
	for _, want := range []string{"add_task_hint", "bind_finding_traffic"} {
		if !strings.Contains(text, want) {
			t.Fatalf("refusal does not point at %s: %q", want, text)
		}
	}
}
