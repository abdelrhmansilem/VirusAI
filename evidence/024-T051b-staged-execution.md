# 024 T051b - staged execution

FR-011's last two words: mutating probes "are always staged". T051 (#197) made
them opt-in and refused them without the opt-in; this is what happens once the
engagement has opted in.

## Staging is not an approval

An approval stops the run and waits for a person. Staging does the opposite: the
run keeps going, and the request it built waits outside the run for an operator.
The spec lists it as a capability of its own, and it is one - the work does not
block on a human, and the generated request exists afterwards as a thing with a
target, a reason and an expiry.

So the gate's answer to an opted-in mutating request is a refusal **of that call**
with `TARGET_MUTATING_STAGED` and a reason that says it was recorded and not sent.
The worker moves on to its next step; nothing waits.

## The five rules, and where each one lives

| Rule | How it is kept |
|---|---|
| the staged row holds the request, the target, the task and the reason | `staged_probes.request` is the tool input as the model wrote it - a summary is not something an operator can hand back and have executed - plus method, url, host, port, tool and reason |
| no automatic release, ever | nothing in `db/staged_probes.go` moves a row to released; `ReleaseStagedProbe` is called only by the CLI |
| release is an operator action, not an agent tool | `virusai staged-probes -task N -release ID -by NAME`; no agent tool touches the table, same principle as `exact-endpoints` |
| an unreleased request expires, and says expired | `StagedProbeTTL` (24h); `ListStagedProbes` marks anything past its expiry `expired` before reading, and the status never reads `released` |
| the run does not stop, and the evidence says staged | the gate returns a block for the call, not for the run; the refusal's words are "recorded as staged probe #N and was not sent" |

A released request runs **once**: `TakeReleasedProbe` moves the row to `used` in
the same statement that finds it, so two workers cannot both spend it, and the
second attempt at the same request is staged again.

The existing approval flow is untouched: pins still decide host scope, and a
staged probe is a separate object with a separate lifecycle.

## Lifecycle

```
staged ──release──▶ released ──spent by a matching request──▶ used
   │
   ├──discard──▶ discarded
   └──expiry───▶ expired
```

One way only. A used, discarded or expired row is never revived; a new request is
a new row. Staging the same (task, method, url) while one is already waiting keeps
the waiting row rather than piling up duplicates.

## Tests

`intercept/staged_gate_test.go`:

| Test | What it pins |
|---|---|
| `TestGateStagesAnOptedInMutatingRequest` | the call is refused as staged, one row is written with method/url/host/tool, the reason says opted in, and the row holds the request as written |
| `TestGateRunsAReleasedRequestOnce` | a released request is not staged, is not re-staged the first time, and is staged again the second time (spent once) |
| `TestGateRefusesWhenTheRequestCannotBeStaged` | a staging failure refuses the call - it never falls through to being sent |
| `TestGateDoesNotStageReads` | a GET writes nothing |

`db/staged_probes_test.go`: round-trip and release-once (including that nothing
is spent before a release, that a release with no operator name is refused, and
that re-releasing a used row is `ErrProbeNotStaged`); expiry marks `expired` and
can be neither released nor spent; discard ends the row and it is never spent.

## Run

`go test ./intercept` ok 7.9s, `./cmd/virusai` ok, `./db` ok 40.4s, `./server` ok
63.4s with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a fresh database, nothing
skipped. `go build ./...` and `gofmt -l .` clean.

## Base

Stacked on #197 (the opt-in), because staging is what happens after the opt-in
says yes. It retargets to `main` when #197 merges.
