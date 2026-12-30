# 024 T050a - the exact-endpoint profile and its loader

FR-010: "Exact-endpoint scope profile is opt-in per engagement; malformed rules
reject the whole scope (fail-closed)." SC-007 case 1 and case 3.

## Why a second question, not a second gate

The host gate asks "is this host in scope", and `Target` deliberately carries only
kind, host and port - path, query and scheme are never part of it. That is right
for a host-level engagement and wrong for an owner who said "this one endpoint":
on a pinned host the host gate allows every path and query, so a request to
`/admin` has stayed inside the letter of the scope and outside what was agreed.

This profile is an additional layer inside the same gate (plan §65). It compares
the five things that make a request an endpoint: scheme, host, effective port,
exact path, exact query.

## Opt-in

`ParseExactScope(nil)` returns a nil scope and no error, and a nil scope allows
everything. An engagement that wrote no rules keeps exactly the behaviour it had.

## Fail-closed on load

One malformed rule returns an error naming the rule number and why, and **no
scope at all** - never a scope missing the rule it could not read, because that
scope is wider than the one the owner wrote. Refused shapes: empty rule, no
scheme, a scheme other than http/https, no host, userinfo, and a fragment (a
fragment never reaches the server, so a rule that carries one is not describing a
request).

## Matching

| Rule | Request | Result |
|---|---|---|
| `https://api.example.com/v1/orders?tenant=acme` | same | allowed |
| the same rule | `.../v1/orderz?tenant=acme` | refused, reason names the path |
| the same rule | `.../v1/orders` (query dropped) | refused, reason names the query |
| `https://api.example.com/v1/health` | `https://api.example.com:443/v1/health` | allowed (same effective port) |

A refusal names the part that differs - scheme, host, port, path or query - so a
validator reading it knows what to change, rather than being told "not allowed".

## Tests

`intercept/exact_scope_test.go`: exact match on all five parts; seven near-miss
cases (one-character path, deeper path, changed query, dropped query, scheme,
port, host) each refused with a reason naming the right part; no rules means no
restriction; and five malformed shapes each rejecting the whole profile with no
partial scope returned.

## Run

`go test ./intercept` green, `go build ./...` and `gofmt -l .` clean.

## What this PR does not do

The layer is not yet asked by `intercept/target_gate.go`, so nothing is refused at
runtime yet: T050b wires `Allows` into the gate after the host decision and adds
the end-to-end refusal case. That is why T050 is not ticked in tasks.md here.

## b - the layer inside the gate

`intercept/target_gate.go` now asks the profile, once, after the URL block rules
and before anything is resolved: a request whose endpoint is off the profile is
refused without a lookup.

The store gains `ExactEndpoints(scope)`: the rules of the engagement, as written
(migration 0029, `scope_exact_endpoints`, one row per rule). A conversation has no
profile yet - the layer is per engagement, as FR-010 says.

| Situation | Outcome |
|---|---|
| no rules stored | the layer is not asked; the gate behaves exactly as before |
| a declared URL is off the profile | `TARGET_OUT_OF_SCOPE`, reason names the part that differs and says the engagement is scoped to endpoints |
| a stored rule is malformed | `TARGET_GATE_UNAVAILABLE`: the profile did not load, so the call is refused rather than run against a wider scope |
| the rules cannot be read at all | `TARGET_GATE_UNAVAILABLE` |

The last two are the fail-closed half of SC-007 case 3 at runtime: a scope that
cannot be loaded is a refusal, never a pass.

Tests (`intercept/exact_scope_gate_test.go`): a URL one character off the profile
is `TARGET_OUT_OF_SCOPE` with the path named; the scoped URL is not refused by
this layer; a gate with no profile does not refuse the same URL; a profile that
does not parse is `TARGET_GATE_UNAVAILABLE`; a profile that cannot be read is too.

`db/scope_exact_endpoints_test.go`: a new task has no profile, rules round-trip in
order, replacing replaces, an empty list removes the profile, and an empty rule is
refused at write time.

T050 is ticked here. SC-007's third case, the mutating-verb opt-in, is T051.
