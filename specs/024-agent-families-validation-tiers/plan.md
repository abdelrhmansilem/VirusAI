# Implementation Plan: Agent Families & Validation Tiers

**Created**: 2026-11-27 | **Status**: approved - implementation started 2026-12-30 (T001, T002) | **Owner**: chief
**Spec**: spec.md | **Depends on**: 016, 018, 019, 020, 014, 015, 017, 005A

## 1. What was decided

| Question | Decision |
|---|---|
| Family specialists vs one agent | 9 family roles, each owns a closed class set; only they may create specialist_validated candidates |
| Candidate dedup | Shared ledger with stable dedup key; duplicates link, not duplicate |
| Validation ladder | specialist_validated -> poc_verified | replay_stable | not_reproduced | unsupported | inconclusive | blocked | error -> manual_review -> approved/rejected |
| Auto-approval | None. No automated tier reaches approved |
| Dispatch | Scheduler claims task before launch; lease + ephemeral fence; dead fence requeues |
| Scope | Exact-endpoint profile is opt-in, fail-closed; mutating verbs opt-in + staged |
| Misconfig | Cached-evidence only; never probes |
| Budgets | Project-level settings with AgntX defaults until 015 lands (engine-global then) |
| Discovery vs specialist layer | 016's five generic finders stay the discovery layer; the nine families are the specialist layer; a tier is bound to the role class that can assert it, so a generic finder never reaches specialist_validated |
| Canary model (O-02) | Owner-enrolled canary only. Never a VirusAI-generated canary in someone else's application: planting an artifact in a system we do not own is a write outside our authority. No enrolled canary, no poc_verified, and the finding records why in its own field instead of being silently capped |
| replay_stable vs poc_verified | Incomparable. A candidate keeps the strongest tier it reached; replay_stable never overwrites poc_verified |
| Per-host parallelism | Configurable per project, default 1. The default is the safe value: concurrency is a politeness control against infrastructure we do not own, so raising it is an explicit operator act recorded with the run |
| Exact-endpoint scope | Opt-in, fail-closed, malformed rules reject the whole scope (confirmed 2026-12-30) |
| Attribution (O-03) | Family and class taxonomy from AgntX-Hunter (MIT); project, licence and what was taken recorded in THIRD_PARTY_NOTICE.md, source URL kept in the manifest |

## 2. Phase order

```
016 role registry (prereq)
        |
        v
014 tool families (prereq)
        |
        v
024 S1 family manifest + class ownership
        |
        v
024 S2 candidate ledger + dedup
        |
        v
024 S3 validation ladder + review rows
        |
        v
024 S4 dispatch pump + leases
        |
        v
024 S5 scope profiles + mutating opt-in
        |
        v
024 S6 budgets + cached misconfig
```

## 3. Repository impact

| Area | Impact |
|---|---|
| db/ | migration: roles, candidates, ledger_submissions, leases, review_rows, scope_profiles, budgets |
| server/ | family registry loader, ledger, validation transitions, dispatch pump, scope gate extensions, budget enforcement |
| agent/ | role manifests, family prompts, delegation contract reuse from 016 |
| web/ | family roster view, ledger view, validation tier labels, budget settings, scope profile editor |
| skills/ | preferred-skill declarations per family (binding deferred to 005A) |

## 4. Invariants (re-verified)

1. One root - budgets/scope reuse existing resolvers.
2. One gate - exact-endpoint profile is an additional layer inside intercept/target_gate.go.
3. One auditor - lease/evidence submissions through audited write path.
4. Finder is not validator - enforced on tool + HTTP paths (SC-002).

## 5. Gates

G-build, G-run, G-auth, G-scope, G-evidence, G-ship (same as 016/018).

## 6. Definition of done

- All 9 families registered; class sets disjoint (except documented shared).
- Finder cannot validate own finding (tool + HTTP).
- Ledger dedups on 3-actor test.
- No automated path to approved (state-machine test).
- replay_stable never presented as impact proof.
- Dispatch pump lease test passes.
- Exact-endpoint + mutating opt-in tests pass.
- Misconfig mode makes zero outbound requests with empty cache.
- Budgets project-level and respected by recon.
- go build ./..., go test ./..., tsc --noEmit green.
- No code written in this phase beyond spec/plan/tasks until owner says so.
