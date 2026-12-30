# 024 T011 - one prompt per family role

**Change**: `agent/families/prompt.go` (new) renders a prompt per family from the manifest;
`agent/promptcatalog.go` gains `FamilyPromptSeeds()`, which returns all nine keyed by role.
`agent/families/manifest.json` gains `preferred_skills` per family (empty today, declared and
validated so 005A can fill it without a schema change). `agent/family_prompt_test.go` is new and
`agent/prompt_budget_gate_test.go` now holds the nine family prompts to the same budget.

## Why the prompt is rendered, not written nine times

The class set in a prompt has to be the class set the registry gives the role. Nine hand-written
constants would drift the first time the taxonomy moved, and a prompt that claims a class the
role does not own is a false statement the model then acts on. So the prompt is a template over
the manifest: `Owns`, `FamilyFor` and the prompt all read one file.

## What every family prompt says

- Its role and family.
- Its full closed class set.
- A `specialist_validated` candidate must carry one of those classes; a class outside the set is
  refused and the attempt recorded.
- It finds and never validates, including its own candidates.
- An unowned class can be recorded but cannot reach `specialist_validated`.
- `poc_verified` and `replay_stable` are the reviewer's call, and no tier is awarded on the
  specialist's word: a finding does not become `poc_verified` because the model says it ran, and
  evidence is what a reviewer can re-run rather than a description of what was done.
- Never write outside the engagement scope, never plant anything in a target we do not own
  (the owner's canary decision, T003).

## Acceptance: the prompt renders with its role name and class set

```
$ go test ./agent/ -run 'TestFamilyPrompt|TestPromptBudget' -v
--- PASS: TestFamilyPromptSeeds (0.00s)
--- PASS: TestFamilyPromptRefusesAnUnknownFamily (0.00s)
--- PASS: TestPromptBudgetHoldsForEveryRole (0.00s)
```

Budget, measured in the same run: the nine family prompts land at 7,111 to 7,167 estimated
tokens against the 16,000 ceiling, with the worker tool set and the hunter block appended. The
largest built-in prompt in the repository is 10,357 (pentest).

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were both set for that run, pointed at a local zonky
cluster on 127.0.0.1:55433. Neither package here has a database test, so these are real passes
and not skips either way.

On this branch, with both variables set: `go test ./db -count=1 -v` reports 298 pass, 0 fail and
0 skip (28.7 s), `go test ./server -count=1` is ok (61.9 s), and the remaining 20 packages pass
under `-p 1`.

`go test ./agent/`, `go vet ./agent/...` and `go build ./...` all exit 0.

## Failure paths covered

An unknown family or role name returns an error instead of an empty prompt, and the role spelling
and family spelling render the identical text. A manifest whose `preferred_skills` is not
kebab-case, or lists a skill twice, is refused by the validator added in this PR (the same table
tests in `agent/families` cover the field).

## Stacked

This branch is based on `feat/024-t010-family-manifest` (#62), because it reads the manifest that
PR adds. Merge #62 first; until then GitHub shows its commit here too.
