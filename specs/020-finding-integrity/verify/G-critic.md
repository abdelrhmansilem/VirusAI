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
| Bind an exchange captured for another task | Refused, `traffic_belongs_to_another_task`, zero rows | `TestCriticCrossTaskTrafficBinding` |
| Bind an exchange with no task attribution | Refused, `traffic_not_attributed`, zero rows | `TestCriticUnattributedTrafficIsRefused` |

**Verdict: PASS.**

**The gap this pass found, and what closed it.** On the first run, the third
attempt was **accepted**: the evidence store addresses traffic by id, not by
task, so a finding in task A could bind an exchange captured while task B was
running and the gate verified it. The bytes were real and the quote was in them,
so "the quote binds to a stored body" held; "the proof is this finding's" did
not, and that is the claim the gate is actually making.

Closed by one check in the gate, not by rebuilding the store:
`evidenceAttribution` runs before the verdict is accepted and refuses on two
named facts - `traffic_belongs_to_another_task` when the exchange names another
task, and `traffic_not_attributed` when it names none. The second is the
stricter reading and is deliberate: an unattributed row is engine-global
history, so nothing shows it was captured for this task, and a claim about this
finding's evidence cannot rest on it. If that reading is ever too strict for
legacy captures, relaxing it is a one-line change in `evidenceAttribution` with
the reason code already in place.

The cross-task test now proves both halves: the owning task files the same
exchange with the same quote and is written, and the other task is refused with
the attribution reason - so the refusal is about whose evidence it is, not about
the quote failing to bind.

## The validator pass, and the three fixes it asked for

The independent validator pass signed both claims and raised three defects. Each
is closed here, with the test that proves the refusal rather than merely the
absence of an acceptance.

**1. An off-mode row was indistinguishable from a judged one.** With the gate off
nothing judged the evidence, yet the row looked like one the gate had refused.
There is now a fourth state, `unjudged` (`db.VerificationUnjudged`), written when
the gate is off with the note "the false-positive gate was off; no one judged
this evidence". It is deliberately not `unverified` (a verdict someone reached)
and not `not_assessed` (the gate tried and could not decide). The findings table
labels it "Not judged", and reports and SARIF pass the value through, so a
dashboard can tell the three apart. `TestCriticOffWritesWithNoVerdict`,
`TestVerificationColumnsExistWithHonestDefaults`.

**2. Evidence from another engagement stays refused, even as support.** The
attribution check runs over every binding, not only the proofs, so a baseline
captured for another task is refused with the same reason. This is the intended
reading: another engagement's traffic is not context for this one, even as
background. If a finding needs outside context, it goes in the notes; it is not
witnessed to as evidence. `TestCriticSupportingEvidenceFromAnotherTaskRefused`.

**3. `evidenceAttribution` failed open on errors.** "No such row" and "the query
failed" are not the same fact, and neither is a pass. Now: `sql.ErrNoRows` means
the attribution is unknown and refuses with `traffic_not_attributed`; any other
error refuses with `traffic_attribution_unavailable`; and a server without a
traffic store refuses with the same reason rather than vouching for nothing.
`TestCriticAttributionUnavailableIsRefused`, `TestCriticMissingExchangeIsNotSkipped`.

**What those branches actually cover, corrected by the second validator pass.**
They are not what a finding normally hits. The store's `prepare` step resolves
every traffic id before the gate is called, so a missing row or an unreachable
store fails there first, and the attribution branches are reachable only in the
window between that read and the attribution query (the row is removed in
between), or when the server is built without a traffic store. The code is right
and the refusals are right; an earlier draft of this file described the three
cases as ordinary paths, which they are not. Corrected here rather than left to
read as coverage it does not have.

**4. A successful retest could not lift `unjudged`.** The retest upgrade list in
`db/finding_retests.go` named `unverified`, `not_assessed` and `blocked` only, so a
finding recorded while the gate was off stayed `unjudged` forever even after a
retest reproduced it - "nobody ever looked" printed on a row somebody had looked
at. `unjudged` is now in that list: a completed reproduced/fixed retest lands as
`verified` with its retest note. A retest that does not conclude leaves the state
alone, which is what it does for every other status.
`TestRetestUpgradesUnjudgedToVerified`, `TestRetestFailedKeepsUnjudged`.

## Independence — not satisfied, and this is the open part of T-025

The pass above was run by the lane that wrote the gate, the store wiring and the
tests it cites. That is the theatre the gate exists to prevent: a reviewer who
wrote the thing under review is not an independent reviewer.

- The verdicts here are **provisional**.
- The **validator** pass has now run, independently, and signed both claims. It
  also raised the three defects above, which are closed here. The verdicts below
  therefore stand on two passes: this critic pass, and the independent validator
  that re-attempted the refutations.

## Verdict summary

| Claim | Verdict | Reason code | Evidence |
|---|---|---|---|
| Enforce refuses before the row exists | PASS (provisional) | `enforce_refuses_before_write` | 5 attempts, `server/finding_gate_critic_test.go` |
| The quote binds to the stored body | PASS (provisional) | `quote_binds_to_body` | 4 attempts, same file |
| Proof is scoped to the task that captured it | PASS (provisional) | `traffic_belongs_to_another_task` | `TestCriticCrossTaskTrafficBinding`, `TestCriticUnattributedTrafficIsRefused`, `TestCriticSupportingEvidenceFromAnotherTaskRefused` |
| A row nobody judged is distinguishable | PASS (provisional) | `gate_off_is_unjudged` | `TestCriticOffWritesWithNoVerdict`, `TestVerificationColumnsExistWithHonestDefaults` |
| An attribution check that cannot run refuses | PASS (provisional) | `traffic_attribution_unavailable` | `TestCriticAttributionUnavailableIsRefused`, `TestCriticMissingExchangeIsNotSkipped`; reachable only in the prepare-to-attribution window, as noted above |
| A retest is a judgement, including on an unjudged finding | PASS | `retest_upgrades_unjudged` | `TestRetestUpgradesUnjudgedToVerified`, `TestRetestFailedKeepsUnjudged` |
| Independence of this pass | REJECT | `not_independent` | same lane wrote gate and tests; validator pass not run |
