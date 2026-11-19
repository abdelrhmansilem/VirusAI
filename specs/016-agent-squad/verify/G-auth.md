# G-auth - 016 (finder is not validator; role cannot escalate)

Evidence (all in targeted.out, TARGETED_EXIT=0):
- Full 36-pair matrix: db TestCanTransitionMatrix - every (from,actor,role,target)
  enumerated, no hand-picked cases.
- Self-validation tool path: db TestTransitionSelfValidationWritesViolationEvent,
  db TestReviewSelfValidationWritesViolationNoRow,
  server TestReviewToolSelfValidationWritesViolation.
- Self-validation HTTP path: TestFindingReviewHTTPSelfValidationViolation and
  TestFindingReviewHTTPSelfValidateViolation. HTTP actor = JWT subject "VirusAI"
  (auth.go approver) and the finding found_by is set to the SAME "VirusAI" in the test,
  so the refusal is non-vacuous; both assert exactly one violation event and no state change.
- Manifest absence proof: server role_manifest_test.go - recon/api etc. lack
  critique_finding/validate_finding; critic/validator have them; reporter has
  update_finding_report; role-manifest gate is capability-driven from the DB row,
  and the state machine re-checks the seed catalog.
- No model-supplied identity: TestDelegateParentFromContextNotModel,
  TestDelegateRoleFromDBNotModel (forged task_id/parent_ref/role_claim ignored).

G-auth: GREEN

== POST-FIX (R1) ==
Re-run after the identity-scheme fix: build2.out BUILD2_EXIT=0; targeted2.out TARGETED2_EXIT=0
(agent 9.689s). New runtime test TestRuntimeSelfValidationFromRunIdentity drives the real
report_finding -> critique chain in ONE context using the per-intent label "work#1 · #42",
with the ToolSet pool worker deliberately set to "work#1" (different). It asserts found_by
equals the run label, the critique is refused as self-validation, state unchanged, exactly
one violation event, and zero planted review rows. FR-004 is now live on real runs.
