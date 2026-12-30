# 024 T060 - the budgets as settings

FR-009's five numbers were constants in two packages. This makes them stored
settings an operator can change, and applies them at startup.

## What is stored

One settings row (`budgets.execution`), read and written through
`db.BudgetSettings`:

| Key | Default (FR-009) |
|---|---|
| `per_host_parallel` | 1 |
| `global_parallel` | 2 |
| `recon_batch_targets` | 25 |
| `strict_per_target_seconds` | 15 |
| `batch_window_seconds` | 240 |

**Missing reads as the default.** A partial row keeps the defaults for everything
it does not name, and an install that never writes the row behaves exactly as it
did before this file existed.

**Nonsense is refused at write time**, not at read time: a per-host parallelism of
0 stops every request, and a run that silently stopped is worse than one that
never started. Zero or negative for either parallelism, a batch of 0 targets, or a
sub-second time limit are all refused.

Engine-global, not per project: the spec's assumption is that project settings
land with 015, and until then the budgets are engine-global. When they become
per-project this file is where the lookup changes; nothing else needs to.

## What "apply" means

`applyBudgets` is the one place that installs them, and it does two things:

1. `intercept.SetDefaultParallelLimits(perHost, global)` replaces the shared
   limiter, so the per-host and global caps every transport already goes through
   take the stored numbers. It is called at startup, before any request runs: a
   limiter swapped while requests are in flight would release slots on the wrong
   counter set.
2. `runBudgets` holds the rest, and `runIntent` builds each run's recon batch from
   it instead of from constants - so the batch size, the per-target deadline and
   the window follow the settings too.

A failure to read the settings logs and keeps FR-009's defaults. A budget nobody
could read is not a reason to refuse to start.

## The operator's path

```
virusai budgets
virusai budgets -set global_parallel=4 -set batch_window_seconds=120
```

Prints all five either way. CLI and not an agent tool: these are the numbers that
decide how hard a run may lean on someone else's system, and the run is the thing
they constrain.

## Tests

`db/budget_settings_test.go`: defaults are FR-009's numbers; a full round-trip; a
partial write keeps the other defaults; five nonsense values are each refused.

`server/budgets_test.go`: applying settings of 3 per host / 6 global / 40 targets
/ 20s / 300s changes the batch the engine builds **and** the shared limiter - a
fourth request at one host is refused under a per-host cap of 3, and after
restoring the defaults the cap of 1 is back. That is the difference between a
setting that persists and a setting that applies.

## Run

`go test ./intercept` ok 8.0s, `./cmd/virusai` ok, `./db` ok 40.4s, `./server` ok
62.4s with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a fresh database, nothing
skipped. `go build ./...` and `gofmt -l .` clean.

## Not in this PR

The per-host **rate** (1 req/s) from the same FR-009 list has no implementation
anywhere yet - it is a pacer, not a cap, and it belongs in its own change rather
than being smuggled in with the settings. T061 is the settings UI.
