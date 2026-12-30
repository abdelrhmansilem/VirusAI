# 024 T012 - class ownership at candidate creation

**Change**: `agent/family_ownership.go` (new) holds the check and the call-time gate;
`agent/tools.go` calls it in `add_finding` before anything is written. `agent/family_ownership_test.go`
is new.

## The rule, in the one place it is decided

`CheckCandidateClassOwnership(role, class)`:

- No role (chat or legacy run): allowed. There is nothing to check against.
- A non-family role: allowed. The 016 finders are the discovery layer; they may record what they
  saw, and the tier rule keeps them out of `specialist_validated` (T013).
- A family role: the class must be in its set. A class owned by another family is refused, and
  the refusal names the owning family. A class no family owns is allowed to exist as a candidate,
  because FR-003 keeps it out of `specialist_validated` rather than out of existence.
- A manifest that cannot be loaded refuses every family role. A gate that fails open is not a
  gate.

`RequireCandidateClassOwnership` is the call-time form, the sibling of `RequireStageForTool`: it
refuses and records the attempt in `hunting_violations` (tool `add_finding`, stage `discovery`,
the reason naming the class and its owner) before returning the error to the model. A tool error
alone would leave no trace, and a specialist reaching for another family's class is exactly what
an operator needs to see.

The refusal happens before `RecordFinding`, so a denied call writes no candidate row.

## Why no migration

`hunting_violations` (migration 0015) already stores task, agent, role, tool, stage, reason and
time. The class and its owner are in the reason. A column for them would duplicate a string that
is already queryable, so this task adds none. The plan lists a migration for this task; it is not
needed, and adding an unused column would be worse than saying so.

## Acceptance: allowed, denied, and the denial recorded

```
$ go test ./agent/ -run 'TestCheckCandidateClassOwnership|TestRequireCandidateClassOwnership' -v
--- PASS: TestCheckCandidateClassOwnershipAllows
--- PASS: TestCheckCandidateClassOwnershipRefuses
--- PASS: TestRequireCandidateClassOwnershipRecordsTheAttempt
--- PASS: TestRequireCandidateClassOwnershipRecordsNothingWhenAllowed
--- PASS: TestCheckCandidateClassOwnershipFailsClosed
```

Allowed: a family role and its own class, a second class of the same family, `"  SQLi "` from a
model resolving to `sqli`, a generic finder, a run with no role, and an unowned class.

Denied: another family's class (refusal names `family-client-side`), a class from a third family,
and a family role passing no class at all.

Recorded: the denied call writes exactly one violation row naming task, agent, role, tool and a
reason that contains both the class and its owner; the allowed call writes none.

## Test state

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were both set, against a local PostgreSQL 16.16 cluster on
127.0.0.1:55433. `go test ./agent/...` passes (agent 6.0 s, agent/families 0.003 s), `go test
./db -count=1` passes in 22.6 s, `go build ./...` and `go vet ./agent/` exit 0.

## What this does not do

It does not touch the tier a candidate can reach. An unowned class still becomes a candidate here;
refusing `specialist_validated` for it is T013.
