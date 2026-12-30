# 024 T044 - the per-host rate pacer

FR-009's last unbuilt number: per-host rate <= 1 req/s. The parallelism caps say
how many requests may be in flight at one host; this says how often they may
start.

## Why a cap is not enough

Per-host parallel 1 with a fast target means one request after another with no
gap at all - a hundred requests a second against a box that answers in ten
milliseconds. "We were polite" then depends on how fast the target is, which is
not a property of our code.

## Start to start

The spacing is measured **start to start**, and the reservation is made when a
request starts, not when it finishes. End-to-start spacing would add the response
time to the interval, so a target answering in 60ms under a 100ms interval would
be hit every 160ms - the target's own speed setting our rate. And the mirror
image: if the interval were applied after the response, two fast responses could
come 1ms apart inside the same second.

Implementation: `ParallelLimits` keeps `next[host]` - the earliest moment the next
request at that host may start. A request reserves `max(now, next[host])`, and the
next slot is that reservation plus the interval. The reservation happens under the
lock, so two concurrent callers cannot take the same slot.

## Waiting is ctx-aware

The wait happens **after** the host and global slots are taken, so a request
waiting its turn at one host is not also blocking another host's slot. If the
context is cancelled during the wait, the slots are given back and the call
returns the context's error: a paced request that is cancelled does not wait for a
turn it will never use.

Different hosts do not wait for each other: `next` is per host.

## Where the number comes from

`per_host_rate_per_second`, the sixth FR-009 budget, stored with the others and
applied at startup with them (`applyBudgets` calls `WithHostRate`). 0 means no
pacing, which is the only sane reading of "zero requests per second".

## Tests

`intercept/pacer_test.go`, measuring the actual timing rather than asserting the
calls passed - a pacer that is not there also lets every call pass:

| Test | What it measures |
|---|---|
| `TestPacerSpacesStartsAtOneHost` | three requests at one host take at least two intervals in total, and not far more |
| `TestPacerIsStartToStart` | a 60ms answer under a 100ms interval gives gaps of about 100ms, not 160ms - the end-to-start mistake would show up here and nowhere else |
| `TestPacerWaitIsCancellable` | a cancelled context returns promptly and gives its slots back |
| `TestPacerDoesNotSerializeHosts` | two different hosts do not wait for each other |

`server/budgets_test.go` also asserts the stored rate reaches the pacer: 5 req/s
becomes a 200ms interval.

## Run

`go test ./intercept` ok 13.5s, `./cmd/virusai` ok, `./db` ok 41.2s, `./server` ok
71.0s with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a fresh database, nothing
skipped. `go build ./...` and `gofmt -l .` clean.

## Base

Stacked on #200 (the budgets as settings), because the rate is one of those
settings. It retargets to `main` when #200 merges.
