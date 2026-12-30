# 024 T041b - the fence a tool call passes

FR-008: "dead fence invalidates in-flight work." SC-006 scenario 2: a worker that
exceeds its fence tries to submit, the submission is refused, and the task is
requeued.

## What was already there, and what was not

The intent claim lease already exists: `unclaim_token` plus `last_heartbeat_at`
on `exploration_nodes`, a fresh random token per claim (`ClaimIntentToken`), a
heartbeat every `IntentClaimHeartbeatInterval` (15s), a claim that may be taken
over once its heartbeat is older than `IntentClaimTTL` (90s), and intent state
writes fenced on the token (`SettleIntentClaim*` are `WHERE ... unclaim_token=$4`).
`ResetRunningIntents` already puts an intent whose claim expired back to `open`.

What was **not** there is the tool call. A worker whose claim had been taken over
could still run a tool - reach a target, send a request - and only discover it was
fenced out when its next state write silently failed. "The write is refused
afterwards" is not "the work does not happen", and the work is the part that has
effects outside our database.

This PR adds the gate, and nothing else: no new claim machinery, no second lease.

## The gate

`steerHooks` (the wrapper around the task's guard hooks, which every worker tool
call already passes through) gains a `fence` callback, checked before anything
else, including the steering and budget layers. `runIntent` installs it against
the claim token the run holds:

```go
live, err := t.Store.ClaimTokenLive(intent.ID, token)
if live { return true, "" }          // the call proceeds
reopened, _ := t.Store.ReopenDeadClaim(intent.ID, token)
return false, "[Claim fence] ... The tool call was not executed."
```

Two small store functions:

| Function | Question | Answer |
|---|---|---|
| `ClaimTokenLive(intentID, token)` | is this claim still live? | true only when the intent is `running` under that token **and** its heartbeat is inside `IntentClaimTTL` |
| `ReopenDeadClaim(intentID, token)` | does the work go back to the pool? | true only when the intent is still `running` with no token or with the caller's token **and** its heartbeat has lapsed |

## The rule that carried over from T041

`ReopenDeadClaim` refuses when the intent is running under a **different** token.
That worker owns the work now; reopening the intent underneath it would hand the
same work to two workers. Same shape as the task-level rule in #190: a dead fence
requeues only when it is the newest one on the row. A worker that was overtaken is
fenced out, and the work belongs to whoever overtook it.

## The refusal is named

The blocked call carries a message that says what happened and whether the work
went back to the pool, because the worker's next turn has to decide something:

```
[Claim fence] This intent's claim is no longer live - it was taken over, or its
heartbeat lapsed past the claim TTL. The tool call was not executed. The intent
has been put back in the pool for whichever worker claims it next.
```

or, when somebody else holds it:

```
... The tool call was not executed. Another worker holds this intent now, so it
was not reopened.
```

## Fail-closed when the check itself fails

If the claim check cannot run (the query errors), the gate refuses the call:

```
[Claim fence] Could not verify the claim on this intent: the claim check itself
failed, so the tool call was not executed. This says nothing about whether the
claim is still live - retry once the database answers.
```

The harms are not equal. A worker stopped by mistake waits and retries; a tool
call that should not have run has already sent a request to somebody else's
system, and that does not come back. The refusal says **could not verify**, not
**the claim is dead**, because the two are different facts and whoever reads the
log needs to know which one happened.

The closure is also stable on its own: a database that cannot answer is not
renewing this claim's heartbeat either, so the intent dies at `IntentClaimTTL`
whether or not the gate lets the call through. Closing stops work that was about
to end anyway.

## Tests

`db/intent_fence_test.go`, real database:

| Test | What it pins |
|---|---|
| `TestClaimTokenLiveFollowsTheHeartbeat` | a fresh claim is live; the same token with a lapsed heartbeat is not; an empty token is refused and a wrong token is simply not live |
| `TestReopenDeadClaimRequeuesTheIntent` | a dead claim puts the intent back to `open` with no token, and a second reopen is a no-op |
| `TestReopenDeadClaimLeavesATakenOverIntentAlone` | after a takeover and a new claim, the old worker's reopen returns false and the new claim is untouched and still live |

`server/engine_fence_test.go`:

| Test | What it pins |
|---|---|
| `TestPreToolUseRefusesADeadClaim` | the call is blocked, the message names the fence and says the call did not run, and the inner hooks are never reached |
| `TestPreToolUseLetsALiveClaimThrough` | a live claim delegates to the inner hooks exactly once |
| `TestPreToolUseWithoutAFenceIsUnchanged` | no fence installed means no behaviour change |
| `TestPreToolUseRefusesWhenTheClaimCannotBeVerified` | an unverifiable claim blocks the call, and the message says "could not verify", not "no longer live" |

## Run

`go test ./db` and `go test ./server` with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME`
on fresh databases, on top of #190's branch:

```
ok  github.com/abdelrhmansilem/virusAI/db      36.891s
ok  github.com/abdelrhmansilem/virusAI/server  61.772s
```

Nothing skipped. `go build ./...` and `gofmt -l .` clean.

## What this leaves for T042

The task-level `leases` from T040 stays the pump's "one dispatch per task" rule.
When T042 brings the pump, the gate asks **both** questions and refuses when
either fence is dead - the task lease (is this task still mine to dispatch) and
the intent claim (is this unit of work still mine to perform). They are different
questions, so neither replaces the other.
