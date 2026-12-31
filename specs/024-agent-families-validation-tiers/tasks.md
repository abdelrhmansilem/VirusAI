# Tasks: Agent Families & Validation Tiers

**Spec**: spec.md | **Plan**: plan.md
**Rule**: a task is done only when its acceptance check ran and the result is linked. `[P]` means parallel.

## M0 - Baseline (depends on 016/018/019/020/014/015/017/005A being at least spec-complete)

- [x] T001 Record baseline gates against HEAD and confirm all prerequisite phases are spec-complete. Acceptance: checklist entry with command output paths. Done: evidence/024-T001-baseline.md, gates table in checklist.md.
- [x] T002 Reconcile 016 role registry with the 9 family roles (additive, no renumber). Acceptance: role manifest diff shows 9 new roles, 0 removed. Done: evidence/024-T002-family-roles.md.
- [x] T003 Owner decides the 5 open questions in spec.md §Open questions. Acceptance: decisions recorded in plan.md §1. Done 2026-12-30: spec.md section "Decisions", six rows in plan.md section 1, each with its reason.

## M1 - Family specialists (P1)

- [x] T010 [P] Write the family manifest (machine-readable, versioned) with 9 families + class sets. Files: agent/families/manifest.json (new). Acceptance: schema validates; class sets disjoint except documented shared. Done: evidence/024-T010-family-manifest.md.
- [x] T011 [P] Add family role prompts (one per family) declaring class ownership + preferred skills. Files: agent/promptcatalog.go (additive) + skills binding stubs. Acceptance: prompt renders with role name and class set. Done: evidence/024-T011-family-prompts.md.
- [x] T012 Enforce class ownership at candidate creation: refuse + record on mismatch. Files: server/findings (new/extended), db migration. Acceptance: unit test for allowed + denied + recorded violation. Done: evidence/024-T012-class-ownership.md. The check lives in agent/family_ownership.go because add_finding is the only candidate-creation path; no migration was needed, hunting_violations already records the refusal.
- [x] T014 [P] Family roster view in web UI. Files: web/src/app (new route). Acceptance: lists 9 families with class counts. Done: evidence/024-T014-family-roster.md. Needs a data path, so GET /api/families was added with it.

## M2 - Candidate ledger + dedup (P1)

- [x] T020 DB migration: candidates, ledger_submissions, dedup key index. Acceptance: migration applies on clean + existing DB. Done: evidence/024-T020-ledger-schema.md, migration 0019.
- [x] T021 Ledger submit endpoint with dedup logic. Acceptance: 3-actor test (one row, three submissions). Done: evidence/024-T021-ledger-submit.md. Split into the store and the endpoint; the dedup key is hashed and normalised, and owner_role is derived from the manifest rather than accepted from the caller.
- [x] T022 [P] Ledger query endpoint grouped by root cause. Acceptance: response shape documented. Done: evidence/024-T022-ledger-query.md, shape written next to the handler and asserted by a test.
- [x] T023 [P] Web ledger view. Acceptance: screenshot evidence. Done: evidence/024-T023-ledger-view.md, screenshot against the mock stub, stated as such.

## M3 - Validation ladder (P1)

- [ ] T013 [P] Mark unowned classes as unowned (cannot reach specialist_validated). Acceptance: state-machine test.
      Moved here from M1 on 2026-12-30: the refusal it tests is a transition into
      specialist_validated, and that tier does not exist until T030 adds it. Writing the
      rule and the state it constrains together keeps one PR from adding a column the
      next PR would have to justify.
- [x] T030 State machine extension: ladder tiers + actor check (finder != validator). Acceptance: SC-002 test. Done: evidence/024-T030-tier-machine.md, split a/b/c/d. The tier is its own column, and the guard that matters is that nothing but the operator endpoint calls DecideTier; a source scan of the single tier writer backs it up.
- [x] T031 Review rows: critic + validator verdicts with evidence paths + kill-condition. Acceptance: row written on each review. Done: evidence/024-T031-review-rows.md. The row carries the tier the review asserts, written in the same transaction as the tier event.
- [x] T032 [P] poc_verified path: owner-enrolled canary + independent gateway fetch. Acceptance: canary id + evidence path recorded. Done: evidence/024-T032-canary.md, split a/b. No enrolled canary means no poc_verified, and the finding records why in `poc_blocked_reason` instead of being capped.
- [x] T033 [P] replay_stable path: exact replay + control baseline. Acceptance: tier labeled "repeated signature, not semantic proof" in UI/export. Done: evidence/024-T033-replay-stable.md (a: the label and the exports, b: the path, c: the screen). The label is decided once in `db.TierLabel`; the path refuses the tier without both the exact replay and a control baseline, naming whichever is missing.
- [x] T034 [P] not_reproduced / unsupported / inconclusive / blocked / error paths. Acceptance: each reachable + honestly labeled. Done: evidence/024-T034-negative-paths.md. Each tier keeps its own label and its own evidence requirement, a negative review leaves the lifecycle where it is, and the five are reachable from no tier as well as from specialist_validated.
- [x] T035 manual_review gate: no automated path to approved (state-machine test). Acceptance: SC-004. Done: evidence/024-T035-report-gate.md. The decision walk is exhaustive over tiers, roles and actor shapes; reporting now requires the latest validation review to be the one carrying a positive tier.
- [x] T036 Reporting role: post-approval only, drafts from stored facts. Acceptance: cannot run before approved. Done: evidence/024-T036-reporting-role.md. The guard is on the caller's role (report without validate) and sits immediately before the report write, so a validated finding is refused by the state it is actually in; the reporter seed role reaches no network tool, which is the stored-facts half.

