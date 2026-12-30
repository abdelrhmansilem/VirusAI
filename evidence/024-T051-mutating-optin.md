# 024 T051 - the mutating-probe opt-in

FR-011: "Mutating verbs require allow_mutating_probes + mutating_probe_methods and
are always staged." SC-007 case 2: "Given no allow_mutating_probes, When a POST is
sent through the gateway, Then it is refused before DNS/TLS work."

This PR is the opt-in and the refusal. The "always staged" half is a separate
question and is not in it (see the end).

## Two halves, neither implying the other

| Column | Meaning |
|---|---|
| `allow_mutating_probes` | the engagement agreed to mutating probes at all |
| `mutating_probe_methods` | which methods that agreement covers |

An engagement with the flag on and no methods allows **nothing**. That is the safe
reading of a half-configured scope: a flag alone would turn "we discussed
mutating" into "POST, PUT, PATCH and DELETE are all fine", which nobody said. The
methods are upper-cased and de-duplicated at write time, and the flag can be
turned back off.

## Where the refusal happens

In `targetCheck.run`, immediately after the scope ref is resolved and **before
the block rules, the pins, the resolution, DNS and TLS** - the request never gets
far enough to touch a target. The method comes from the tool input
(`declaredMethod`): the platform's own clients only send a mutating verb when the
input says so, and a tool that names no method is a read.

Three refusals, each naming the missing half:

```
POST is a mutating method and task 7 did not opt into it: set allow_mutating_probes
and name POST in mutating_probe_methods before sending it

DELETE is a mutating method and task 7 allowed only POST; add DELETE to
mutating_probe_methods before sending it

POST is a mutating method and task 7 opted in without naming any method; add POST
to mutating_probe_methods before sending it
```

Code: `TARGET_MUTATING_NOT_ALLOWED`, outcome `mutating_not_allowed`. The refusal
deliberately does not read like a scope refusal: "not in scope" and "you did not
ask for this verb" are different problems, and the operator fixes them in
different places.

A policy that cannot be read is `TARGET_GATE_UNAVAILABLE`: fail-closed, as with
the exact-endpoint profile.

## Tests

`intercept/mutating_gate_test.go`: POST refused without the opt-in, with the
method and the flag named and with a reason that is not the scope wording; DELETE
refused when only POST was allowed, and POST accepted in the same engagement; a
flag with no methods refusing; GET and a method-less tool untouched; an unreadable
policy refused as `TARGET_GATE_UNAVAILABLE`.

`db/task_mutating_test.go`: a new task is off with no methods; methods are
upper-cased, trimmed and de-duplicated; the flag with no methods stores as it is;
the flag can be turned off.

## Run

`go test ./intercept` ok 7.9s, `./db` ok 39.1s, `./server` ok 63.4s with
`VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` on a fresh database, nothing skipped.
`go build ./...` and `gofmt -l .` clean.

## Not done: "always staged"

FR-011's last two words. "Staged" is not defined anywhere in the spec or the code,
and it could mean at least two different things:

1. a mutating request always raises a human approval, even when a pin already
   covers the host - the gate's existing approval flow, forced for mutating verbs;
2. a mutating request is written to a staging table and executed later by an
   explicit operator action - a queue with a second step.

They are different products: the first is a gate decision, the second is a new
subsystem. So T051 is **not** ticked in tasks.md; the acceptance case (SC-007
case 2) is met, and the staging half waits on which of the two was meant.
