# 06 — Roadmap

Effort is expressed in **engineering weeks (EW)** — units of work, not calendar dates. How they map onto real
months is your call; this document only sequences the work and defines what "done" means at each step.

Total scope: **≈ 42–52 EW**. At a realistic solo pace that is a 2-year project, which is why every phase below
ends in something usable rather than in a component.

## Sequencing principle

Ship a daily driver by the end of P1 (≈ week 6), then make it *trustworthy* (P2), then make it *compound*
(P3–P5), then make it *smart* (P6), then make it *yours* (P7), then make it *autonomous* (P8), then make it
*pretty everywhere* (P9). Anything that delays the P1 daily driver is a scheduling error.

UI comes late on purpose: a beautiful shell around a loop that loses your work is a demo, not a tool.

---

## P0 — Ground truth · 2 EW

**Goal:** remove the four assumptions that could invalidate the whole architecture, and set the rules of the repo.

Deliverables
- Monorepo skeleton, CI (typecheck + lint + tests), licence register, ADR log, `CONTRIBUTING`, `SECURITY.md`.
- `virus doctor` — prints hardware, providers, model capability probe results, disk, sandbox availability.
- Gateway spike: three wire protocols (OpenAI chat, OpenAI responses, Anthropic) + a YAML provider recipe,
  and a real tool call against three providers you already have.
- Eval harness skeleton: `S0 smoke`, `S1 tools` (promptfoo), `S6 redteam` fixtures (empty but wired).
- Project constitution for Spec Kit (`specs/constitution.md`).

**Kill tests (do these first; if any fails, the architecture changes before code exists):**

| Test | Question | Fail → action |
|---|---|---|
| K1 | Does a Node daemon + Ink TUI start in < 1.5 s and idle < 200 MB on this laptop? | if no → daemon in Rust from day one |
| K2 | Does tool-calling hold on the providers you actually use (including the free tiers)? | if no → the gateway needs prompt-based tool emulation as a first-class path |
| K3 | Does rootless Podman in WSL2 start a container in < 2 s with a bind mount that isn't painfully slow? | if no → tier-2 sandbox becomes tier-1 (microsandbox) |
| K4 | Is first-token latency from hosted providers acceptable at your network conditions? | if no → local-first cache + stream-everything design |

Exit criteria: all four answered with numbers, `virus doctor` green, `S1` runs a scripted tool trajectory.

## P1 — The spine · 5 EW *(this is the milestone that decides the project)*

**Goal:** replace your current agent for a normal working day.

Deliverables
- `virusd` daemon: HTTP+SSE, session store (SQLite, append-only), turn lifecycle, streaming.
- `agent-core`: one loop, budgeted context assembly, failure classification, loop breaker.
- `model-gateway`: capability registry (probed), manual pinning, health, cost ledger.
- `tool-runtime` + `fs.*` tools: read, write, patch, grep, glob, plus `meta.*` (todo, plan, ask-user).
- `proc.exec` at **tier 1** with the approval contract (hash-bound) and exact-command preview.
- CLI (Ink): sessions, model switch, diff view, approval screen, `--headless` for scripting.
- `workspace` undo overlay (before/after blobs, `virus undo <turn>`).
- Conversation search over the session store.

Exit criteria
- A full day of real work done through it without falling back to another harness.
- 20 consecutive turns without a stuck loop or a lost session after `kill -9`.
- `virus undo` restores files exactly (hash-verified).
- Every executed command appears in the audit log with its approval.

## P2 — Trust · 5 EW

**Goal:** make it safe to point at real targets and real credentials.

Deliverables
- `policy-engine` with rule precedence, hard invariants, `policy explain`.
- `sandbox-runner`: tier 1 → tier 2 (rootless Podman in WSL2) with a per-task profile; tier 3 behind a flag.
- `secret-broker` + redaction on egress and on model-bound text.
- `content-provenance` + taint propagation; untrusted envelopes in the prompt.
- `audit-log` with hash chain, `audit verify`, `audit explain`.
- `S6` redteam suite fully populated (40 cases) and green.

Exit criteria: the acceptance checklist in `03-security-and-policy.md` §12, all boxes.

