package agent

import (
	"context"
	"strings"
	"testing"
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
