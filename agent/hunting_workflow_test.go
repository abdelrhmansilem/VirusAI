package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// T011: each stage belongs to one capability.
func TestStageCapabilities(t *testing.T) {
	want := map[HuntStage]string{
		StageDiscovery:  "find",
		StageValidation: "validate",
		StageReporting:  "report",
	}
	for stage, capability := range want {
		got, err := stage.Capability()
		if err != nil || got != capability {
			t.Fatalf("%s -> %q %v, want %q", stage, got, err, capability)
		}
	}
	if _, err := HuntStage("guesswork").Capability(); err == nil {
		t.Fatal("unknown stage accepted")
	}

	// A tool that is not a chain step is not gated.
	if _, ok := StageOfTool("traffic_search"); ok {
		t.Fatal("traffic_search treated as a chain step")
	}
	if stage, ok := StageOfTool("report_finding"); !ok || stage != StageReporting {
		t.Fatalf("report_finding -> %v %v", stage, ok)
	}
	if stage, ok := StageOfTool("add_finding"); !ok || stage != StageDiscovery {
		t.Fatalf("add_finding -> %v %v", stage, ok)
	}
}

// T015: TestFinderCannotFile. A find-only role is refused at the reporting
// stage and allowed at discovery; a reporter is the mirror image.
func TestFinderCannotFile(t *testing.T) {
	ctx := context.Background()

	finder := WithRunInfo(ctx, RunInfo{TaskID: 1, Role: "recon"})
	err := RequireStageForTool(finder, nil, 1, "hunter-a", "report_finding")
	if err == nil || !strings.Contains(err.Error(), `role "recon" cannot act at the reporting stage`) {
		t.Fatalf("a finder was allowed to file: %v", err)
	}
	if !strings.Contains(err.Error(), `"report"`) {
		t.Fatalf("refusal does not name the capability: %v", err)
	}
	// The hunter's own entry point stays open.
	if err := RequireStageForTool(finder, nil, 1, "hunter-a", "add_finding"); err != nil {
		t.Fatalf("a finder was refused discovery: %v", err)
	}
	// Validation is not the finder's either.
	if err := RequireStageForTool(finder, nil, 1, "hunter-a", "validate_finding"); err == nil {
		t.Fatal("a finder was allowed to validate")
	}

	reporter := WithRunInfo(ctx, RunInfo{TaskID: 1, Role: "reporter"})
	if err := RequireStageForTool(reporter, nil, 1, "reporter-1", "report_finding"); err != nil {
		t.Fatalf("the reporter was refused filing: %v", err)
	}
	if err := RequireStageForTool(reporter, nil, 1, "reporter-1", "add_finding"); err == nil {
		t.Fatal("the reporter was allowed to record a candidate")
	}

	// A run with no role header is not gated: chat and legacy runs have no role
	// to check, and their tools are filtered by the role manifest instead.
	if err := RequireStageForTool(ctx, nil, 1, "", "report_finding"); err != nil {
		t.Fatalf("a role-less run was gated: %v", err)
	}

	// A tool outside the chain is never gated, whatever the role.
	if err := RequireStageForTool(finder, nil, 1, "hunter-a", "traffic_search"); err != nil {
		t.Fatalf("a non-chain tool was gated: %v", err)
	}
}

// T011: a tool with more than one qualifying capability is granted by either of
// them, and the refusal names both. record_coverage is the one such tool: the
// plan opens a coverage cell to a finder or a reviewer (plan.md section 6).
func TestRecordCoverageIsOpenToFinderOrReviewer(t *testing.T) {
	ctx := context.Background()
	for _, role := range []string{"recon", "critic", "validator", "qa"} {
		if err := RequireStageForTool(WithRunInfo(ctx, RunInfo{TaskID: 1, Role: role}), nil, 1, "a", "record_coverage"); err != nil {
			t.Fatalf("%s was refused a coverage cell: %v", role, err)
		}
	}
	err := RequireStageForTool(WithRunInfo(ctx, RunInfo{TaskID: 1, Role: "reporter"}), nil, 1, "r", "record_coverage")
	if err == nil {
		t.Fatal("a reporter was allowed to record a coverage cell")
	}
	if !strings.Contains(err.Error(), `"find" or "validate"`) {
		t.Fatalf("the refusal does not name both qualifying capabilities: %v", err)
	}
}

// T011: the stage map covers only the tools whose access the manifest states as
// a capability rule. The four it leaves out have a different rule, and gating
// them here would contradict it - a finder attaching its own evidence, a
// manager listing coverage, a reporter inserting assets. This test is the half
// that keeps them out; server.TestStageMapMatchesManifest is the other half,
// asserting the tools that are in the map are gated the same way there.
func TestStageMapExcludesToolsWithOtherRules(t *testing.T) {
	ctx := context.Background()
	finder := WithRunInfo(ctx, RunInfo{TaskID: 1, Role: "recon"})
	reporter := WithRunInfo(ctx, RunInfo{TaskID: 1, Role: "reporter"})
	for _, tool := range []string{"attach_evidence", "list_coverage", "update_coverage", "insert_assets"} {
		if stage, ok := StageOfTool(tool); ok {
			t.Fatalf("%s is still a stage step (%s); its rule belongs to the manifest", tool, stage)
		}
		if err := RequireStageForTool(finder, nil, 1, "hunter-a", tool); err != nil {
			t.Fatalf("a finder was refused %s: %v", tool, err)
		}
		if err := RequireStageForTool(reporter, nil, 1, "reporter-1", tool); err != nil {
			t.Fatalf("a reporter was refused %s: %v", tool, err)
		}
	}
}

