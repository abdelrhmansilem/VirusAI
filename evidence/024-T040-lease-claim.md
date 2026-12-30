# 024 T040 - the scheduler's claim

FR-008: "Scheduler claims a task before launch (lease row: owner + expiry); dead
fence invalidates in-flight work and requeues." SC-006 scenario 1 is this PR: a
claim exists, and no second claim succeeds while the lease is live.

## Why the row and not the process

A claim kept in the process that made it is a claim that dies with the process,
and two instances over the same queue would each launch the same task. The claim
is therefore a row: `leases`, one per task, with an owner and an expiry.

The claim is also one statement. Asking "is it free?" and then writing "it is
mine" is two round trips with a window between them, and the window is where both
instances win. `ClaimTask` is a single `INSERT ... ON CONFLICT (task_id) DO
UPDATE`, so the check and the write are the same operation:

```sql
INSERT INTO leases (task_id, owner, fence, expires_at)
VALUES ($1, $2, 1, now() + make_interval(secs => $3))
ON CONFLICT (task_id) DO UPDATE SET owner = EXCLUDED.owner,
                                    fence = leases.fence + 1,
                                    acquired_at = now(),
                                    expires_at = EXCLUDED.expires_at,
                                    released_at = NULL
WHERE leases.released_at IS NOT NULL OR leases.expires_at <= now()
RETURNING ...
```

No row back means the conflict fired and the existing lease is neither released
nor expired: the task is held. The refusal is a `LeaseHeldError` naming the holder
and the expiry, because "already claimed" does not tell a caller whether to wait
or to go looking for a stuck worker.

## One row per task, and why

The first version of the migration used a partial unique index on
`task_id WHERE released_at IS NULL`, so a released lease kept its row and the next
claim inserted a new one. That resets the fence to 1, and a fence that can repeat
is not a fence: T041 refuses evidence from a worker whose fence is not the live
one, and a reset makes the stale worker's `1` indistinguishable from the new
holder's `1`. The unique index is on `task_id` alone now, one row per task kept
forever, and the claim clears `released_at` instead of inserting beside it.

| State of the row | Next claim |
|---|---|
| live (`released_at` NULL, `expires_at` in the future) | refused, `LeaseHeldError{Owner, ExpiresAt}` |
| released | taken over, fence + 1 |
| expired, never released (a worker that died) | taken over, fence + 1 |

`LiveLease` answers the same question for a reader and treats an expired,
never-released row as not live, since the next claim walks over it.

## Releasing

`ReleaseLease(taskID, owner, fence)` requires all three to match the live row. A
worker whose lease expired and was taken over has no business releasing the claim
somebody else now holds, so that call returns `ErrLeaseStale` and leaves the live
lease alone. This is the same fence the T041 submission check will read.

## Tests

`db/lease_test.go`, each against a real database:

| Test | What it pins |
|---|---|
| `TestClaimTaskRefusesWhileLeaseIsLive` | the second claim is `ErrLeaseHeld`, the error names `worker-a`, and the live row did not move |
| `TestClaimTaskTakesOverExpiredLease` | an expired lease reads as not live, the next claim takes the same row with fence + 1 |
| `TestReleaseLeaseFreesTheTask` | release frees the task, the next claim gets fence + 1, and a release from the old fence or the wrong owner is `ErrLeaseStale` and does not disturb the holder |
| `TestClaimTaskRejectsUnfenceableClaims` | no owner, no ttl, no task are refused before the table is touched |

## Run

`go test ./db` and `go test ./server` with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME`
set against fresh databases, on top of `main` at `ca1ff90`:

```
ok  github.com/abdelrhmansilem/virusai/db      36.615s
ok  github.com/abdelrhmansilem/virusai/server  63.538s
```

Nothing skipped. `go build ./...` and `gofmt -l .` clean.

## What this PR does not do

T041 adds the fence check on evidence submission and the requeue of a task whose
fence died; T042 adds per-host parallelism; T043 adds the budget knobs. This PR is
the claim and the release only, so the next one has a fence to check against.
