# B2b contract (held until B2a scope fix lands)

Covers T-04 review tools, server half of T-05 coverage, and FR-004 HTTP path.

## Atomicity (the hard part)
B1b db.evaluate checks prerequisites HasCritiqueKill, HasValidationProof, HasReportRef at
transition time. A review tool must write its review row AND transition in ONE transaction,
or the transition sees no prerequisite and refuses, leaving an orphan row.
- Preferred: add a tx-taking helper to db/finding_state.go (same package can call the
  unexported decide, evaluate, loadFindingView); Transition opens a tx and calls it; the
  review writer opens a tx, inserts the review row, calls the SAME helper.
- No direct UPDATE findings SET lifecycle_state outside that shared helper.
- Self-validation must still write a violation event FR-011 even when a prerequisite is
  also missing, because decide detects self-validation FIRST.

## Files B2b owns
- db/finding_reviews.go and test: review row writes, atomic review plus transition.
- db/findings.go: set found_by = worker in AddFinding (one line).
- db/finding_traffic.go: set found_by in the insert near line 410.
- db/finding_state.go: minimal helper extraction only.
- server/review_tools.go and test: critique_finding, validate_finding, attach_evidence,
  record_coverage. Actor from intercept.TaskActorFromContext agentName, role from task row,
  NOTHING from model arguments for identity.
- server/finding_review_api.go and test: HTTP POST critique/validate/attach/record_coverage
  and GET events/coverage. HTTP actor is the authenticated username; role from the task
  DB role; all call db.CanTransition (FR-004 on BOTH paths).
- server/coverage_api.go: manager view GET /api/tasks/id/coverage using db.CoverageSummary,
  lists blocked rows and reasons as report gaps.
- server/router.go: register routes via handleRoute (dual /api and /api/v1).
- server/role_manifest.go: add record_coverage gate, find OR validate capability.
- server/orchestration.go: register the 4 tools; report guard below.

## Tool contracts
- critique_finding(finding_id, kill_conditions, verdict, notes, evidence)
  role needs validate; verdict survives or broken FR-005; at least one kill condition;
  writes stage critique row; kill_conditions go into the kill_conditions JSON column.
- validate_finding(finding_id, gates, replay_artifact, verdict, notes)
  role needs validate; replay artifact required; two named gates replay and impact,
  optional third control_diff; replay artifact into evidence JSON, gates into gates JSON.
- attach_evidence(finding_id, kind, ref) writes a finding_events row with event_type
  evidence and a non-empty JSON array like kind/ref objects (B1b counts these).
- record_coverage(asset, class, state, reason) states tested/not_applicable/blocked/untested;
  blocked REQUIRES a reason; roles with find OR validate only.

## Report guard FR-007 in toolUpdateFindingReport
1. Resolve finding by node_id to findingID.
2. Load FindingView; require lifecycle_state validated, else refuse (no write).
3. Require the report body to cite at least one validation review id, else refuse with the
   id in the message (this makes B1b HasReportRef true).
4. Write report via the existing SetFindingReportVersionByNodeID path.
5. Call db.Transition to reported with actor/role from context; if refused, the report is
   still saved but the finding stays validated (honest state).

## FR-010 and found_by
New findings must carry found_by so separation has an actor. Set found_by = worker in
db.AddFinding and the finding_traffic insert. A deterministic tool finding enters with
found_by tool and follows the same review path; no bypass flag.

## HTTP path
All HTTP handlers use the same db.CanTransition gate as tools. Actor is the authenticated
username (authMe pattern). Role comes from the task DB role. Tests must prove a finder own
HTTP critique or validate attempt is refused and emits a violation event.

## Done
go build green. Targeted go test for Review, Coverage, ReportGuard, FindingState, Delegate
green on a fresh DB. Full-suite failures (loginLimiter panic, host-tool list, symlink perms,
WebFetch target gate, temp-dir evidence perms) are BASELINE, report them, do not fix them.