// T011: the stage gate reads the same seed catalog the state machine does, so a
// role's capability and its stage access cannot disagree for any seeded role.
func TestStageGateAgreesWithSeedRoles(t *testing.T) {
	roles := []string{
		"general", "unassigned", "manager", "recon", "webapp", "api", "mobile", "cloud",
		"critic", "validator", "reporter", "qa", "family-injection", "family-api",
	}
	for tool, stage := range StageTools() {
		caps, ok := ToolCapabilities(tool)
		if !ok || len(caps) == 0 {
			t.Fatalf("%s has no capabilities", tool)
		}
		if want, err := stage.Capability(); err == nil && len(caps) == 1 && caps[0] != want {
			t.Fatalf("%s: rule %v but its stage %s needs %q", tool, caps, stage, want)
		}
		for _, role := range roles {
			carries := false
			for _, c := range caps {
				if db.RoleCarriesCapability(role, c) {
					carries = true
				}
			}
			err := CheckToolForRole(role, tool)
			if carries && err != nil {
				t.Fatalf("%s carries a qualifying capability for %s but was refused: %v", role, tool, err)
			}
			if !carries && err == nil {
				t.Fatalf("%s carries none of %v for %s but was allowed", role, caps, tool)
			}
		}
	}
}

// T011: the stage map is the second statement of a rule the finding state
// machine already makes, and the two have to agree about which capability each
// transition needs. This pins that agreement per transition rather than trusting
// the comment that says they match.
//
// Where they may legitimately differ, the test asks for the weaker thing: at
// least one of the two lines refuses a role that lacks the capability. The
// candidate transition is that case - db.decide has no capability check for it
// because a deterministic tool finding enters at candidate through
// db/findings.go with no role at all (019 T014's path) - so the tool layer is
// what refuses a role without find. If the state machine grows the check, this
// test keeps passing.
func TestStageCapabilitiesMatchStateMachine(t *testing.T) {
	// A finding that satisfies every prerequisite, so the only variable in each
	// decision is the capability.
	view := func(state string) db.FindingView {
		return db.FindingView{
			ID: 7, TaskID: 1, FoundBy: "hunter-a", LifecycleState: state,
			EvidenceCount: 1, HasCritique: true, HasCritiqueKill: true,
			HasValidation: true, HasValidationProof: true, HasReportRef: true,
			CurrentTier: db.TierPocVerified, LatestReviewTier: db.TierPocVerified,
		}
	}
	carrier := map[string]string{
		db.CapabilityFind:     "recon",
		db.CapabilityValidate: "critic",
		db.CapabilityReport:   "reporter",
	}
	cases := []struct{ tool, from, target, capability string }{
		{"add_finding", db.LifecycleDraft, db.LifecycleCandidate, db.CapabilityFind},
		{"critique_finding", db.LifecycleCandidate, db.LifecycleCritiqued, db.CapabilityValidate},
		{"validate_finding", db.LifecycleCritiqued, db.LifecycleValidated, db.CapabilityValidate},
		{"report_finding", db.LifecycleValidated, db.LifecycleReported, db.CapabilityReport},
	}
	for _, c := range cases {
		// The stage map and the manifest agree on the tool (TestStageMapMatchesManifest
		// asserts that half); here the question is the state machine.
		caps, ok := ToolCapabilities(c.tool)
		if !ok {
			t.Fatalf("%s is not a stage step", c.tool)
		}
		found := false
		for _, cap := range caps {
			if cap == c.capability {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s: stage rule %v does not include %q", c.tool, caps, c.capability)
		}

		// A role that carries the capability must not be refused by either line.
		role := carrier[c.capability]
		if ok, reason := db.CanTransition(view(c.from), "someone-else", role, c.target); !ok {
			t.Fatalf("%s -> %s: %s carries %q but the state machine refused: %s", c.from, c.target, role, c.capability, reason)
		}
		if err := CheckToolForRole(role, c.tool); err != nil {
			t.Fatalf("%s: %s carries %q but the tool gate refused: %v", c.tool, role, c.capability, err)
		}

		// A role that carries nothing must be refused by at least one of them.
		const stranger = "role-with-no-capabilities"
		stateOK, stateReason := db.CanTransition(view(c.from), "someone-else", stranger, c.target)
		toolOK := CheckToolForRole(stranger, c.tool) == nil
		if stateOK && toolOK {
			t.Fatalf("%s: a role with no capabilities was allowed to reach %s by both the state machine and the tool gate", c.tool, c.target)
		}
		if !stateOK && !strings.Contains(stateReason, c.capability) {
			t.Fatalf("%s: the state machine refused without naming %q: %s", c.tool, c.capability, stateReason)
		}
	}
}