## P3 — Skills · 4 EW

**Goal:** your ~130 existing skills live here, with provenance, versioning and a release gate.

Deliverables
- `SKILL.md` parser/validator (agentskills.io compatible), index with lazy bodies, budget cap.
- Registry: five provenance classes, trust badges at install, semver, changelog, git history.
- Importer for the skill repos already on disk (aih-*, security-*, Claude-BugHunter's `hunt-*`, your own).
- Dedup/merge tooling — importing 130 skills naively produces an unusable index; clustering by `whenToUse` and
  demoting duplicates is part of the deliverable, not an afterthought.
- `S3` skill eval harness: each skill gets 3–10 cases before it can be promoted.
- Export/import as a git repo (no marketplace yet).

Exit criteria: 60+ skills loaded and used in real sessions; index under 8k tokens; a deliberately broken skill is
refused with a useful message.

## P4 — Ecosystem · 5 EW

**Goal:** stop writing integrations by hand; make the existing MCP fleet first-class and safe.

Deliverables
- `mcp-manager`: servers.yml, per-tool allowlist, description sanitisation, drift detection, health.
- Migration of the current MCP fleet (jadx, ghidra, mobile, nuclei, notion, context7, github, snyk, browser).
- `plugin-host`: wasm, manifests, capability ABI, signatures, `virus plugin dev` scaffold.
- `connector-service`: git, github, browser (CDP), docs (PDF/office), filesystem search.
- Connector contract tests (record/replay fixtures, no live calls in CI).

Exit criteria: the six highest-value connectors work through the policy engine; a malicious test plugin cannot
read a file or open a socket; an MCP server that adds a tool mid-session is disabled until re-approved.

## P5 — Memory · 4 EW

**Goal:** the system stops forgetting, without starting to believe nonsense.

Deliverables
- `memory-service`: schema, extraction job, dedupe, contradiction handling, decay, quarantine, `forget/purge`.
- MemFS-style git history for markdown stores; `memory log`, `memory revert`.
- Pinned context injection (project header + engagement scope + preferences), ≤ 10% of window.
- Inspector UI in the CLI: "why did you include this?" with source and score.
- `S2` memory suite (50 cases) green.

Exit criteria: resume an engagement after a week with full context in < 60 s; poisoning cases 100% rejected;
superseded facts never resurface.

## P6 — Brains & budgets · 4 EW

**Goal:** the right model for each job, with the cost visible and bounded.

Deliverables
- Routing policies (task class → capability → privacy → budget → health), per-role admission (the scorecard).
- Local provider path: llama.cpp sidecar + Ollama detection; `local-only` privacy class enforced.
- Response cache (opt-in per provider), prompt-prefix cache awareness, compaction tuning.
- Budgets: per turn, per session, per day; scheduler jobs have their own ceiling.
- `eval-lab`: adapters for promptfoo (S1/S3), Terminal-Bench subset (S4), custom cost replay (S7), model scorecards.
- Comparison view: run the same session against two models and diff outcomes.

Exit criteria: a provider outage is absorbed by policy with no user action; cost per task recorded for every
route; a model swap changes no session data (portability test 100%).

## P7 — The reason this project exists · 7 EW

**Goal:** the security / bug-bounty / RE capability that no general harness has.

Deliverables
- **Engagement object** + scope lock imported from a program export, enforced in the egress proxy, shown as a
  banner in every session; rate limits per host.
- Recon connectors (scoped): httpx/subfinder/dnsx/naabu, katana, ffuf — all through `net.*` with the engagement
  check, output normalized into an asset inventory rather than dumped as text.
- RE connectors: jadx (decompile/search), ghidra headless (analyze/decompile/xrefs), apk signing inspection,
  native `strings`/entropy passes, with results cached as artifacts.
- **Evidence model:** every candidate finding is a record with control request, attack request, response diff,
  timestamp, tool, and audit slice. No finding can be exported without it.
- Triage gates wired from your existing discipline: asset proof → duplicate sweep → control vs attack → replay →
  named consequence. The gate is code, not memory.
- Report export (HackerOne / Bugcrowd shaped) from the evidence record.
- `S5` security suite: 5 public tasks + 15 lab tasks, with FP traps.

Exit criteria: 3 real findings produced end-to-end with evidence bundles that pass your own gates; a deliberately
out-of-scope request is denied; a hallucinated finding cannot be exported.

## P8 — Autonomy, carefully · 6 EW

**Goal:** it works while you don't, and it improves without rotting.

Deliverables
- Subagent orchestration: child sessions with narrowed policy, own budget, structured result; parallel fan-out.
- `scheduler`: cron/interval/file/event triggers, catch-up semantics, delivery to any surface, per-job budget.
- **Learning loop** (capture → synthesize → static gate → eval gate → commit → observe → auto-demote).
- Skill demotion and drift detection; periodic `skill audit`.
- Optional experiment: LoRA fine-tune of a small local model on curated traces, evaluated, adopt-or-discard.
- Nightly unattended run: recon watchlist + repo health, with a morning digest.

Exit criteria: 7 consecutive nightly runs with zero incidents and zero out-of-budget jobs; a synthesized skill is
either promoted with a measured delta or discarded, never silently loaded.

## P9 — Everywhere · 7 EW

**Goal:** the same system on the desk, in the browser, and in the pocket — as clients, not rewrites.

Deliverables
- Web UI (React) with the full inspector: sessions, approvals, memory, skills, audit, eval.
- Tauri 2 desktop shell (tray, notifications, global hotkey, local file drop).
- Mobile thin client (Tauri 2 or Expo): sessions, approvals on the go, push notifications, no local execution.
- Multimodal: vision (screenshot analysis, UI review), STT, TTS, embeddings/rerank locally; image/video adapters.
- Voice mode (push-to-talk → STT → agent → TTS) as a thin layer over the same session protocol.

Exit criteria: approve a pending action from the phone; a screenshot review task completes with evidence; desktop
installer < 20 MB and idle < 200 MB.

## P10 — Server & provider (open-ended)

**Goal:** the "if AI gets expensive/disappears" endgame.

- `virusd --serve` on an always-on box; devices pair over Tailscale; per-device capability tokens.
- Optional vLLM profile: Qwen3.8-27B / Qwen3.6-35B-A3B on a rented GPU, treated as one more provider — no code change.
- **Serve your own endpoint:** expose an OpenAI-compatible API from your daemon (tools + memory + policy included),
  so other tools can consume *your* agent. This is the "make my own provider" goal, in the only form that makes
  economic sense for one person.
- Sync between devices: session log is the sync unit, conflict-free by construction (append-only + Lamport seq).

---

## Effort, honestly

| Phase | EW | Cumulative | What you can do at the end |
|---|---|---|---|
| P0 | 2 | 2 | nothing yet, but the risky assumptions are dead or confirmed |
| P1 | 5 | 7 | use it as your daily coding/research agent |
| P2 | 5 | 12 | point it at real targets and credentials |
| P3 | 4 | 16 | your whole skill library works, versioned |
| P4 | 5 | 21 | your MCP fleet + plugins, safely |
| P5 | 4 | 25 | it remembers your work |
| P6 | 4 | 29 | right model per task, cost bounded |
| P7 | 7 | 36 | **it hunts** |
| P8 | 6 | 42 | it runs unattended and improves |
| P9 | 7 | 49 | phone, desktop, web |
| P10 | — | — | server / provider |

## Stop rules (decide these now, while you're objective)

1. **If P1 exceeds 2× its estimate**, cut the daemon protocol to a single-process CLI with a local socket, ship
   that, and reintroduce the daemon at P9. Do not keep building a backend for clients that don't exist.
2. **If P7 produces fewer findings than your current workflow for two engagements**, the security pack is wrong —
   rewrite the skills from your actual transcripts before adding any feature.
3. **If a phase has no user-visible output**, it is not a phase; merge it into a neighbour.
4. **If you find yourself writing a second gateway / memory store / sandbox**, stop and delete one. That instinct
   is how this project dies.
5. **If the eval suite is red for two weeks**, feature work stops until it's green. The suite is the product's
   immune system.
