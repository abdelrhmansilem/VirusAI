---
owner: builder (T028)
created: 2027-01-02
status: waiting on T010-T014
---

# G-run

Gate question (plan §9): a scan starts under the operator's policy, reports its state, can be cancelled, and its exit is read as the upstream contract says.

## Status

**Partly evidenced, and the missing part is named rather than simulated.** Everything the bridge does around a process is proven against a real child process - a fake `strix` on `PATH` that records its argv, starts a child and sleeps, or exits with a chosen code. What is not proven here is a scan of a real target by the real engine, because the runner that would start one is T010-T014 and needs a machine with Docker.

## Commands

```bash
go test -count=1 ./bridge/strix \
  -run 'TestBridgeScanStart|TestBridgeCancel|TestBridgeRestart|TestBridgeErrorTail|TestBridgeExitCodeMapping|TestStrixBridgeFindings|TestStrixBridgeReport|TestBridgeScopePythonTests' -v
```

## Observed output (verbatim, trimmed)

```
--- PASS: TestStrixBridgeFindingsMapsTheReport (0.02s)
--- PASS: TestStrixBridgeFindingsMarksAnIncompleteReport (0.02s)
--- PASS: TestStrixBridgeFindingsRefusesWithoutAReport (0.03s)
--- PASS: TestStrixBridgeReportHashesArtifacts (0.03s)
--- PASS: TestStrixBridgeReportRefusesWithoutArtifacts (0.03s)
--- PASS: TestBridgeExitCodeMapping (0.19s)
--- PASS: TestBridgeErrorTailIsBounded (0.05s)
--- PASS: TestBridgeScopePythonTests (0.04s)
```

15 `--- PASS` lines, 0 `--- FAIL`, exit status 0.

## What is already proven

- **A refusal starts nothing**: an out-of-scope start is refused with no run directory and no process (`TestBridgeScanStartRequiresScopeAssertion` and the scope suite behind `TestBridgeScopePythonTests`).
- **The start is a process group**: the spawned engine's pgid equals its pid, so a cancel stops descendants and not just the parent.
- **Cancel stops the group and writes exactly one audit row**, and it still stops a scan whose run directory the engine deleted - the stop does not depend on state the stopped process controls.
- **A restarted bridge does not stop a scan it did not start**, and reports it as alive-but-unowned.
- **Exit codes map as the upstream contract says** (0 clean, 1 error with a bounded stderr tail, 2 imported findings, anything else `unknown(<code>)`), and the tail is stderr, not mixed output, capped at the last 20 lines.
- **The two report tools read the run directory** and refuse a run with no report yet rather than answering with an empty list.

## What waits for T010-T014

These steps are written down so the run is repeatable, not as a claim that they were done:

1. On a machine with Docker and the Strix binary, enable the capability (`PUT /api/settings/strix` with `enabled: true` and a policy) and confirm `mcp__strix__scan_start` exists.
2. Start one scan against an allowlisted lab target with a scope assertion, and confirm a row in `external_scans` with the policy as it was in force.
3. Poll `scan_status` and confirm the state, the process block and, on exit, the code and outcome.
4. Cancel a second scan mid-run and confirm the group is stopped and exactly one audit row exists under the run root's `.audit/`.
5. Import that run's findings and confirm candidates in `findings`, artifacts with sha256 and size, and rows in `external_scan_imports`.

Until then this gate is **not** green, and nothing in this document should be read as a completed run.
