# G-chain — 019 hunting methodology: the discovery → validation → reporting chain

Date: 2027-01-02 (re-run; first written 2026-12-31) | Base: `main` at `9c1a377` | Toolchain: `go version go1.26.10 linux/amd64`, PostgreSQL 16.16 (local)

T-026 asks for the verify documents and a critic pass over the chain-enforcement claims. This file is the chain part: every claim carries the path that verifies it on the same line, and anything that cannot be pointed at in the tree is in **Open questions** with the date and the reason, not in the claims table.

Environment for the commands below:

```
VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:55433/virusaiws?sslmode=disable
VIRUSAI_PG_HOME=/workspace/pgsql16
```

## Claims

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| A role without the `report` capability is refused when it reaches `report_finding`, and the attempt is recorded | `agent/tools.go:1491` (`RequireStageForTool` call in `report_finding`; `:1489-1490` is the comment above it), `agent/hunting_workflow.go:160` (`RequireStageForTool`), `agent/hunting_workflow.go:172-175` (violation write) | `agent/hunting_workflow_test.go:42` `TestFinderCannotFile`; `db/hunting_violations_test.go:11` `TestRecordHuntViolation` | PASS |
| A finder keeps its own stage: discovery is allowed, validation is not | `agent/hunting_workflow.go:127` `CheckToolForRole`, stage table `agent/hunting_workflow.go:66` (`stageToolRules`, read through `StageTools` `:81` and `ToolCapabilities` `:91`) | same test, four assertions (report refused, add allowed, validate refused, reporter mirrored) | PASS |
| A tool outside the chain is never gated | `agent/hunting_workflow.go:128-131` (`CheckToolForRole` returns nil for a tool that is not a chain step) | `TestFinderCannotFile`, last case (`traffic_search`) | PASS |
| A validation review must carry a proof of concept **and** a clean-session replay before the finding counts as proven | `db/finding_artifacts_test.go:12` `TestReporterNeedsReplay`, driving the lifecycle through `db.Transition` | that test: a replay alone is refused, PoC + replay passes | PASS |
| Filing without a task context is refused with a hand-off instruction instead of a silent write | `agent/tools.go:1487` | `agent/report_without_task_test.go` `TestReportFindingWithoutTaskContextIsRefused` (PR #234) | PASS |
| A deterministic tool finding enters the same candidate path as the agent actors, and one root cause stays one candidate | `server/strix_importer.go` (`ImportStrixFindings` calls `db.SubmitCandidate` with actor `tool`), `db/ledger.go:92` (`SubmitCandidate`) | `server/strix_importer_test.go:373` `TestToolFindingEntersCandidate`: one import adds one submission on the candidate its own dedup key names, a second import adds a second submission and no new candidate | PASS |

### Commands and output

Re-run on `9c1a377` (2027-01-02), all three suites:

```
$ VIRUSAI_PG_DSN=... VIRUSAI_PG_HOME=... go test ./agent -count=1 -v -run 'TestFinderCannotFile|TestStageCapabilities|TestReportFindingWithoutTaskContextIsRefused'
--- PASS: TestStageCapabilities (0.00s)
--- PASS: TestFinderCannotFile (0.00s)
--- PASS: TestStageCapabilitiesMatchStateMachine (0.00s)
--- PASS: TestReportFindingWithoutTaskContextIsRefused (0.00s)
ok  github.com/abdelrhmansilem/virusai/agent  0.028s

$ VIRUSAI_PG_DSN=... VIRUSAI_PG_HOME=... go test ./db -run 'TestReporterNeedsReplay|TestRecordHuntViolation' -count=1 -v
--- PASS: TestReporterNeedsReplay (0.14s)
--- PASS: TestRecordHuntViolation (0.51s)
ok  github.com/abdelrhmansilem/virusai/db  0.666s

$ VIRUSAI_PG_DSN=... VIRUSAI_PG_HOME=... go test ./server -run 'TestToolFindingEntersCandidate|TestNotesAndTodos|TestFinishBlockedByFollowUp|TestThinkWritesNothing' -count=1 -v
--- PASS: TestFinishBlockedByFollowUp (0.55s)
--- PASS: TestNotesAndTodos (0.18s)
--- PASS: TestThinkWritesNothing (0.18s)
--- PASS: TestToolFindingEntersCandidate (0.08s)
ok  github.com/abdelrhmansilem/virusai/server  1.059s
```

Both environment variables were set for every run. Without `VIRUSAI_PG_DSN` the database tests skip themselves, and the output above would be a skip rather than a pass.

## Critic pass: what would break these claims

Each row is an attempt to get work through the chain that should not pass.

| Attempt | Result | Evidence |
|---|---|---|
| A find-only role files a finding | Refused, and the refusal names the missing capability (`"report"`), not just "denied" | `TestFinderCannotFile` asserts the substring |
| A finder validates its own candidate | Refused | same test |
| A reporter records a new candidate | Refused: the mirror case, so the gate is not one-directional | same test |
| A validator records a replay but no PoC | Refused | `TestReporterNeedsReplay` |
| A role header is absent (chat, legacy run) | **Not gated by this call-time check**, by design: those runs carry no role and their tools are filtered by the role manifest instead (`agent/hunting_workflow.go:156-159` comment, `:163-165` code). The claim is "a role that lacks the capability is refused", not "every caller is refused" | the comment and the test's last case |
| A tool outside the chain (e.g. `traffic_search`) reached by a finder | Allowed: the gate covers chain tools only | `TestFinderCannotFile` |

The row that matters for reading the claim correctly is the absent role header. This gate is the second line, not the only one: it stops a find-only role that reaches the reporting tool some other way, and it does not stop a deployment that removes the role header entirely. That is a deliberate scope, not an oversight, and the claim above is worded to match it.

## Open questions

1. ~~**The no-task-context refusal at `agent/tools.go:1487` has no test.**~~ **Closed 2026-12-31 in PR #234.** `TestReportFindingWithoutTaskContextIsRefused` calls the tool with no exploration store and a payload that satisfies every required field, so the missing task context is the only thing between it and a write; it asserts the refusal names the cause and points at `add_task_hint` and `bind_finding_traffic`. Checked by mutation: with the `t.ts == nil` guard disabled the test fails, so it tests the guard rather than the message alone.

2. ~~**T014 (a deterministic tool finding enters the same candidate path) has no artifact I can point at.**~~ **Closed 2027-01-02 in PR #283.** The task asks tool findings to bind to the candidate path shared with 016 FR-010 and the 021 importer; `ImportStrixFindings` now submits each deterministic tool finding through `db.SubmitCandidate` with actor `tool`, and `TestToolFindingEntersCandidate` (`server/strix_importer_test.go:373`) is the artifact: one import adds one submission on the candidate its own dedup key names, a second import adds a second submission and no new candidate, and the count is a delta because the ledger is global across tasks. Checked by mutation: with the submit call removed the test fails on the missing submission. The claim is now in the table above rather than in this list.

3. **The chain is verified at unit level, not end to end.** No test drives a real run from discovery through validation to reporting with three different roles; each gate is tested in isolation. That is weaker than "the chain holds in a run" and is recorded as such.

## Ticks corrected in this PR

T012, T013 and T015 are ticked here because their artifacts exist and are named above: the call-time gate and its violation record (`agent/tools.go`, `agent/hunting_workflow.go`), the replay+PoC requirement (`db/finding_artifacts_test.go`), and `TestFinderCannotFile` (`agent/hunting_workflow_test.go`). T014 stays open (question 2). T011 is ticked in #235, which also corrected the stage table: it claimed a rule for four tools the role manifest does not have, and `TestStageMapMatchesManifest` (`server/hunting_stage_manifest_test.go`) plus `TestStageCapabilitiesMatchStateMachine` (`agent/hunting_workflow_test.go`) now hold the three statements of the rule together. Question 3 still stands: the gates are tested in isolation, not in one run.

## References corrected in #235

#235 changes `agent/hunting_workflow.go`, which moved the lines cited above: the stage table grew a comment naming the four tools whose rule belongs to the role manifest instead, and `CheckToolForRole` gained the two-capability form `record_coverage` needs. Every citation was re-pointed at the code as it stands after that change, and the function or symbol name is kept beside each number so the next move has an anchor that is not a line count. `agent/hunting_workflow_test.go:42` moved for the same reason: the file gained one import and three tests, and `TestFinderCannotFile` was below the import block.
