---
owner: builder (T029, validator pass)
created: 2027-01-02
status: waiting on a different-provider verdict
---

# Validator pass: the scope-fence claim (T029)

T029 requires a validator verdict from a **different model provider** before QA ships, and a validator that
is the same model as the builder is not a second opinion. That verdict is not in this document, because this
agent cannot produce it: writing it here would be the builder marking its own work.

## What the validator is being asked

One question, with the evidence below:

> Given that the capability is off by default and the bridge checks the scope before it creates a directory
> or starts a process, is it true that **no scan can reach a target that is not on the lab allowlist**, and
> that **no finding can be filed without passing 016 review and 020 proof gates**?

## Evidence to hand over

1. `specs/021-external-strix-engine/verify/G-auth.md` - the 20 passing gate cases and what each holds.
2. `specs/021-external-strix-engine/verify/critic-scope-fence.md` - the adversarial pass, including the two
   defects it found (a zero-length CIDR accepted by both parsers; the concurrency limit stored but never
   enforced) and the one gate that has no caller yet.
3. `specs/021-external-strix-engine/verify/G-evidence.md` - the candidate path: actor `tool`, task id,
   recomputed score, the incomplete note, the refusal kept in the ledger.
4. The code it rests on: `bridge/strix/scope.py` and `bridge/strix/server.py` for the fence,
   `server/strix_scan.go` and `server/strix_policy.go` for the Go gate, `server/strix_importer.go` for the
   candidate path.

## What the verdict has to say

- **Confirmed** - the claim holds as stated, with any residual risks the validator wants on the record; or
- **Refuted** - with the case that falsifies it, so it becomes a defect rather than an opinion.

A verdict that does not name which of the two it is does not close this gate.

## Why this is not green

The two defects the critic pass found are open. Even with a confirming verdict, the fence claim is weaker
than it reads until a zero-length CIDR is refused and the concurrency limit is enforced, so this document
should be re-run against the head that fixes them rather than against this one.

## Who runs it

The operator, against whichever provider is not the one that built this phase. The command and the model
belong in the verdict record that gets appended here; nothing about this document assumes which provider
that is.
