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
