# Feature Specification: Agent Families & Validation Tiers

**Feature Branch**: `024-agent-families-validation-tiers`
**Created**: 2026-11-27
**Status**: Implemented (2026-12-31). 37 of 37 tasks ticked, with the evidence files under `evidence/024-*.md`: family roles and the manifest (`server/role_manifest.go`), the candidate ledger (`db/ledger.go`, `db/ledger_query.go`), the tier machine, the report gate and the replay label.
**Input**: AgntX-Hunter (MIT) agent roster + VirusAI 016/018/019/020 (all planning-only, no code)

## Why this phase exists

VirusAI already declares the invariants this feature needs: "one gate", "one auditor", "finder is not validator" (PLAN-2026-11-19 §4), and 016/018/019/020 specify the squad, runtime, methodology and finding integrity. What none of them specify is:

- Which roles own which vulnerability classes. 016 seeds generic roles (webapp, api, mobile, cloud). A single webapp role that hunts XSS, SQLi, SSRF, IDOR and business logic in one prompt cannot defend its own coverage.
- How a candidate becomes a finding. 020 names a strict report schema and a FP gate, but the validation ladder is implicit. "Replay succeeded" is not impact proof, and a single validator that both replays and approves is a self-validation path.
- How candidates are deduplicated. Recon, the primary hunter and the code auditor can all surface the same root cause; without a shared ledger the squad double-counts and the report inflates.

AgntX-Hunter (MIT) solves the same problem with 9 family specialists, a hunter-lead candidate ledger, and a two-tier independent validator (poc_verified vs replay_stable), with a protected human as the only approver. This phase adapts those patterns to VirusAI's own runtime and data model, without importing AgntX's OpenCode-CLI dependency.

## Scope

In scope:
- A family-specialist role layer on top of 016's role registry: 9 family roles, each owning a closed set of vulnerability classes, each the only role that may create a specialist_validated candidate for those classes.
- A shared candidate ledger (hunter-lead) with dedup keys.
- A validation ladder with explicit tiers: specialist_validated -> poc_verified | replay_stable | not_reproduced | unsupported | inconclusive | blocked | error, then a protected manual_review -> approved / rejected. No tier auto-approves.
- A scheduler-owned dispatch pump with leases and ephemeral fences.
- Execution budgets as project-level settings.
- Exact-endpoint scope rules (scheme + IDNA host + effective port + exact path + exact query) as an optional stricter profile.
- Mutating-verb opt-in with staged execution.
- Misconfiguration hunter as cached-evidence analysis (mode flag, not a new agent).

Out of scope:
- Tool families themselves (014).
- Project data model (015). Budgets reuse 015 settings once it lands; until then engine-global defaults.
- Skill curation (005A). Family roles declare preferred skills; binding is 005A's job.
- Multi-user review, external reviewer assignment, billing (016 already excludes).
- Autonomous scheduling across projects.
- Any change to provider talk (PLAN-2026-11-19 §7).
- Importing AgntX code or its OpenCode-CLI runtime. Concepts only.
- macOS/ARM64, signing, landing page (v0.2.0 scope).

## User Scenarios and Testing

### User Story 1 - Family specialists own their classes (Priority: P1)

Independent Test: register the 9 family roles; call delegate(family-injection); assert child tool manifest includes injection families' tools and that an attempt to create a specialist_validated candidate tagged xss from family-injection is refused and recorded as an attempted violation.

Acceptance Scenarios:
1. Given a family role, When it attempts to create a candidate whose class is not in its set, Then the call is refused, logged with actor + target + outcome, and no candidate row is written.
2. Given two families both able to touch the same host, When the scheduler dispatches, Then at most max_parallel_per_host (default 1) runs concurrently on that host.
3. Given a class with no owning family, When a candidate is created, Then it is created as unowned and cannot reach specialist_validated until an owner is assigned.

### User Story 2 - One ledger, no duplicates (Priority: P1)

Independent Test: submit the same candidate twice from two different actors; assert one candidate row, two submission rows, and a dedup link.

Acceptance Scenarios:
1. Given a candidate with dedup key K already in the ledger, When a second actor submits K, Then no new candidate row is created; a duplicate_submission row references the original.
2. Given a candidate whose root cause differs in one field, When submitted, Then it is a new candidate (no false dedup).
3. Given the ledger, When queried by the manager, Then it returns candidates grouped by root cause with all actors attached.

