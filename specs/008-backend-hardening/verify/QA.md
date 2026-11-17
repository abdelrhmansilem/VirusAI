# QA — phase 008 backend hardening (G5 delivery gate)

---
owner: qa
created: 2026-11-18
updated: 2026-11-18
status: final
---

Scope of this gate: SHIP signs the negative result plus the four hardening closures. Phase 008
produced no confirmed findings and no severity; this is not a vulnerability report. Every gate
below was re-read from the phase artifacts; a read-only live probe was taken at this gate.

## Gate summary

verdict: ship

blocking:
  - none

notes:
  - FR-A residual trust boundary is recorded below, not hidden; accepted as pre-existing by the critic.
  - Engagement STATE.json is stale (gate=G2, T-05..T-10 todo, "LIVE INSTANCE DOWN", old PID 25428). It is not a G5 gate input for phase 008 — the system of record is spec/plan/tasks/verify notes — and was left untouched per out-of-scope. Chief to sync separately.
  - The 9 rejected candidates are inherited from the backend review and retained as hardening notes in FR-D; none was re-evaluated or rejected by this G5 gate.

metrics:
  confirmed: 0
  rejected: 0
  replay_failures: 0
  false_positive_rate: N/A (no candidates evaluated in this phase)
  tasks_done: 10/10
  fr_closures: 4
  confirmed_findings: 0
  adversarial_killers_fixed: 2
  residual_risks: 1

## Checklist — 9 / 9 PASS

1. All 10 tasks complete — PASS. tasks.md T-01 through T-10 are all [x]; none dropped or left open.
2. Verify notes with frontmatter — PASS. FR-A.md, FR-B.md, FR-B-decision.md, FR-C.md, FR-D.md each carry owner / created / updated / status; FR-A-critique.md also carries frontmatter (status: final).
3. FR-A SC-001 / SC-002 + adversarial critique — PASS. FR-A.md records the isolated live matrix (A→A 200, B→A 403, A→B 403, B→B 200), the re-scope check while A is still running, and SC-002 both at the unit layer (real addon hooks, sink Addons[0] → gate Addons[1]) and at the target (no X-VirusAI-Task / X-Task-ID / Proxy-Authorization at either target). Markers were built by the production functions (egress.MarkProxyURL, proxyEnv, withWebFetch); no header was hand-injected. FR-A-critique.md re-review verdict is SURVIVED (G3 green): both killers are KILLED-fixed (unconditional sink delete of both aliases before the conditional Set; strip moved above the exempt early-return), and the two new negative tests are non-vacuous — with the buggy source restored they fail with exactly the killer symptoms.
4. FR-B outcome B1 — PASS. FR-B-decision.md names B1 (stop adopted cluster on exit) with the rationale for rejecting B2. FR-B.md records the fresh-stop control (Adopted()==false, listener gone), crash → adopt → normal quit in harness modes attack1/attack2 (Adopted()==true, no orphan on c.port(), including the 18894/18895 port-mismatch case), and the live isolated engine run. Live 8792 was never stopped or written to (PID 25428 before and after).
5. FR-C outcome C1 — PASS. FR-C.md records notifyTransport.Proxy = nil, a hostname-based control/attack diff through local httptest + in-process DNS, refusal at dial time with no body marker and no HTTP 4xx/5xx snippet in the error, and a negative control that reintroduces Proxy = ProxyFromEnvironment and makes the tests fail (then restores byte-identically).
6. FR-D register — PASS. All six §10 notes in FR-D.md carry the exact marker "rejected as finding / retained as hardening note, not a gate". Zero severity, CVSS, score or payout value appears. VAI-DB-03 is explicitly closed in FR-B and excluded from the register; the two VAI-R6-04 occurrences are the two plan §10 notes, not a double-counted finding.
7. No finding / no rating (SC-006) — PASS. A full scan of spec.md, plan.md, tasks.md and all verify notes found only negations ("no severity", "zero rating values", "severity: null"); no work item asserts a confirmed finding. Every task traces to VAI-SRV-01 / VAI-DB-03 / VAI-R6-01 or to a retained hardening note.
8. Live instance and disclosed incident — PASS. Read-only re-probe at this gate: GET /api/health returned {"ok":true}; 127.0.0.1:8790 and :8791 LISTENING on PID 3680; 127.0.0.1:8792 LISTENING on postmaster PID 15248 (with its forked children) on the live data dir — net state unchanged. The FR-A incident (live postmaster killed during an over-broad cleanup, restored with pg_ctl ... start, harness hardened afterwards) is explicitly disclosed in FR-A.md under "Incident disclosure"; it is not hidden.
9. Coverage limits stated — PASS. FR-A.md "Unproven / residual" states that no full multi-agent LLM loop was driven (isolated engine has no LLM provider), so SC-001/SC-002 are proven on the production egress path — real marker-building functions and real HTTP clients through the real proxy — not on an LLM tool loop. The DB-backed re-scope unit test skips without PostgreSQL and the live e2e supplies that cell.

## Coverage limits (recorded, not blockers)

- No full LLM-agent loop was driven; attribution is exercised through the production marker/egress functions and real clients, with the task header set only by traffic/pace.go.
- The DB-backed re-scope test is env-gated (skips without PG); the isolated live e2e covers it.
- FR-C is proven hermetically (unit + in-process DNS); no OS-level DNS override or real metadata target was used, per the stop conditions.

## Residual risk (recorded, not a G5 blocker)

The marker userinfo virusai-pace:<taskID> carried in Proxy-Authorization is itself client-settable: a task that overrides its proxy URL can still claim another task's ID and be admitted against that task's scope. egress/pace.go documents this explicitly as "Best effort, not a security boundary" (lines 16-17). It predates phase 008 and was accepted by the critic's re-review (FR-A-critique.md, "Residual risk"): it is distinct from the two fixed killers, which concerned a header forgeable independently of the marker. Recorded here so it is not a hidden gap.

## Incident note

During FR-A cleanup an over-broad process pattern killed the unrelated live cluster's postmaster; it was restored to its found state (listener on 127.0.0.1:8792) and the harness was hardened to select only its own cluster via pg_ctl -D <own data>\pg. Disclosed in FR-A.md lines 180-191. This G5 gate performed read-only checks only and changed no live resource.
