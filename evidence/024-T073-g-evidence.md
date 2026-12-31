# 024 T073 - G-evidence

Acceptance: evidence files for T010-T061 committed.

The checklist's own rule: "a task is done only when its acceptance check ran and
the result is linked here with an evidence path. A test that did not run is not a
pass." This gate is the audit of that rule over the spec - one row per task, the
file that holds the result, and the test that proves it.

## One gap this audit found

**T013 had no evidence file.** It merged with its tests and its PR description and
no `evidence/` file, which is exactly the kind of thing a gate like this exists to
catch. `evidence/024-T013-unowned-tier.md` is added in this PR.

## Task evidence

| Task | Evidence file | Proving test(s) |
|---|---|---|
| T010 | `evidence/024-T010-family-manifest.md` | `TestManifestLoads`, `TestManifestClassSetsAreDisjointOrDeclaredShared`, `TestManifestOwnership` |
| T011 | `evidence/024-T011-family-prompts.md` | `TestFamilyPrompt`, `TestPromptBudget`, `TestFamilyPromptSeeds` |
| T012 | `evidence/024-T012-class-ownership.md` | `TestCheckCandidateClassOwnership`, `TestRequireCandidateClassOwnership`, `TestCheckCandidateClassOwnershipAllows` |
| T013 | `evidence/024-T013-unowned-tier.md` | cited in the file |
| T014 | `evidence/024-T014-family-roster.md` | `TestFamilies`, `TestFamiliesRoster`, `TestFamiliesRouteIsMounted` |
| T020 | `evidence/024-T020-ledger-schema.md` | `TestCandidates`, `TestLedgerSubmission`, `TestCandidatesLedgerMigrationShape` |
| T021 | `evidence/024-T021-ledger-submit.md` | `TestLedger`, `TestLedgerThreeActorsOneCandidate`, `TestLedgerDoesNotMergeDifferentRootCauses` |
| T022 | `evidence/024-T022-ledger-query.md` | `TestLedgerCandidatesShape`, `TestLedgerGroups`, `TestLedgerEmpty` |
| T023 | `evidence/024-T023-ledger-view.md` | cited in the file |
| T030 | `evidence/024-T030-tier-machine.md` | `TestOnlyTheOperatorEndpointDecidesATier`, `TestOnlyTheTierWriterWritesTheColumn`, `TestNoAgentToolWritesTheLadder` |
| T031 | `evidence/024-T031-review-rows.md` | cited in the file |
| T032 | `evidence/024-T032-canary.md` | `TestCanary`, `TestReview`, `TestValidatePoc` |
| T033 | `evidence/024-T033-replay-stable.md` | `TestReplay`, `TestReviewReplay`, `TestReplayStable` |
| T034 | `evidence/024-T034-negative-paths.md` | `TestNegative`, `TestNotReproduced` |
| T035 | `evidence/024-T035-report-gate.md` | `TestReport`, `TestNoAutomatedPathToApproved` |
| T036 | `evidence/024-T036-reporting-role.md` | `TestReporterCannotReportBeforeApproval`, `TestReporterReportsAfterApproval`, `TestNonReportingRolesStillWriteReports` |
| T040 | `evidence/024-T040-lease-claim.md` | `TestClaimTaskRefusesWhileLeaseIsLive`, `TestClaimTaskTakesOverExpiredLease`, `TestReleaseLeaseFreesTheTask` |
| T041 | `evidence/024-T041-fence-death.md` | `TestFenceLiveOnALiveLease`, `TestRequeueDeadFenceRequeuesTheTask`, `TestRequeueDeadFenceLeavesAnOvertakenTaskAlone` |
| T041b | `evidence/024-T041b-intent-fence-gate.md` | `TestClaimTokenLiveFollowsTheHeartbeat`, `TestReopenDeadClaimRequeuesTheIntent`, `TestReopenDeadClaimLeavesATakenOverIntentAlone` |
| T042 | `evidence/024-T042-parallelism.md` | `TestParallelLimitsPerHost`, `TestParallelLimitsGlobal`, `TestParallelLimitsAcquireHonoursContext` |
| T043 | `evidence/024-T043-batch-budgets.md` | `TestBatchBudgetStopsOnTargetCount`, `TestBatchBudgetStopsOnWindow`, `TestBatchBudgetPerTargetDeadline` |
| T044 | `evidence/024-T044-host-rate-pacer.md` | `TestPacerSpacesStartsAtOneHost`, `TestPacerIsStartToStart`, `TestPacerWaitIsCancellable` |
| T050 | `evidence/024-T050-exact-endpoint-scope.md` | cited in the file |
| T050b | `evidence/024-T050b-canonical-and-cli.md` | cited in the file |
| T051 | `evidence/024-T051-mutating-optin.md` | cited in the file |
| T051b | `evidence/024-T051b-staged-execution.md` | `TestGateStagesAnOptedInMutatingRequest`, `TestGateRunsAReleasedRequestOnce`, `TestGateRefusesWhenTheRequestCannotBeStaged` |
| T052 | `evidence/024-T052-misconfig-cached.md` | `TestGateRefusesEveryTargetInMisconfigMode`, `TestGateReportsNoCachedEvidence`, `TestGateLiveModeStillReachesTargets` |
| T060 | `evidence/024-T060-budget-settings.md` | cited in the file |
| T061 | `evidence/024-T061-web-ui.md` | cited in the file |

T041b, T050b and T051b are follow-up tasks inside their parents' work; their
evidence files are listed above because the code they prove is part of the spec.

## Gates

The gates table in `checklist.md` names the evidence path and **Done** for every gate
whose evidence is on `main`: G-build (#210), G-run (#211), G-auth (#213), G-scope
(#212) and G-evidence (this file). Each row was flipped only after its PR merged, so
no row cites a path that is not on `main` - a table that does is a claim without a
source.

G-ship stays **Open**: critic review, validator review, qa sign-off and the scribe
update are not the lane's to sign.

## Verification

Every path in the table was listed from the tree at `main` (`7c5628b`) after #206 and
#209 merged, not from memory: `ls evidence | grep 024-` returns 32 files, and each
task from T010 to T061 has one.
