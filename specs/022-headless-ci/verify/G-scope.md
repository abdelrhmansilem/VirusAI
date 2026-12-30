---
owner: 022 implementation
created: 2026-12-30
status: green
---

# G-scope

Gate question (plan §Gates): is a target outside the declared scope refused, and
does an exclusion win over a root that would have covered it?

## Out-of-target matrix (unit)

`go test -count=1 -run 'TestScopePermits|TestOutOfScopeRefused' ./internal/headless`

| host | scope | expected |
|---|---|---|
| `app.example.com` | root `example.com` | allowed |
| `EXAMPLE.com` | root `example.com` | allowed (case-folded) |
| `deep.app.example.com` | root `example.com` | allowed (label boundary) |
| `notexample.com` | root `example.com` | refused |
| `staging.example.com` | root `example.com`, exclude `staging.example.com` | refused |
| `198.51.100.10` | `198.51.100.0/24` | allowed |
| `198.51.100.200` | `198.51.100.0/24`, exclude `198.51.100.128/25` | refused |
| `203.0.113.11` | `203.0.113.10/32` | refused |

All pass.

## Out-of-target target in the file (end to end)

```
$ /tmp/virusai scan --scope /tmp/badscope.yml --profile 1 --budget-tokens 1 --budget-turns 1 --timeout 1m --run-dir /tmp/o2
virusai scan: scope refused (FR-001 (target list)): /tmp/badscope.yml: target "app.other.example" is outside the declared scope: app.other.example is not inside any in-scope root
exit 4
```

The scope file also becomes a company scope, so the engine's own target gate
enforces the same declaration during the run; there is no headless-only notion of
scope to drift from it.