### User Story 3 - Two-tier validation, no auto-approval (Priority: P1)

Independent Test: create a candidate as agent A; attempt validation as A -> refused; as validator B -> writes a review row; assert no path from any automated tier to approved.

Acceptance Scenarios:
1. Given a candidate owned by agent A, When A calls any transition beyond specialist_validated, Then the transition is refused and recorded as an attempted violation.
2. Given replay_stable, When the recorded signature reproduces, Then the candidate becomes replay_stable but is not marked impact-proven (labeled "repeated signature, not semantic proof").
3. Given poc_verified, When an owner-controlled canary is reached via an independent gateway fetch, Then the candidate becomes poc_verified but still requires manual_review.
4. Given any automated tier, When it completes, Then the finding cannot reach approved without a protected human decision row.

### User Story 4 - Dispatch pump with leases (Priority: P2)

Independent Test: launch a worker, kill it mid-run, assert the task returns to queued and no partial evidence is committed.

Acceptance Scenarios:
1. Given a task, When the scheduler claims it, Then a lease row exists with owner + expiry; no second claim succeeds while the lease is live.
2. Given a worker that exceeds its fence, When it attempts to submit evidence, Then the submission is refused and the task is requeued.
3. Given a worker that finishes, When it submits, Then the lease is released and the task moves to done with its evidence paths.

### User Story 5 - Stricter scope and mutating opt-in (Priority: P2)

Independent Test: scope with restricted_endpoints rejects a request whose path differs by one character; a mutating verb without opt-in returns 403 with the same reason strings as the host gate.

Acceptance Scenarios:
1. Given an engagement with restricted_endpoints, When a request's scheme/host/port/path/query does not exactly match, Then it is refused with host not in task scope (same reason strings).
2. Given no allow_mutating_probes, When a POST is sent through the gateway, Then it is refused before DNS/TLS work.
3. Given a malformed exact-endpoint rule, When the scope loads, Then the whole scope is rejected (fail-closed).

### User Story 6 - Budgets and cached misconfig (Priority: P3)

Independent Test: set a project budget, run a recon batch, assert the batch stops at the configured size/time; run misconfig hunter with no cache -> it refuses to probe and reports no cached evidence.

Acceptance Scenarios:
1. Given recon_batch_size = N, When recon runs, Then at most N targets are processed per batch.
2. Given misconfig mode with empty cache, When invoked, Then no outbound request is made and the result is no cached evidence.

## Functional Requirements

- FR-001 Family role registry: 9 family roles, each with a closed class set, declared in a manifest (machine-readable, versioned).
- FR-002 A family role may create specialist_validated candidates only for classes in its set. Violations refused and recorded.
- FR-003 A class with no owning family is unowned and cannot reach specialist_validated.
- FR-004 Candidate ledger with a stable dedup key; duplicate submissions link to the original.
- FR-005 Validation ladder with tiers specialist_validated, poc_verified, replay_stable, not_reproduced, unsupported, inconclusive, blocked, error, then manual_review -> approved / rejected. No automated tier reaches approved.
- FR-006 replay_stable labeled "repeated HTTP signature, not semantic proof of impact" everywhere.
- FR-007 poc_verified requires an owner-controlled disposable canary reached via an independent gateway fetch, recorded with canary id and evidence path.
- FR-008 Scheduler claims a task before launch (lease row: owner + expiry); dead fence invalidates in-flight work and requeues.
- FR-009 Execution budgets are project-level settings with documented defaults (recon batch 25, strict per-target 15s, batch window 240s, global parallel 2, per-host parallel 1, per-host rate <=1 req/s).
- FR-010 Exact-endpoint scope profile is opt-in per engagement; malformed rules reject the whole scope (fail-closed).
- FR-011 Mutating verbs require allow_mutating_probes + mutating_probe_methods and are always staged.
- FR-012 Misconfiguration hunter mode runs only against cached evidence; with no cache it makes no outbound request and reports no cached evidence.
- FR-013 Reporting runs strictly after approved; reporting role drafts from stored facts only.
- FR-014 Every state change goes through the single audited write path; no direct DB writes by agents or tools.

