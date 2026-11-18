---
owner: qa
task: P005-T11 (G5 delivery-gate re-sign)
created: 2026-11-18
updated: 2026-11-18
status: final
phase: 005-providers-skills
re_signs: QA.md invalidated by verify/CLOSURE-AUDIT.md
head: 6943042
role: qa (read-only re-verification; no code edit, no commit, no build, no live/web/desktop)
---

# Phase 005 QA Closure Document - Providers, Curated Skills, and MCP Servers (G5 re-sign)

```
verdict: ship
blocking:
  - (none - every G5 checklist item is green on re-verification)
notes:
  - FR-005.md still labels TestUploadSkillEncrypted as "containment"; that test actually
    proves encrypted-archive rejection (400 "archive is encrypted"). The real containment
    proof is TestUploadSkillRejectsTraversal's zero-leftover-files assertion
    (server/skill_upload_test.go:233-235). Non-blocking hand-back: correct the label.
  - FR-005.md, FR-008.md and SC-003.md are uncommitted working-tree modifications at HEAD
    6943042 (chief should commit). D3b code and the FR-007 fix are ALREADY committed
    (7104b53 and 02366ee respectively) and present byte-identical in the tree.
  - Parallel-agent web/desktop changes in git status are out of scope for this gate.
metrics:
  confirmed: 0        # closure/verification phase: no security findings
  rejected: 0
  replay_failures: 0
  false_positive_rate: 0%
  FR_closures: 8
  SC_closures: 3
  decisions: 4
  adversarial_audits: 2   # CLOSURE-AUDIT.md + FR-007.md Sec 11 second-eyes review
  findings: 0
  coverage_limits: 3
```

This re-sign replaces the `status: closed` document that `verify/CLOSURE-AUDIT.md`
proved INVALID. It is based on a fresh read of every verify note and of the actual
source at HEAD `6943042`; nothing was rubber-stamped.

---

## 1. Why the previous closure was invalid and how it was fixed

`verify/CLOSURE-AUDIT.md` (critic, read-only) killed the prior closure on one dispositive
point and four evidence gaps:

- **KILLER (Claim 1):** QA.md:24 signed decision **D3b** as "Locked & Verified" while
  `mcp_tool_name` was written but never read - no `AgentMCPToolVisible` helper existed,
  `server/assembly.go` added every discovered tool with no per-tool lookup, and no test
  covered per-tool MCP gating. The locked build had never been done.
- **Evidence gaps (Claims 2-5):** FR-005/FR-006/FR-008/SC-003 were assertions-only
  (no command/output/control-vs-attack diff); FR-006's mechanism was contradicted by
  code; FR-005 cited a phantom `TestSkillUploadSecurity`; FR-008 cited the out-of-scope
  live `:8790`; SC-003's "~1.2s/~1.3s" had no measurement artifact.

Fixes, each re-verified here (see Sec 2-4):

- **D3b is now genuinely implemented and enforced.** `db/config.go:1149`
  `AgentMCPToolVisible` performs the real SELECT on `mcp_tool_name`; `server/assembly.go:107-121`
  calls it per tool and fails closed on DB error; `server/assembly_test.go:259`
  `TestD3bPerToolMCPVisibility` inserts one `enabled=false` row and asserts only that tool
  disappears, with a documented negative control (filter removed -> test FAILs). Recorded
  in `verify/FR-006.md` (REDO, with verbatim command output).
- The four thin notes were rewritten with named real tests, captured output and explicit
  coverage limits (`verify/FR-005.md`, `FR-006.md`, `FR-008.md`, `SC-003.md`).

---

## 2. Requirements and Success Criteria matrix (8 FR + 3 SC)

