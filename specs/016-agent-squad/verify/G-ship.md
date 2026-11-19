# G-ship - 016 (one local end-to-end run)

Local chained run on a clean DB (tool/core layer, no live LLM/target), from targeted.out:
1. delegate a specialist role -> child task with role + scope (TestDelegateStructuredResultComesFromRows)
2. candidate created + evidence attached -> candidate (TestPrerequisiteCandidateRequiresEvidence)
3. critique by a validate role with a kill condition -> critiqued (TestReviewCritiqueAtomic,
   TestReviewToolCritiqueValidateFlow)
4. validate by another agent with replay artifact + replay/impact gates -> validated
   (TestReviewValidationAtomic, TestFindingReviewHTTPReviewFlow)
5. reporter writes a report citing the validation review id -> reported
   (TestReportGuardRequiresValidatedAndCitation)

Honest gap: this is a tool/DB-layer end-to-end on a clean DB with cancelled ctx and DB-state
assertions, NOT a live engine-driven run with a spawned worker + real LLM + target. The live
run needs a provider key and an authorized local target and is listed as a residual gap, not
claimed green.

G-ship: GREEN at tool/DB layer; live engine run out of this gate.
