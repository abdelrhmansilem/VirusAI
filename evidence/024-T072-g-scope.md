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
| `POST` with a `POST` opt-in, endpoint off the profile | `TARGET_MUTATING_STAGED`: recorded, not sent; released, the same request is then refused `TARGET_OUT_OF_SCOPE` by the endpoint layer |

That last row is the order the gate runs in, written down rather than assumed:
staging happens before the endpoint layer, so an off-profile mutating request is
staged instead of refused. Nothing leaves the process, and a release does not
bypass the profile - the released request hits the endpoint layer and is refused
there, which the test asserts.

## Verification

`go test ./intercept/` green (9.1s), `go build ./...` clean, `gofmt -l .` clean. No
database was involved in this gate: the scope layers are pure and the store is the
test's fake, so `VIRUSAI_PG_DSN` does not apply here - the pg-backed gate path is
covered by `intercept/target_gate_pg_test.go` and by T070's full run.
