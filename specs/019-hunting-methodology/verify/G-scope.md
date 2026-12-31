# G-scope — 019 hunting methodology

Date: 2026-12-31 | Base: `main` at `f0e0ad6`

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| An in-scope, attributed request is forwarded and recorded | `traffic/scope_gate.go`, `traffic/scope_matrix_test.go` | `TestScopeGateMatrix` row 1 (200 + one exchange) | PASS |
| An out-of-scope host is refused with the reason, not a blank denial | same | `TestScopeGateMatrix` rows 2 and 4 (`host not in task scope`) | PASS |
| An un-attributed request is challenged and **nothing is recorded** | `traffic/attribution.go` (`EnableAttributionChallenge`), `traffic/scope_matrix_test.go` | `TestScopeGateMatrix` row 3 (407 + record count unchanged) | PASS |
| A marker naming no task is refused by the gate | `traffic/scope_matrix_test.go` | row 5 (`no task attribution`) | PASS |
| The gate is inactive when no loader is installed, so a bare recorder is not a gate | `traffic/scope_gate_test.go:93` `TestScopeGateInactiveWithoutLoader` | that test | PASS |
| A scope loader error does not fall back to "allow" | `traffic/scope_gate_test.go:79` `TestScopeGateLoaderError` | that test | PASS |

```
$ go test ./traffic -run 'TestScopeGate' -count=1
ok  github.com/abdelrhmansilem/virusai/traffic  0.143s
$ go test ./traffic -run 'TestScopeGateMatrix' -count=1 -v
--- PASS: TestScopeGateMatrix (5/5 sub-cases)
```

No environment variables: the traffic tests use their own store and a real proxy over TCP.

## Note on the denial shape

With the attribution challenge installed (on by default in `NewManager`), an un-attributed client now gets `407` where it used to get the gate's `403`. Nothing that worked stops working, but the Electron side is what answers the challenge, and that half is still only in PR #42. Recorded in `specs/023-v0.2.0-beta-hardening/checklist.md` row 1 as well.
