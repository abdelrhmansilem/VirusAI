# 024 T052 - misconfig mode reads cached evidence only

FR-012: "Misconfiguration hunter mode runs only against cached evidence; with no
cache it makes no outbound request and reports no cached evidence." SC-008:
"Misconfig mode makes zero outbound requests with empty cache."

## A mode, not an agent

The spec is explicit that this is a mode flag on the existing hunter rather than a
new agent, and that is what it is: `tasks.hunting_mode` (`live` by default,
`misconfig_cached`). The same roles, the same tools, one different answer from the
gate.

## Zero outbound requests, at the one place every path passes

`targetCheck.run` asks the engagement's mode immediately after the scope ref, and
in misconfig mode **any declared target is refused** with
`TARGET_CACHED_ONLY` - before the block rules, the pins, the resolution, DNS and
TLS. Every platform path that aims at a target declares it (the http tool, the
browser pane, the proxy, a scanned command), so the refusal is what makes the
count zero rather than a promise that it is.

## "No cached evidence" is a result, not an empty pass

The refusal carries the engagement's cached-evidence count, which is the traffic
already captured and bound to its findings:

- with nothing captured: "It has no cached evidence, so there is nothing to
  analyse: no cached evidence."
- with evidence: "This engagement has 12 cached evidence item(s); analyse those
  instead of probing."

The two read differently on purpose. "We found nothing" and "there was nothing to
look at" are different findings, and a misconfig review that reports the first
when the second is true is the kind of clean bill this project exists to avoid.

A mode that cannot be read is `TARGET_GATE_UNAVAILABLE`: fail-closed, like the
scope profile and the mutating policy.

## The operator's path

```
virusai hunting-mode -task 7              # print the mode and the cached count
virusai hunting-mode -task 7 -set misconfig_cached
virusai hunting-mode -task 7 -set live
```

A CLI and not an agent tool, for the same reason as `exact-endpoints` and
`staged-probes`: a run that could put itself into cached mode would be choosing
which evidence it is judged on.

## Tests

`intercept/misconfig_mode_test.go`:

| Test | What it pins |
|---|---|
| `TestGateRefusesEveryTargetInMisconfigMode` | WebFetch, the http tool and a scanned command are each refused with `TARGET_CACHED_ONLY`, the reason says no outbound request is made, and no approval request is raised |
| `TestGateReportsNoCachedEvidence` | an empty cache reads "no cached evidence"; a cache of 12 names the count and does not claim emptiness |
| `TestGateLiveModeStillReachesTargets` | live mode is untouched |
| `TestGateRefusesWhenTheHuntingModeCannotBeRead` | fail-closed |

`db/task_hunting_mode_test.go`: the default is live, the mode round-trips, an
unknown mode is refused, and a task with nothing captured reports zero.

## Run

`go test ./intercept` ok 7.9s, `./cmd/virusai` ok, `./db` ok 40.6s, `./server` ok
63.2s with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a fresh database, nothing
skipped. `go build ./...` and `gofmt -l .` clean.

## What this does not do

The hunter still has to *read* the cached evidence and say something about it -
this PR is the mode and the refusal that makes zero outbound requests true. The
analysis itself is the hunter's existing work on traffic it can already read.

## Fix: a missing row is the default, not an error

The first cut read the mode with `SELECT ... WHERE id = $1` and returned the scan
error, so an engagement with no row - an older task, a scope whose id no longer
resolves - came back as `TARGET_GATE_UNAVAILABLE` and the run was refused by a
question nobody asked. A real run hit exactly that:
`hunting mode of task 117: sql: no rows in result set`.

The rule is the one the column's default already states: **no row means live**.
Only a row that exists and cannot be read, or a value that is not one of the two
modes, is an error. Fixing it in the fixture would have made the test pass and
left every engagement without a row broken.

`db/task_hunting_mode_test.go` now covers it: a task id the database has no row
for reads as `live` with no error.