## Key Entities

- FamilyRole: name, class set, preferred skills, allowed tool families, capabilities (find; validate forbidden for finders).
- Candidate: id, dedup key, owner family, class, target, evidence paths, state (ladder), actor history.
- LedgerSubmission: candidate id, actor, timestamp, dedup outcome.
- Lease: task id, owner, expiry, fence token.
- ScopeProfile: host-level (default) or exact-endpoint (opt-in), mutating opt-in flags.
- Budget: project-level knobs with defaults.
- ReviewRow: actor, tier attempted, evidence paths, kill-condition, verdict, timestamp.

## Success Criteria

- SC-001 All 9 family roles registered and queryable; class sets disjoint except explicitly shared.
- SC-002 A finder cannot validate its own finding on both tool and HTTP paths.
- SC-003 Candidate ledger dedups correctly on a 3-actor test.
- SC-004 Validation ladder has no automated path to approved (state-machine test).
- SC-005 replay_stable never presented as impact proof in any UI/export string.
- SC-006 Dispatch pump lease test passes.
- SC-007 Exact-endpoint + mutating opt-in tests pass (3 cases).
- SC-008 Misconfig mode makes zero outbound requests with empty cache.
- SC-009 Budget knobs project-level and respected by recon.
- SC-010 go build ./... and go test ./... green; tsc --noEmit green; no code written in this phase beyond spec/plan/tasks.

## Assumptions

- 016, 018, 019, 020 are approved planning baselines; this phase extends them.
- 015 lands before budgets are project-level; until then engine-global defaults.
- 014 lands before family roles can be assigned tools; until then roles declare tool-family names only.
- 020 lands before replay_stable labeling is enforced in exports.
- AgntX concepts adapted, not imported; borrowed text recorded in THIRD_PARTY_NOTICE.md.

## Dependencies

016, 018, 019, 020, 014, 015, 017, 005A.

## Decisions (owner, 2026-12-30)

T003 and O-01/O-02/O-03 are closed by these answers. Each one carries the reason, because the
reason is what a later task has to stay inside.

1. **Discovery layer and specialist layer are different things.** The five generic finders from
   016 (recon, webapp, api, mobile, cloud) stay as the broad discovery layer. The nine families
   are the specialist layer. A tier is bound to the role class that can assert it: a generic
   finder never reaches specialist_validated, and only a family specialist holding a validated
   PoC does. `family-infra` does not subsume an enterprise offsec role: no such role exists in
   this repository, so the earlier wording that implied one was wrong and is corrected here
   rather than satisfied by inventing a role to match it.
2. **Owner-enrolled canary only.** VirusAI never generates a canary and plants it in someone
   else's application. Writing an artifact into a system we do not own is a write outside our
   authority, and it is the move that turns a scanner into an intruder. Fail closed: with no
   enrolled canary there is no poc_verified, and the finding records that in its own field
   instead of being silently capped at a lower tier.
3. **replay_stable and poc_verified are incomparable.** A candidate keeps the strongest tier it
   has reached. replay_stable never overwrites poc_verified. They are two different claims of
   proof, and the weaker one does not erase the stronger.
4. **Per-host parallelism is configurable per project, default 1.** The default is the safe
   value, not the fast one: concurrency here is a politeness control against infrastructure we
   do not own, so raising it is an explicit operator act, recorded with the run.
5. **Exact-endpoint scope is opt-in and fail-closed** for new engagements, as specified. This
   confirms the decision already recorded in plan.md section 1.
6. **Attribution (O-03).** The family and class taxonomy is taken from AgntX-Hunter (MIT). The
   project, the licence and what was taken are recorded in `THIRD_PARTY_NOTICE.md`, and the
   source URL stays in the manifest.

## Constitution compliance

This phase does not violate any of the four invariants in PLAN-2026-11-19 §4:
- One root: budgets and scope reuse the existing resolvers; no new path logic.
- One gate: exact-endpoint profile is an additional layer inside intercept/target_gate.go, not a second gate.
- One auditor: lease/evidence submissions go through the audited write path.
- Finder is not validator: enforced on both tool and HTTP paths, re-verified by SC-002.
