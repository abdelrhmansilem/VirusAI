# G-evidence - 016 (reviews + artifacts; no reported without validated)

Evidence (targeted.out, TARGETED_EXIT=0):
- db TestPrerequisiteCandidateRequiresEvidence, TestPrerequisiteCritiqueRequiresKillCondition,
  TestPrerequisiteValidationRequiresProof, TestPrerequisiteReportRequiresReviewRef.
- db TestReviewCritiqueAtomic, TestReviewValidationAtomic,
  TestReviewSelfValidationWritesViolationNoRow, TestReviewRefusedLeavesNoOrphanRow
  (one tx: review row + transition; a refusal leaves neither).
- FR-007: server TestReportGuardRequiresValidatedAndCitation and
  TestReportGuardRefusesNonValidatedFinding - no report unless lifecycle_state=validated
  and body cites a validation review id; on a transition refusal the report stays saved
  but the finding honestly remains validated.
- Single writer: grep confirms UPDATE findings SET lifecycle_state only inside
  transitionInTx in db/finding_state.go (plus the settings-flagged D-003 legacy backfill).

G-evidence: GREEN

== POST-FIX (R2) ==
Re-run after the citation fix: targeted2.out TARGETED2_EXIT=0. Shared ReviewRefMarker
"review:" with non-digit boundaries is used by both the Go guard (db.HasReviewRef) and the
SQL predicate, so a bare "CVE-2021-1234" no longer satisfies review id 1234 and a longer
id cannot satisfy a shorter one (TestReviewRefCitationBoundary).
