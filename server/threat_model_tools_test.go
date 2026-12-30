package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
)

// The three 019c tools over one run: not_found, section refusal, save, amend,
// and the fact that a second save keeps the amendments until they are folded.
func TestThreatModelToolsRoundTrip(t *testing.T) {
	s, m, _ := p4aHarness(t)
	task, err := m.CreateTask("019c threat model tools", "goal", nil, 0, 300)
	if err != nil {
		t.Fatal(err)
	}
	taskID, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID})
	get := func() (string, bool) {
		r, err := s.toolGetThreatModel().Call(ctx, json.RawMessage(`{"target":"acme.example"}`), nil)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		return r.Flatten(), r.IsError
	}

	// No model yet: a named not_found that carries the key, never a create.
	out, isErr := get()
	if !isErr || !strings.Contains(out, `no threat model for target "acme.example"`) {
		t.Fatalf("get on a missing model: err=%v %q", isErr, out)
	}

	// A body without the required sections is refused, and the refusal names them.
	r, err := s.toolSaveThreatModel().Call(ctx, json.RawMessage(`{"target":"acme.example","content":"# acme\n\n## Scope\nonly this\n"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsError {
		t.Fatal("incomplete model accepted")
	}
	if !strings.Contains(r.Flatten(), "Assets") || !strings.Contains(r.Flatten(), "Out of scope") {
		t.Fatalf("refusal does not name the missing sections: %q", r.Flatten())
	}

	// A complete body saves, and the mode is validated when given.
	body, _ := json.Marshal(map[string]string{"target": "https://ACME.example/", "content": fullThreatModelBody(), "mode": "standard"})
	r, err = s.toolSaveThreatModel().Call(ctx, body, nil)
	if err != nil || r.IsError {
		t.Fatalf("save: err=%v %q", err, r.Flatten())
	}
	if !strings.Contains(r.Flatten(), `saved for "acme.example"`) {
		t.Fatalf("save result does not show the normalised key: %q", r.Flatten())
	}

	// Read back: the body, no unfolded amendments.
	out, isErr = get()
	if isErr || !strings.Contains(out, "## Trust boundaries") || !strings.Contains(out, "amendments: none unfolded") {
		t.Fatalf("get after save: err=%v %q", isErr, out)
	}

	// Amend appends and attributes.
	r, err = s.toolAmendThreatModel().Call(ctx, json.RawMessage(`{"target":"acme.example","addendum":"New boundary: the webhook ingress."}`), nil)
	if err != nil || r.IsError {
		t.Fatalf("amend: err=%v %q", err, r.Flatten())
	}
	out, isErr = get()
	if isErr || !strings.Contains(out, "unfolded amendments (1)") || !strings.Contains(out, "New boundary: the webhook ingress.") {
		t.Fatalf("get after amend: err=%v %q", isErr, out)
	}

	// Amending a target with no model is not_found, not a create.
	r, err = s.toolAmendThreatModel().Call(ctx, json.RawMessage(`{"target":"beta.example","addendum":"x"}`), nil)
	if err != nil || !r.IsError || !strings.Contains(r.Flatten(), `no threat model for target "beta.example"`) {
		t.Fatalf("amend on a missing model: err=%v %q", err, r.Flatten())
	}

	// An empty addendum is refused.
	r, err = s.toolAmendThreatModel().Call(ctx, json.RawMessage(`{"target":"acme.example","addendum":"   "}`), nil)
	if err != nil || !r.IsError || !strings.Contains(r.Flatten(), "empty addendum") {
		t.Fatalf("empty addendum: err=%v %q", err, r.Flatten())
	}

	// A second save replaces the body but keeps the amendment: only an explicit
	// fold clears amendments.
	body, _ = json.Marshal(map[string]string{"target": "acme.example", "content": strings.Replace(fullThreatModelBody(), "Session cookies", "Session cookies and API keys", 1)})
	r, err = s.toolSaveThreatModel().Call(ctx, body, nil)
	if err != nil || r.IsError {
		t.Fatalf("second save: err=%v %q", err, r.Flatten())
	}
	out, _ = get()
	if !strings.Contains(out, "API keys") || !strings.Contains(out, "unfolded amendments (1)") {
		t.Fatalf("second save lost the body update or the amendment: %q", out)
	}
}

func fullThreatModelBody() string {
	return "# Target: acme\n\n## Scope\nEverything under acme.example.\n\n## Assets\nSession cookies.\n\n## Trust boundaries\nBrowser to edge.\n\n## Attack surfaces\n/login, /export.\n\n## Out of scope\nThird-party SSO.\n"
}

// The family wiring: the tools reach the roles that hunt and the manager, and
// nothing else, and the migration that grants the family is the same list.
func TestHuntingFamilyReachesHunters(t *testing.T) {
	s, _, _ := p4aHarness(t)
	ctx := context.Background()
	for _, role := range []string{"manager", "recon", "webapp", "api", "mobile", "cloud"} {
		for _, tool := range []string{"get_threat_model", "save_threat_model", "amend_threat_model"} {
			if !s.RoleAllowsTool(ctx, role, tool) {
				t.Fatalf("%s does not get %s", role, tool)
			}
		}
	}
	for _, role := range []string{"critic", "validator", "reporter", "qa"} {
		if s.RoleAllowsTool(ctx, role, "save_threat_model") {
			t.Fatalf("%s must not get the threat model tools", role)
		}
	}
}

// 019d T012 at the exposure layer: filing is the reporter's step, and a find-only
// role records candidates instead. Both halves are pinned, because taking
// report_finding away from hunters without giving them add_finding would leave
// them no way to record anything.
func TestReportFindingIsReporterOnly(t *testing.T) {
	s, _, _ := p4aHarness(t)
	ctx := context.Background()
	for _, role := range []string{"recon", "webapp", "api", "mobile", "cloud"} {
		if s.RoleAllowsTool(ctx, role, "report_finding") {
			t.Fatalf("%s must not receive report_finding", role)
		}
		if !s.RoleAllowsTool(ctx, role, "add_finding") {
			t.Fatalf("%s must receive add_finding (its only way to record a candidate)", role)
		}
	}
	for _, role := range []string{"reporter", "manager", "qa"} {
		if !s.RoleAllowsTool(ctx, role, "report_finding") {
			t.Fatalf("%s carries report and must receive report_finding", role)
		}
		if s.RoleAllowsTool(ctx, role, "add_finding") {
			t.Fatalf("%s must not receive add_finding", role)
		}
	}
	for _, role := range []string{"critic", "validator"} {
		if s.RoleAllowsTool(ctx, role, "report_finding") || s.RoleAllowsTool(ctx, role, "add_finding") {
			t.Fatalf("%s must receive neither filing nor discovery", role)
		}
	}
}

// The call-time gate skips a run with no role header, on the claim that the
// manifest keeps the filing tools away from such a run. This test records what
// actually happens: a role-less run is not filtered at all (filterToolsForRun
// returns the list unchanged, and TestRoleMissingKeepsLegacyToolsAndIsFlagged
// pins that contract), so the exclusion the claim needs does not exist. The gap
// is written up in the PR body rather than closed here, because closing it means
// changing a legacy contract that has its own test.
func TestRolelessRunFailsClosed(t *testing.T) {
	s, _, _ := p4aHarness(t)
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: 0, RoleMissing: true})
	in := s.orchestrationTools()
	out := filterToolsForRun(ctx, s.m.pg, in)
	// A run with no role fails closed: every role-gated tool is dropped and only
	// unclassified legacy tools survive. Default-open meant such a task took
	// every tool, including the ones a role exists to withhold.
	if len(out) >= len(in) {
		t.Fatalf("a role-less run kept its whole tool set (%d -> %d tools): default-open", len(in), len(out))
	}
	kept := map[string]bool{}
	for _, tool := range out {
		kept[tool.Name()] = true
	}
	// The floor role may report, so the report tool stays; a validate tool must
	// not, because the floor cannot validate.
	if !kept["update_finding_report"] {
		t.Fatal("the report tool was dropped from a role-less run; the floor role keeps it")
	}
	for name := range kept {
		if name == "validate_finding" || name == "critique_finding" {
			t.Fatalf("a role-less run reached %s; the floor role cannot validate", name)
		}
	}
	if err := agent.RequireStageForTool(ctx, nil, 0, "", "update_finding_report"); err != nil {
		t.Fatalf("role-less runs are gated at call time after all: %v", err)
	}
}
