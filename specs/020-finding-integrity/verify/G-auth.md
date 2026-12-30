# 020 verify — G-auth

The claim under test: a finding cannot be filed by a role that may only find, and
a gate that cannot decide refuses rather than passes.

```
$ go test ./agent -run 'TestReportFinding' -count=1
ok      github.com/abdelrhmansilem/virusai/agent        0.225s

$ go test ./evidence -run 'TestGateErrorRefusesTheWrite|TestNoGateWritesUnassessed' -count=1
ok      github.com/abdelrhmansilem/virusai/evidence

$ go test ./server -run 'TestFindingGateMode' -count=1
ok      github.com/abdelrhmansilem/virusai/server       0.040s
```

What each one pins:

- `TestGateErrorRefusesTheWrite`: an unreadable evidence store is a refusal, not a
  pass. Fail closed.
- `TestNoGateWritesUnassessed`: with the gate off, a finding carries no verdict
  rather than a fabricated "verified".
- `TestFindingGateMode`: the mode comes from the environment, and a typo falls
  back to `off` with a log line rather than starting to refuse findings.
- The capability gate on `report_finding` itself (`RequireStageForTool`) landed
  with 019d and is covered by `./server`'s finding workflow tests.
