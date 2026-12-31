# G-auth — 019 hunting methodology

Date: 2026-12-31 | Base: `main` at `f0e0ad6`

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| An API call without a token is refused | `server/auth.go` (`requireAuth`), routes in `server/router.go` | the run below: `GET /api/tasks` without a token → 401 | PASS |
| Setup cannot be run without the setup token | `server/auth.go`, `server/auth_test.go:277` `TestAuthInitRequiresSetupToken` | that test | PASS |
| Auth fails closed when its data source is unavailable | `server/auth_test.go:226` `TestAuthStatusFailsClosedWhenDataSourceUnavailable`, `:252` `TestAuthInitFailsClosedWhenDataSourceUnavailable` | those tests | PASS |
| The auth endpoints are rate-limited | `server/auth_rate_limit_test.go:39`, `:70`, `:92` | those tests (five per minute to init, ten to change-password, limits independent) | PASS |
| Filing a finding needs the `report` capability, not just a session | `agent/tools.go:1489`, `agent/hunting_workflow.go:112` | `TestFinderCannotFile`; see `G-chain.md` | PASS |

```
$ curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8899/api/tasks
401
```

The server for that line was started as recorded in `G-run.md`. No token was sent; the 401 is the refusal, not an empty list.

## Open questions

1. **Role-based capability refusal is verified at unit level only** (`G-chain.md`, question 3): no run drove three different roles through the chain. The auth layer above is verified against a live server; the capability layer is verified against its functions.
