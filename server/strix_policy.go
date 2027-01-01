package server

// 021 T008: the check every bridge tool passes, not only a scan start.
//
// T007 fenced scan_start. The other four tools - scan_status, findings, report,
// cancel - reach the same engine and the same findings, so the policy has to
// answer for them too: under `blocked` a status read is as forbidden as a scan,
// and under `proxied` nothing may run until the proxy routing exists (FR-005).
//
// The same rule for all five is the point. A tool that forgot to ask would be
// the whole fence.

import (
	"context"
	"fmt"

	"github.com/abdelrhmansilem/virusai/db"
)

// strixToolNames are the five tools the bridge exposes (021 FR-003). A name
// outside this list is refused rather than waved through: the list is the
// contract, and a sixth tool is a defect to fix, not a call to serve.
var strixToolNames = []string{"scan_start", "scan_status", "findings", "report", "cancel"}

func isStrixTool(name string) bool {
	for _, t := range strixToolNames {
		if t == name {
			return true
		}
	}
	return false
}

// strixCapability is how a call is recorded in the violations table: an operator
// reading it sees which tool was reached for, not just "strix".
func strixCapability(tool string) string { return "strix." + tool }

// strixCall identifies the call being refused: what it was, and who made it.
type strixCall struct {
	Tool    string
	TaskID  int64
	AgentID string
	Role    string
}

// refuseStrixCall records the refusal once and returns it. The single writer is
// deliberate: every refusal path in this package produces exactly one row.
func refuseStrixCall(ctx context.Context, sink violationSink, call strixCall, check, reason string) error {
	if sink != nil {
		_ = sink.RecordHuntViolation(ctx, db.HuntViolation{
			TaskID: call.TaskID, AgentID: call.AgentID, Role: call.Role,
			Tool: strixCapability(call.Tool), Stage: "strix:" + check, Reason: reason,
		})
	}
	return &StrixScanRefusal{Check: check, Reason: reason}
}

// authorizeStrixTool is the gate for any bridge call: the tool is one of the
// five, the capability is on, and the policy permits this call at all. It runs
// nothing and starts nothing.
func authorizeStrixTool(ctx context.Context, sink violationSink, cfg StrixConfig, call strixCall) (StrixConfig, error) {
	cfg, err := cfg.normalize()
	if err != nil {
		return cfg, refuseStrixCall(ctx, sink, call, "config", err.Error())
	}
	if !isStrixTool(call.Tool) {
		return cfg, refuseStrixCall(ctx, sink, call, "tool", fmt.Sprintf("%q is not one of the five bridge tools (021 FR-003)", call.Tool))
	}
	if !cfg.Enabled {
		return cfg, refuseStrixCall(ctx, sink, call, "enabled", "the external engine is off: enable it before a bridge tool can run (021 FR-001)")
	}
	switch cfg.Policy {
	case StrixPolicyBlocked:
		return cfg, refuseStrixCall(ctx, sink, call, "policy", "the blocked policy refuses every bridge call (021 FR-005)")
	case StrixPolicyProxied:
		// Same reasoning as a scan start: a policy that promises a proxy must not
		// serve a call that runs direct. Until T011-T014 land, refusing is the
		// only answer that keeps the promise.
		return cfg, refuseStrixCall(ctx, sink, call, "policy", "the proxied policy is not implemented yet; use lab-only until the proxy routing lands (021 T011-T014)")
	case StrixPolicyLabOnly:
	default:
		return cfg, refuseStrixCall(ctx, sink, call, "policy", fmt.Sprintf("unknown policy %q", cfg.Policy))
	}
	return cfg, nil
}
