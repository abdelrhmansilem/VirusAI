# Specs

Spec-driven development artifacts live here, one directory per vertical slice:

```
specs/
  constitution.md        ← the principles every spec is judged against
  001-core-protocol/
    spec.md              ← what + why (no tech)
    clarify.md           ← resolved ambiguities
    plan.md              ← technical plan + architecture delta
    tasks.md             ← ordered, testable tasks
    converge.md          ← gap report after implementation
  002-agent-loop/
  ...
```

Decomposition, dependencies and the per-slice workflow: [`docs/10-spec-kit-handoff.md`](../docs/10-spec-kit-handoff.md).

Nothing is implemented before its spec exists and has been clarified. If implementation reveals the spec was wrong,
the spec is edited first — the spec is the contract, the code is an opinion.