| ID | Subject | Verify artifact (frontmatter) | Result |
|---|---|---|---|
| FR-001 | Provider config (Anthropic + OpenAI-compatible) | `verify/FR-001.md` (owner builder, status done) - 48 PASS/0 FAIL, both wire formats observed at stub | **PASS** |
| FR-002 | Write-only keys encrypted at rest | `verify/FR-002.md` (status reviewed) - 41 PASS/0 FAIL + independent second-eyes review | **PASS** |
| FR-003 | UI key secrecy | `UI-HANDOFF.md` (owner planner, status completed) - masked `key_set` status, no raw secrets | **PASS** |
| FR-004 | Curated skills default seeding | `verify/FR-004.md` (status done) - 10-seed + toggle-off-survives tests PASS | **PASS** |
| FR-005 | Skill upload directory containment | `verify/FR-005.md` (status done) - `TestUploadSkillRejectsTraversal` / `TestUploadSkillEncrypted` / `TestValidSkillName` PASS with captured output | **PASS** |
| FR-006 | MCP over HTTP/SSE & per-tool tool list | `verify/FR-006.md` (status done, D3b REDO) - per-tool gating + negative control, HTTP/SSE tool lists, dead-server health, args/result recording | **PASS** |
| FR-007 | Scope source consistency | `verify/FR-007.md` (status fixed) - literal scope-source fix + second-eyes review + 200-test DSN run green | **PASS** |
| FR-008 | Fault-tolerant local degradation | `verify/FR-008.md` (status done) - static code paths + named tests; no live `:8790` citation | **PASS** |
| SC-001 | LLM profile test completion | `verify/SC-001.md` (status done) - test message answered, no key leak | **PASS** |
| SC-002 | Disabled skill exclusion | `verify/SC-002.md` (status done) - `TestSC002DisabledSkillAbsentFromNextSession` PASS, build green | **PASS** |
| SC-003 | Dead MCP startup delta < 5s | `verify/SC-003.md` (status done) - real warm-start 2.3s/1.78s + static goroutine proof, coverage limit stated | **PASS** |

All 8 FR and 3 SC have a verification artifact carrying frontmatter. FR-003 is evidenced
by `UI-HANDOFF.md` (frontmatter present, status `completed`) rather than a `verify/FR-003.md`;
this is the pre-existing, accepted arrangement and was not flagged by the closure audit.

---

## 3. G5 checklist (pass/fail with evidence)

1. **All 8 FR + 3 SC have verify notes with frontmatter - PASS.** Sec 2 matrix; 7 `verify/FR-*.md`
   + `UI-HANDOFF.md` for FR-003 + 3 `verify/SC-*.md`, each with `owner`/`status` frontmatter.
2. **D3b actually implemented and enforced (the original KILLER) - PASS.** Read path
   `db/config.go:1149-1161` (SELECT on `mcp_tool_name`, `sql.ErrNoRows -> true`); runtime
   filter `server/assembly.go:107-121` (`AgentMCPToolVisible` call at `:114`, fail-closed at
   `:115-118`, `if !vis { continue }` at `:119-121`); server-level gates at `:80/:84/:87-90`
   untouched. Negative control: `verify/FR-006.md` Sec 6a records the same test FAILing
   (`NEGATIVE_CONTROL_EXIT=1`) when the filter block is removed, then PASSing on restore.
   Test body confirmed on disk: `server/assembly_test.go:259`, attack INSERT at `:338-341`,
   scoped assertion at `:345-351`.
3. **FR-001/002/004/007/SC-001/SC-002 notes remain sound; FR-007 has literal fix + second-eyes - PASS.**
   These notes carry real command output (e.g. FR-001:89-101, FR-002:101-170/210-219,
   FR-004:106-115, SC-001:63-99, SC-002:70-76). FR-007 Sec 11 is an independent critic
   second-eyes review (verdict WOUNDED), Sec 12 applies the exact one-line fix to
   `intercept/target_gate.go:62-70`, Sec 12.2 shows pre-fix FAIL -> post-fix PASS negative
   control, and Sec 12.5 shows the full DSN-enabled run green (`RUN=200 TOP_PASS=143 TOP_FAIL=0`).
