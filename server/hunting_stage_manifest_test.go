package server

import (
	"testing"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// T011: the stage map in agent/hunting_workflow.go and the role manifest here
// are two statements of the same rule, and they disagreed. The stage map called
// attach_evidence a validation step while doAttachEvidence opens it to any role;
// it called list_coverage and update_coverage discovery steps while the manifest
// grants them through the hunting family; and it called record_coverage a
// finder's step while manifestAllows opens it to a finder or a reviewer.
//
// Nothing broke yet only because the call-time gate is wired to two tools. This
// test is what keeps the maps honest as that gate reaches more of them: every
// tool the stage map gates must be gated by the same capability rule here, so
// adding one back means deciding its rule in role_manifest.go first.
func TestStageMapMatchesManifest(t *testing.T) {
	for tool, stage := range agent.StageTools() {
		caps, ok := agent.ToolCapabilities(tool)
		if !ok || len(caps) == 0 {
			t.Fatalf("%s is a stage step with no capability rule", tool)
		}
		if !classifiedTool(tool) {
			t.Fatalf("%s: the stage map gates a tool the manifest does not classify, so every role receives it and the stage rule would contradict the tool list", tool)
		}
		if tool == toolRecordCoverage {
			// The OR-gate, stated in both places: find or validate, nothing else.
			if !hasCapability(caps, db.CapabilityFind) || !hasCapability(caps, db.CapabilityValidate) {
				t.Fatalf("record_coverage: stage rule %v is not the manifest's find-or-validate", caps)
			}
			for _, allowed := range []string{db.CapabilityFind, db.CapabilityValidate} {
				if !manifestAllows([]string{allowed}, nil, tool) {
					t.Fatalf("record_coverage: manifest refuses %s, the stage rule grants it", allowed)
				}
			}
			if manifestAllows([]string{db.CapabilityReport}, nil, tool) {
				t.Fatal("record_coverage: manifest grants it to report, the stage rule refuses it")
			}
			continue
		}
		// The manifest states a tool's rule one of two ways: the capability map
		// (critique/validate/update_finding_report/report_finding) or the finder
		// set (add_finding). Either way it must name exactly one capability.
		manifestCap, gated := capabilityGatedTools[tool]
		viaCapabilityMap := gated
		if !gated && findGatedTools[tool] {
			manifestCap, gated = db.CapabilityFind, true
		}
		if !gated {
			t.Fatalf("%s: the stage map gates it on %v but the manifest has no capability rule for it", tool, caps)
		}
		if len(caps) != 1 || caps[0] != manifestCap {
			t.Fatalf("%s: stage rule %v, manifest rule %q", tool, caps, manifestCap)
		}
		if want, err := stage.Capability(); err != nil || want != manifestCap {
			t.Fatalf("%s: stage %s needs %q %v, manifest rule %q", tool, stage, want, err, manifestCap)
		}
		// A capability-mapped tool is granted by the capability alone. A finder
		// tool also needs a family that classifies it (hunting), so the
		// capability on its own is not expected to be enough there.
		if viaCapabilityMap && !manifestAllows([]string{manifestCap}, nil, tool) {
			t.Fatalf("%s: manifest refuses the capability it gates it on", tool)
		}
		if !viaCapabilityMap && manifestAllows(nil, []string{"hunting"}, tool) {
			t.Fatalf("%s: the finder rule is not enforced - a role with the family but no find reaches it", tool)
		}
	}
}
