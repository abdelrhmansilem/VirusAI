---
owner: 022 implementation
created: 2026-12-30
status: green
---

# G-evidence

Gate question (plan §Gates): does a run write 020's export set, and does run.json
say what the run was bounded by?

## The run

A headless run against a profile whose endpoint refuses every connection, on a real
PostgreSQL 16.16, binary built from this branch:

```
$ virusai scan --scope /tmp/scope.yml --profile 1 --budget-tokens 50000 \
    --budget-turns 40 --timeout 60s --run-dir /tmp/scanout6 --pg external
exit 1
```

## The artifacts

```
$ ls /tmp/scanout6
coverage.json
findings.sarif
penetration_test_report.md
run.json
vulnerabilities.csv
vulnerabilities.json
```

`vulnerabilities/` is absent because there were no findings; the six fixed names
are all present. Each file is staged and renamed into place, so a reader never sees
a half-written artifact.

## run.json

```json
{
  "status": "timeout",
  "mode": "standard",
  "targets": ["app.example.com"],
  "model": "stub-model",
  "token_usage": 0,
  "budget_tokens": 50000,
  "budget_turns": 40,
  "finish_reason": "timeout",
  "started_at": "2026-12-30T14:40:19.000000000Z",
  "finished_at": "2026-12-30T14:41:19.000000000Z",
  "version": "dev",
  "generated_at": "2026-12-30T14:41:19Z"
}
```

No `cost_usd` and no `budget_usd`: the engine bounds a run in tokens and turns and
has no price for a profile, so those fields are absent rather than zero. Absent
means not measured; zero would mean free, and that would be a lie a reader cannot
catch.

## Human summary (stderr)

```
The run did not finish inside its timeout; its artifacts cover only what ran.
Incomplete: the run did not finish inside its timeout.
```