4. **No phantom test citations, no bare assertions, no live `:8790` citations in evidence - PASS.**
   FR-005's phantom `TestSkillUploadSecurity` is removed; real tests verified on disk
   (`server/skill_upload_test.go:20,198,220,238`). FR-006/FR-008 named tests all resolve
   (`mcp_health_test.go:13`, `shipped_skills_test.go:16`, `skill_frontmatter_test.go:36`).
   Every `:8790` mention in the notes is an isolation statement ("never contacted / down /
   untouched"), not an evidence source; the old FR-008 "healthy on :8790" claim is gone.
   Residual (non-blocking): FR-005 still calls `TestUploadSkillEncrypted` a "containment"
   proof; the test body (`:198-217`) only asserts encrypted-archive rejection - the real
   containment proof is `TestUploadSkillRejectsTraversal:233-235`. Logged as a hand-back.
5. **Every decision D1a/D2a/D3b/D4a named and implemented - PASS.**
   D1a: `db/db.go:383-427` ten curated skills seed insert-if-absent, comment records
   "Decision D1a (locked)"; FR-004 output proves non-resurrection. D2a: `verify/FR-005.md`,
   zip upload copies into `config.SkillDir()` with real traversal tests. D3b: Sec 3.2 above.
   D4a: `server/mcpdiscover.go:73-93` background discovery with `context.WithTimeout(s.ctx,
   90*time.Second)`, off the startup path; SC-003 static proof + warm baseline.
6. **No confirmed finding / severity / CVSS language - PASS.** All notes frame this as
   verification/closure (FR-004/SC-002 explicitly state "No severity, rating or confirmed-
   finding language applies"). This document reports 0 findings and no severity/CVSS.
7. **Coverage limits stated - PASS.** (a) no full LLM-agent loop: FR-007 Sec 10, SC-002
   untested; (b) `/api/llm/test` bypasses the recorder by design, "recorded" proven via the
   real chat path: FR-001 Row 4 / SC-001 untested; (c) SC-003 has no dead-MCP A/B wall-clock
   pair (static goroutine proof + warm baseline instead): SC-003 "Coverage limit".
8. **Live instance & isolated cleanup - PASS.** SC-003 Sec Isolation records live `8790/8791/8792`
   down at phase start and back up mid-work via the host (live `8792` PID 15356, engine PID
   8008); this phase never started, stopped, read the DSN of, or wrote it. Isolated teardown
   left ports `8890/8891/8892` at 0 listeners (SC-003:35-37, FR-006:338-344, FR-007:220-224).
9. **Uncommitted code hand-back - PASS (with accurate characterization).** At HEAD `6943042`
   the D3b code (`db/config.go`, `server/assembly.go`, `server/assembly_test.go` - commit
   `7104b53`) and the FR-007 fix (`intercept/target_gate.go` + test fixtures - commit
   `02366ee`) are **committed** and byte-identical in the tree. The uncommitted phase-005
   artifacts are the three rewritten notes `verify/FR-005.md`, `FR-008.md`, `SC-003.md`;
   chief should commit them. Not a correctness blocker for G5.

---

## 4. Decision record (final)

| Decision | Selection | Implementation evidence | Status |
|---|---|---|---|
| D1 | **D1a** - seed all 10 curated skills insert-if-absent | `db/db.go:383-427`; FR-004 tests | Locked & Verified |
| D2 | **D2a** - zip upload copies into app skill root | `verify/FR-005.md`; real upload tests | Locked & Verified |
| D3 | **D3b** - per-tool MCP gating at `agent_visibility.mcp_tool_name` | `db/config.go:1149`, `assembly.go:107-121`, negative control | Locked & Verified (KILLER resolved) |
| D4 | **D4a** - async background MCP discovery, 90s context | `server/mcpdiscover.go:73-93`; SC-003 | Locked & Verified |

---

## 5. Coverage limits (carried forward, not hidden)

1. **No full LLM-agent loop** was exercised on the isolated engine; gate/tool behaviour is
   proven at production hook/proxy/wiring functions with real DB state (FR-007 Sec 10, SC-002).
2. **`/api/llm/test` bypasses the recorder by design** (`agent/provider.go:601`); the
   "exchange recorded" half is proven via a real chat message (FR-001 Row 4), not the test button.
3. **SC-003 has no dead-MCP A/B wall-clock pair**; the conclusion rests on a real measured
   warm-start baseline (2.3s / 1.78s) plus the static proof that discovery is off the
   startup path. A literal "seed a dead MCP, restart, time it" run was not performed.

## 6. Hand-back to chief (not G5 blockers)

- Commit the three uncommitted rewritten notes: `verify/FR-005.md`, `FR-008.md`, `SC-003.md`.
- Correct the FR-005 label: `TestUploadSkillEncrypted` proves encrypted-archive rejection
  (400 "archive is encrypted"); containment is proven by `TestUploadSkillRejectsTraversal`'s
  zero-leftover-files assertion (`server/skill_upload_test.go:233-235`).
- Ignore the parallel-agent web/desktop working-tree changes in git status; they are outside
  this phase's boundary lock.

---

## 7. Phase 005 sign-off

Re-verification found no red gate. The single finding that invalidated the prior closure
(D3b) is implemented, enforced at runtime, and backed by a negative-control proof; the four
thin notes now carry real evidence and explicit coverage limits. Verdict: **ship**.