## M4 - Dispatch pump + leases (P2)

- [x] T040 Scheduler claim + lease row (owner + expiry). Acceptance: SC-006 (claim). Done: evidence/024-T040-lease-claim.md. The claim is one statement (`INSERT ... ON CONFLICT DO UPDATE`), so the check and the write cannot be split by another instance; one row per task, fence + 1 on every claim, and a release from a stale fence is refused.
- [x] T041 Ephemeral fence + fence-death requeue. Acceptance: SC-006 (requeue). Done: evidence/024-T041-fence-death.md and evidence/024-T041b-intent-fence-gate.md. The fence is the intent claim token the worker renews every 15s; a dead one refuses the tool call before it runs and puts the intent back in the pool, unless another worker already holds it.
- [x] T042 [P] Per-host parallelism enforcement (default 1). Acceptance: concurrency test. Done: evidence/024-T042-parallelism.md. Enforced on the request, not the connection (keep-alive makes a dial hook useless): a round-tripper takes a per-host slot (1) and a global slot (2) from one shared limiter, and the browser pane uses the same counter.
- [x] T043 [P] Budget knobs enforcement (batch size, strict time, batch window). Acceptance: SC-009. Done: evidence/024-T043-batch-budgets.md. A batch is one run's work, counted from the targets it actually reached at the transport; 25 targets, 15s deadline per target, 240s window that stops new work and cancels the run. The two stops are different, named reasons.
- [x] T044 [P] Per-host rate pacer (<= 1 req/s). Acceptance: measured start-to-start spacing. Done: evidence/024-T044-host-rate-pacer.md. The pacer reserves the next start per host under a lock, so a fast target does not set the rate; the wait is ctx-aware and different hosts do not wait for each other.

## M5 - Scope profiles + mutating (P2)

- [x] T050 Exact-endpoint scope profile (opt-in, fail-closed, malformed rejects whole scope). Acceptance: SC-007 (3 cases). Done: evidence/024-T050-exact-endpoint-scope.md. The profile compares scheme, host, effective port, exact path and exact query as a layer inside the target gate; no rules means no restriction, and a rule that does not parse refuses the call instead of being dropped. SC-007's mutating case is T051.
- [x] T051 [P] Mutating-verb opt-in + staged execution. Acceptance: POST without opt-in -> 403 before DNS/TLS. Done: evidence/024-T051-mutating-optin.md and evidence/024-T051b-staged-execution.md. The opt-in is a flag plus the methods it covers (a flag with no methods allows nothing); an opted-in mutating request is staged, not sent, and only an operator CLI releases it, once.
- [x] T052 [P] Misconfig hunter cached-evidence mode. Acceptance: SC-008 (zero outbound). Done: evidence/024-T052-misconfig-cached.md. A mode on the engagement, not a new agent: the gate refuses every declared target before DNS/TLS, so no path reaches out, and the refusal says whether the cache is empty ("no cached evidence") or how much it holds.

## M6 - Budgets + project settings (P3)

- [x] T060 Project-level budget settings (or engine-global until 015). Acceptance: settings persist + apply. Done: evidence/024-T060-budget-settings.md. Engine-global until 015: one settings row holds FR-009's five numbers, missing values read as the defaults, nonsense is refused at write, and applying them replaces the shared parallel limiter and the recon batch the engine builds.
- [ ] T061 [P] Web UI for budgets + scope profile editor. Acceptance: screenshot evidence.

## M7 - Gates

- [ ] T070 G-build: go build ./... + go test ./... + tsc --noEmit. Acceptance: all green.
- [ ] T071 G-run: isolated instance 8890/8891/8892 smoke. Acceptance: health 200.
- [x] T072 G-scope: 4-case matrix + exact-endpoint + mutating. Acceptance: all green.
- [ ] T073 G-evidence: evidence files for T010-T061 committed.
- [ ] T074 G-ship: critic + validator review, qa sign-off, scribe knowledge update.

## Owner actions (not agent tasks)

- [x] O-01 Decide the 5 open questions. Done 2026-12-30.
- [x] O-02 Confirm whether to adopt AgntX canary model or VirusAI-generated ephemeral canary. Done 2026-12-30: owner-enrolled only, never a VirusAI-generated canary.
- [x] O-03 Approve adding THIRD_PARTY_NOTICE entry for AgntX concepts. Approved 2026-12-30; the entry lands with T010.
