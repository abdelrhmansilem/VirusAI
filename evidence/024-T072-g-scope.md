# 024 T072 - G-scope

Acceptance: the 4-case scope matrix, plus exact-endpoint and mutating, all green.

Each layer already had its own test (T050b for the exact-endpoint profile, T051 and
T051b for the mutating opt-in). This gate is about them being true *at once*: one
gate, one call, the states an engagement actually sees.

`intercept/scope_matrix_test.go`:

| Case | Request | Result |
|---|---|---|
| no profile | `GET https://api.example.com/v1/orderz` | passes: the host gate decides, nothing else changes |
| profile, exact match | `GET .../v1/orders?id=7` | passes |
| profile, path differs by one character | `GET .../v1/orderz?id=7` | `TARGET_OUT_OF_SCOPE`: `path "/v1/orderz" is not the scoped "/v1/orders"` |
| profile, query differs | `GET .../v1/orders?id=8` | `TARGET_OUT_OF_SCOPE`: `query "id=8" is not the scoped "id=7"` |
| profile, scheme differs | `GET http://...` | `TARGET_OUT_OF_SCOPE`: `scheme "http" is not the scoped "https"` |
| profile, port differs | `GET https://...:8443/...` | `TARGET_OUT_OF_SCOPE`: `port 8443 is not the scoped 443` |
| profile does not load | the endpoint that *does* parse | `TARGET_GATE_UNAVAILABLE`: `the exact-endpoint scope did not load: ... scheme must be http or https` |

The last row is the fail-closed rule: one malformed rule rejects the whole scope, so
the rule that parses does not quietly become the scope.

Mutating, same gate:

| Case | Result |
|---|---|
| `POST` on a scoped endpoint, no opt-in | `TARGET_MUTATING_NOT_ALLOWED`, naming `POST` and `allow_mutating_probes` |
| `POST` with an opt-in that covers only `PATCH` | `TARGET_MUTATING_NOT_ALLOWED`: `allowed only PATCH` |
| `POST` with a `POST` opt-in, endpoint off the profile | `TARGET_OUT_OF_SCOPE`: refused by the endpoint layer, **not staged** |
| `POST` with a `POST` opt-in, endpoint on the profile | `TARGET_MUTATING_STAGED`: recorded, not sent |

## The order of the layers

The matrix exists to pin the order, so it is written down here:

```
scope -> exact-endpoint profile -> mutating opt-in / staging -> block rules -> pins -> resolution
```

The cheapest, earliest refusal wins. A mutating request to an endpoint off the
profile is refused as a scope refusal and never staged: a staged probe that could
never be released is wasted work, and worse, it tells an operator "a request is
waiting for your decision" about a request that can never pass - which teaches
them to ignore the staged list. The same verb on the profile *is* staged, so the
two answers stay different and each carries its own reason.

This order is a correction: before it, staging ran ahead of the endpoint layer and
an off-profile `POST` was staged.

## Verification

`go test ./intercept/` green (9.1s), `go build ./...` clean, `gofmt -l .` clean. No
database was involved in this gate: the scope layers are pure and the store is the
test's fake, so `VIRUSAI_PG_DSN` does not apply here - the pg-backed gate path is
covered by `intercept/target_gate_pg_test.go` and by T070's full run.
