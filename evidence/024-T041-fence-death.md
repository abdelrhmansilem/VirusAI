# 024 T041 - the fence, and what happens when it dies

FR-008: "dead fence invalidates in-flight work and requeues." SC-006 scenario 2:
a worker that exceeds its fence tries to submit, the submission is refused, and
the task is requeued.

T040 hands out the fence on every claim. This PR is the two questions a
submission asks about it, and the requeue that follows. The wiring into a live
run's tool calls is T041b; this PR is the rule and its evidence, so the next one
has something correct to call.

## Two questions, not one

| Question | Function | A "no" means |
|---|---|---|
| may this worker's work still count? | `FenceLive(taskID, fence)` | the claim ended: expired, released, or taken over. The submission is refused. |
| should the task go back in the queue? | `RequeueDeadFence(taskID, fence, reason)` | not necessarily. Somebody else may hold the task now. |

They are separate because refusing the work and requeuing the task are not the
same event. A worker that was overtaken has a dead fence, so its submission is
refused, but the task belongs to the worker that overtook it: putting the task
back in the queue there would take it away from the worker that is doing the job.

## The requeue rule

`RequeueDeadFence` locks the lease row, then:

| Lease row | Requeue? | Why |
|---|---|---|
| no row at all | no | nothing was ever claimed, so nothing died |
| `fence` older than the row's fence | no | overtaken; the task is somebody else's now |
| `fence` matches and the lease is live | no | nothing died; a live claim does not bounce itself |
| `fence` matches and the lease expired or was released | yes | the claim ended and nobody has taken the task |
| `fence` matches, lease dead, task already `done`/`failed`/`timeout` | no | the task finished; late work on a finished task is not a requeue |

A requeue closes the lease (`released_at`, `released_by='fence-death'`) and puts
the task back as `queued` + `status='created'` with `queue_mode='resume'`, which
is the same shape `Enqueue` produces. The fence stays where it is, so the next
claim continues from it rather than restarting at 1.

## Why the reason is stored

A task that bounces back into the queue is a visible thing to whoever is watching
the queue, and "it came back" with no reason is a mystery for the next reader.
Migration 0027 adds `requeued_at` and `requeue_reason` to the lease that died.
Both are stamped once (`COALESCE`), so a second requeue of the same lease cannot
rewrite the first story, and `RequeueDeadFence` refuses to run without a reason.

## Tests

`db/lease_fence_test.go`, each against a real database:

| Test | What it pins |
|---|---|
| `TestFenceLiveOnALiveLease` | a live fence passes, and asking to requeue it changes nothing |
| `TestRequeueDeadFenceRequeuesTheTask` | an expired fence reads dead, the task comes back `queued`/`created`, the reason and timestamp are on the lease, and the next claim gets fence + 1 |
| `TestRequeueDeadFenceLeavesAnOvertakenTaskAlone` | the overtaken worker's fence is dead and its submission would be refused, but its requeue returns false and the new holder's lease is untouched |
| `TestRequeueDeadFenceDoesNotReviveAFinishedTask` | a `done` task stays done, and the requeue reports that it did nothing |

## Run

`go test ./db` with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a fresh database,
on top of T040's branch (#189, itself on `main` at `ca1ff90`):

```
ok  github.com/abdelrhmansilem/virusai/db  36.629s
```

Nothing skipped. `go build ./...` and `gofmt -l .` clean.

## Base

This PR is stacked on #189 (T040), because the `leases` table it reads arrives
there. It retargets to `main` once #189 merges; nothing in it touches #189's
files, so the retarget is clean.
