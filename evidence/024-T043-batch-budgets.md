# 024 T043 - the recon batch budget

FR-009's remaining three numbers: recon batch 25, strict per-target 15s, batch
window 240s. SC-009: "budget knobs project-level and respected by recon", with the
independent test "set a project budget, run a recon batch, assert the batch stops
at the configured size/time".

## What a batch is

There was nothing in the engine a batch mapped to: `server/engine_budget.go`
meters tokens and turns per run, and that is all. A batch here is **one run's
work**, and the size is counted from the targets that run actually reached.

The alternative was to count the intents a worker claims in one pass. That
measures work items, not targets, so "at most 25 targets" would have been a title
over a number that measures something else. The count comes from the transport,
where a request is aimed at a host, because that is the only place in this engine
where a target is a fact.

## The four rules, and where each one lives

| Rule | How it is kept |
|---|---|
| count targets the run actually reached, not a declaration | `batchBudget.Admit` is called from `limitedTransport.RoundTrip`, so the count moves when a request is aimed somewhere |
| a target counts once | the budget holds a set keyed on `intercept.HostKey`, so fifty requests to one box are one target |
| the window stops **new** work, and cancels what is running | past the deadline `Admit` refuses and calls the run's `CancelCauseFunc` with the window stop; no request is pulled out of the middle of its exchange |
| the per-target limit is a deadline, not a sleep | `Admit` returns a context with a 15s deadline; the slot is released when the body is done, so a target that finishes in two seconds moves on in two seconds |

## The two stops are different events

```go
BatchStoppedOnTargets = "targets"  // "recon batch stopped: 25 distinct targets reached, the configured limit"
BatchStoppedOnWindow  = "window"   // "recon batch stopped: the 4m0s window closed before this target started"
```

They mean different things to whoever reads the log - out of targets it may touch
versus out of time - so they are different strings, different `BatchStop.Reason`
values, and the run logs which one happened along with how many targets it
reached. A test asserts the two messages are not equal.

## One place for the numbers

`DefaultReconBatchTargets`, `DefaultStrictPerTarget` and `DefaultBatchWindow` sit
next to `DefaultPerHostParallel` and `DefaultGlobalParallel` in
`intercept/parallel.go`: five FR-009 numbers, one file, no second copy. T060
persists them as project settings; until then these are the defaults.

## Tests

`server/batch_budget_test.go`:

| Test | What it proves |
|---|---|
| `TestBatchBudgetStopsOnTargetCount` | the same host twice counts once, the third distinct target is refused at a limit of 2, the refusal names the count, and a known target does not slip through after the stop |
| `TestBatchBudgetStopsOnWindow` | after the window closes a new target is refused with the window reason, the run's cancel is called with that same reason, and the two stop messages differ |
| `TestBatchBudgetPerTargetDeadline` | an admitted target carries a deadline of the configured length, and a second piece of work at the same target gets its own |
| `TestBatchBudgetDefaults` | the defaults are 25 / 240s / 15s and they are the ones in `intercept/parallel.go` |

## Run

`go test ./intercept ./server` with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a
fresh database, on top of #193's branch:

```
ok  github.com/abdelrhmansilem/virusAI/intercept  8.090s
ok  github.com/abdelrhmansilem/virusAI/server    62.400s
```

Nothing skipped. `go build ./...` and `gofmt -l .` clean.

## What this PR does not do

The knobs are engine-global defaults; T060 makes them project settings and T061
puts them in the UI. The cached-evidence half of User Story 6 is FR-012, which is
a different task.
