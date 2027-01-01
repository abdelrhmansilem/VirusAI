package server

// 021 T007: the decision that has to happen before a scan can start.
//
// The order of the checks is the security property, not a style choice:
//
//	enabled -> policy -> targets -> scope assertion -> allowlist -> preflight
//
// Everything that can refuse on the request's own contents does so before the
// preflight runs, and the preflight is the only thing here that starts a
// subprocess (two version probes). So a refused scan starts nothing at all, and
// that is a thing the tests can count rather than a sentence in a comment.
//
// Nothing calls this yet: there is no scan path in the tree, and phase 4's
// bridge is what will. It is the rule that path has to honour.

import (
	"context"
	"fmt"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

// StrixScanRequest is what an operator (or the bridge) asks for. It carries no
// resolved host: normalisation happens here, so a caller cannot pass a shape the
// allowlist never sees.
type StrixScanRequest struct {
	TaskID         int64
	AgentID        string
	Role           string
	Targets        []string
	Mode           string
	ScopeAssertion string
}

// StrixScanRefusal is the refusal, with the reason an operator acts on.
type StrixScanRefusal struct {
	Check  string
	Reason string
}

func (r *StrixScanRefusal) Error() string { return r.Reason }

// violationSink is the one write a refusal needs. An interface so the decision
// can be tested without a database, and so a nil sink (a caller with no store)
// cannot turn a refusal into a panic.
type violationSink interface {
	RecordHuntViolation(ctx context.Context, v db.HuntViolation) error
}

// strixScanTool is the name the refusal is recorded under: an operator reading
// the violations table sees which capability was reached for.
const strixScanTool = "strix.scan_start"

// authorizeStrixScan decides. A non-nil error means no scan may start, and the
// caller has already been recorded in the violations table.
func authorizeStrixScan(ctx context.Context, sink violationSink, req StrixScanRequest, cfg StrixConfig, allow LabAllowlist, preflight func() StrixPreflight) error {
	refuse := func(check, reason string) error {
		if sink != nil {
			_ = sink.RecordHuntViolation(ctx, db.HuntViolation{
				TaskID: req.TaskID, AgentID: req.AgentID, Role: req.Role,
				Tool: strixScanTool, Stage: "strix:" + check, Reason: reason,
			})
		}
		return &StrixScanRefusal{Check: check, Reason: reason}
	}

	cfg, err := cfg.normalize()
	if err != nil {
		return refuse("config", err.Error())
	}
	if !cfg.Enabled {
		return refuse("enabled", "the external engine is off: enable it before a scan can start (021 FR-001)")
	}
	switch cfg.Policy {
	case StrixPolicyBlocked:
		return refuse("policy", "the blocked policy refuses every scan (021 FR-005)")
	case StrixPolicyProxied:
		// The proxied policy needs the container routed through the intercept
		// proxy with our CA, which is not built yet (T011-T014). Refusing is the
		// only honest answer until it is: a scan that ran direct under a policy
		// that promises a proxy would be the exact escape this phase fences.
		return refuse("policy", "the proxied policy is not implemented yet; use lab-only until the proxy routing lands (021 T011-T014)")
	case StrixPolicyLabOnly:
	default:
		return refuse("policy", fmt.Sprintf("unknown policy %q", cfg.Policy))
	}

	var targets []string
	for _, raw := range req.Targets {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		host, err := NormalizeStrixTarget(raw)
		if err != nil {
			return refuse("target", err.Error())
		}
		targets = append(targets, host)
	}
	if len(targets) == 0 {
		return refuse("target", "a scan needs at least one target")
	}
	if strings.TrimSpace(req.ScopeAssertion) == "" {
		return refuse("assertion", "a scan must carry a scope assertion naming what the operator authorized (021 FR-004)")
	}
	for _, host := range targets {
		if !allow.Allows(host) {
			return refuse("allowlist", allow.RefusalReason(host))
		}
	}

	// Last, because this is the only check that runs anything.
	if err := preflight().Guard(); err != nil {
		return refuse("preflight", err.Error())
	}
	return nil
}

// strixScanGate is the server-side form: it loads the operator's settings, the
// stored allowlist and the preflight, then decides. It still starts nothing.
func (s *Server) strixScanGate(ctx context.Context, req StrixScanRequest) error {
	cfg, err := loadStrixConfig(s.m.PG())
	if err != nil {
		return &StrixScanRefusal{Check: "config", Reason: err.Error()}
	}
	entries, err := s.m.PG().LabAllowlistEntries()
	if err != nil {
		return &StrixScanRefusal{Check: "allowlist", Reason: err.Error()}
	}
	allow, err := ParseLabAllowlist(entries)
	if err != nil {
		return &StrixScanRefusal{Check: "allowlist", Reason: err.Error()}
	}
	return authorizeStrixScan(ctx, s.m.PG(), req, cfg, allow, func() StrixPreflight {
		return preflightStrix(ctx, runStrixProbe, cfg)
	})
}
