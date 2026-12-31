# G-critic — 020 finding integrity: enforce mode and proof binding

Date: 2026-12-31
Branch: `feat/020-critic-gate` (off `main`, `4bbc6f1`)
Toolchain: `go version go1.26.10 linux/amd64`, PostgreSQL 16.16 (local)

T-025 asks for a critic then validator pass over the two claims this phase rests
on. This file is the **critic** pass. It is written as an attempt to break each
claim, not as a re-read of the code that implements it, and each attempt is a
test that fails if the claim breaks.

Environment for every command below, both variables named:

```
VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:55433/virusaicritic?sslmode=disable
VIRUSAI_PG_HOME=/workspace/pgsql16
go test ./server -run 'TestCritic' -count=1
ok  github.com/abdelrhmansilem/virusai/server  1.822s
```

## Claim A — enforce mode refuses before any row exists (FR-011, SC-003)

The claim as written in `spec.md`: in `enforce`, a finding whose proof does not
bind is refused before any row is written; in `shadow` the row is written and the
verdict records what enforce would have done; in `off` no check runs.

The existing tests (`evidence/gate_test.go`) prove the store obeys a gate that
tells it to refuse, using a stub. They do not prove the **real** gate ever says
no. Every attempt below runs the real gate, wired through
`s.evidenceStore()` with `VIRUSAI_FINDING_GATE` set, against real captured bytes.

| Attempt | Result | Test |
|---|---|---|
| File a finding whose quote appears in no bound body | Refused, `not filed`, zero rows | `TestCriticEnforceRefusesAQuoteNotInTheBody` |
| File the same payload with a correct binding | Filed, `verification_status=verified` | `TestCriticEnforceFilesABoundQuote` |
| Get a row written in `shadow` and read the verdict | One row, note says `enforce would have refused` | `TestCriticShadowWritesAndSaysEnforceWouldRefuse` |
| Get `off` to record a verdict | One row, no shadow note, not verified | `TestCriticOffWritesWithNoVerdict` |
| File with only a `baseline` binding, and with POE L2 | Both refused, zero rows | `TestCriticEnforceRefusesNoProofAndLowPOE` |

**Verdict: PASS.** The refusal happens inside the same transaction as the write
(`evidence/store.go`, gate called after `prepare` and before `RecordFindingTx`),
so the count after a refusal is zero rather than one-then-deleted.

## Claim B — the quote binds to the stored proof body (spec lines 21-22, 73-76)

The claim: what a finding says it proved is checked against the bytes actually
captured, so a quote cannot be invented, borrowed, or truncated into proof.

| Attempt | Result | Test |
|---|---|---|
| Quote the proof, bind a different exchange of the same task | Refused, zero rows | `TestCriticEnforceRefusesAQuoteFromAnotherExchange` |
| Quote something short enough to be a coincidence, in the real body | Refused, zero rows | `TestCriticEnforceRefusesAShortQuote` |
| Bind an exchange that another task had already bound | **Accepted** | `TestCriticCrossTaskTrafficBinding` |

**Verdict: PASS for the binding itself, with one limit found.**

**Limit found by this pass (`traffic_not_task_scoped`).** The evidence store
addresses traffic by id, not by task. A finding in task A can bind an exchange
that was captured while task B was running, and if the quote really is in that
body the gate verifies it. The bytes are real and the quote is in them, so the
claim "the quote binds to a stored body" holds; what does not hold is "the proof
was captured for this task". The test logs the pair of task ids rather than
failing, so the current behaviour is pinned and a later tightening is a
deliberate change.

This is the same shape as the CIDR containment limit recorded in
`specs/018-agent-squad-runtime/verify/G-critic.md`: the refusal that does happen
is conservative, and the gap is named instead of being papered over.

## Independence — not satisfied, and this is the open part of T-025

The pass above was run by the lane that wrote the gate, the store wiring and the
tests it cites. That is the theatre the gate exists to prevent: a reviewer who
wrote the thing under review is not an independent reviewer.

- The verdicts here are **provisional**.
- What T-025 still needs is the **validator** pass: a separate run, by a
  different reviewer, that re-attempts these refutations against the merged tree
  and either signs the verdicts or overturns them. Until then T-025 stays open.

## Verdict summary

| Claim | Verdict | Reason code | Evidence |
|---|---|---|---|
| Enforce refuses before the row exists | PASS (provisional) | `enforce_refuses_before_write` | 5 attempts, `server/finding_gate_critic_test.go` |
| The quote binds to the stored body | PASS (provisional) | `quote_binds_to_body` | 3 attempts, same file |
| Proof is scoped to the task that captured it | REJECT | `traffic_not_task_scoped` | `TestCriticCrossTaskTrafficBinding` |
| Independence of this pass | REJECT | `not_independent` | same lane wrote gate and tests; validator pass not run |
