# 016 decisions

D-001 (2026-11-19) - Start 016 now, ahead of 014.
015 prerequisite is merged (0008 project_task_link at base 9cca74e). 014 adds no migration,
so 0009 is free. The state machine / role registry need family NAMES as data and the existing
spawn_task path, not 014 unmerged tool code. Owner authorized full implementation.

D-002 (2026-11-19) - Base commit is 9cca74e, not 1a31098.
The virusai branch moved mid-setup when a parallel agent committed the 002 cert-pin fix.
Worktree virusai-016 is pinned to 9cca74e. No assumption that other trees stay stable.

D-003 (2026-11-19) - Legacy findings become candidate, never reported.
plan.md section 10 said: give legacy findings with a report body state reported. That would
leave reported findings with no validated review row and break SC-003. A legacy bypass flag
is also forbidden. Decision: backfill ALL legacy findings to candidate and log counts. This
supersedes the plan note.

D-004 (2026-11-19) - Denormalised state column is named lifecycle_state.
findings.status (human disposition) and findings.verification_status (POE) already exist.
The new draft/candidate/... state must not collide with either. No CHECK constraint, matching
the existing server-side-whitelist convention.

D-005 (2026-11-19) - Violations are event_type=violation rows in finding_events.
FR-011 needs attempted self-validation recorded without changing state. Storing them in the
same event table with a typed column keeps one event log; to_state stays the current state.

D-006 (2026-11-19) - done_when stored in the child task description.
Tasks have no structured metadata column; migration 0009 adds only role/delegated_by.
The delegate tool appends "[done_when] <text>" to the description. This is visible and
auditable; no schema change was needed.

D-007 (2026-11-19) - Role manifest uses a curated family->tool-prefix table.
capabilityGatedTools is exact for critique_finding / validate_finding / update_finding_report,
so those gates are solid. fs/proxy/browser families are prefix-matched; an unclassified
future tool passes through (legacy behaviour). B2b must add record_coverage to the gates:
find OR validate capability, since the plan says only those roles may record coverage.

D-008 (2026-11-19) - Full-suite test failures on this box are baseline, not regressions.
Confirmed at base 9cca74e: intercept/target_extract.go noTargetTools omits the workspace
tools (read_workspace_file / list_workspace_files). Other baseline failures: nil
loginLimiter panic in auth.go, Windows symlink privilege errors, WebFetch target-gate
TARGET_APPROVAL_PENDING, temp-dir evidence "Access is denied". QA must record these as
baseline and judge 016 only on the targeted green suites, not on a full-suite red.

D-009 (2026-11-19) - Parallel drift at QA time.
Main tree virusai moved from 9cca74e to 84074a1 (014 T-05 CDP browser bridge landed) during
016 QA. Branch virusai-016 stays pinned at 9cca74e. All 016 evidence is from that base. A merge
into virusai is a separate owner decision; any reconciliation with 014/015 changes is out of
016 scope and must be checked then, not silently assumed.

D-010 (2026-11-19) - QA gate NO-SHIP, red gate honoured.
QA found two real FR gaps: FR-012 delegate evidence field always empty (schema mismatch
[]string vs [{kind,ref}] in server/delegate.go), and FR-008 validated_by column never written.
Decision: FIX both, do not waive. Also strengthen FR-010/SC-001/SC-004/SC-005 partial coverage.
No ship, no commit until QA re-runs and flips to SHIP.
