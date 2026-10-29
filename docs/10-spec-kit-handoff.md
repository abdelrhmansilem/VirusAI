# 10 — Spec Kit handoff

This document converts the plan into work that Spec Kit can drive. It is the bridge between "we have a dossier"
and "we are writing the first feature".

## 1. What Spec Kit gives us (2026 shape)

Spec-driven development with six steps, plus two bundled extensions:

```
/speckit-constitution   one per project — the principles every spec is judged against
/speckit-specify        a feature spec: what and why, no implementation
/speckit-clarify        resolve ambiguities before planning (this is where most projects fail)
/speckit-plan           technical plan: stack, constraints, architecture deltas
/speckit-tasks          ordered, testable task list
/speckit-implement      execute, phase by phase
/speckit-converge       verify the implementation matches the spec; repeat until "Converged"

extensions:  specify extension add bug      → /speckit-bug-assess | fix | test
             specify extension add assess   → /speckit-assess-intake | research | define | shape | decide
```

Spec Kit is MIT, installs with `uv tool install specify-cli`, and writes into `.specify/`. Every artifact is
Markdown in the repo, which is the only reason it fits this project's "files are the native format" rule.

## 2. Setup (once)

```powershell
py -3 -m pip install --user uv          # or: winget install astral-sh.uv
uv tool install specify-cli
cd D:\programming\VirusAI
specify init . --integration opencode    # or claude / copilot / codex — one per agent you actually use
specify extension add bug
specify extension add assess
```

Then commit `.specify/` as part of the repo. The constitution (`specs/constitution.md`) is copied to
`.specify/memory/constitution.md` so every command reads it.

## 3. The decomposition — plan phases → specs

One spec per vertical slice, not per module. A spec is "done" when it is independently verifiable. Ordering is
deliberate: each row may not start before the row above it is Converged.

| Spec ID | Title | Phase | Depends on | Primary risk |
|---|---|---|---|---|
| `001-core-protocol` | Daemon skeleton, typed protocol, codegen, session event log | P1 | — | protocol churn after clients exist |
| `002-agent-loop` | Turn lifecycle, streaming, failure classes, loop breaker | P1 | 001 | infinite loops / lost sessions |
| `003-model-gateway` | 3 wire protocols, recipes, capability probing, cost ledger | P1 | 001 | provider weirdness defeating the abstraction |
| `004-fs-tools` | read/write/patch/grep/glob + preview contract | P1 | 001,002 | patch correctness on large files |
| `005-approvals-cli` | Approval lease, hash binding, Ink CLI surface | P1 | 001,002,004 | approval fatigue |
| `006-workspace-undo` | Transactional write overlay, `virus undo` | P1 | 004 | non-repo directories, large blobs |
| `007-policy-engine` | Rules, precedence, hard invariants, `policy explain` | P2 | 002 | rule sprawl |
| `008-sandbox-runner` | Tiers 0–3, WSL2 containers, per-task profiles | P2 | 002 | startup latency, mount performance |
| `009-secrets-audit` | Broker, redaction, hash-chained audit | P2 | 007 | redaction false negatives |
| `010-provenance` | Untrusted envelopes, taint propagation | P2 | 004,007 | taint explosion (everything becomes untrusted) |
| `011-skill-registry` | SKILL.md, provenance, versioning, importer, eval gate | P3 | 007 | index bloat with 130 skills |
| `012-mcp-manager` | Servers, per-tool allowlist, description sanitisation, drift | P4 | 007,011 | hostile servers |
| `013-plugin-host` | wasm, capability ABI, signing, dev scaffold | P4 | 007 | ABI instability |
| `014-connectors` | git/github/browser/docs + record-replay tests | P4 | 007,008 | auth handling |
| `015-memory` | Schema, extraction, recall, quarantine, git history | P5 | 002,007 | poisoning, contradiction bugs |
| `016-routing-budget` | Role-based routing, local provider, budgets | P6 | 003 | silent cost drift |
| `017-eval-lab` | Suites S0–S7, scorecards, gates | P6 | 003,011 | building the lab instead of the product |
| `018-engagement-scope` | Engagement object, scope lock, egress enforcement | P7 | 007,014 | out-of-scope by misconfiguration |
| `019-recon-connectors` | Scoped httpx/subfinder/katana/ffuf → asset inventory | P7 | 018 | rate-limit violations |
| `020-re-connectors` | jadx, ghidra headless, APK signing, strings/entropy | P7 | 008,014 | JVM/process leaks |
| `021-evidence-triage-report` | Evidence record, gates as code, report export | P7 | 018,020 | hallucinated findings |
| `022-subagents` | Child sessions, narrowed policy, structured results | P8 | 002,007 | runaway fan-out |
| `023-scheduler` | Triggers, catch-up, delivery, per-job budget | P8 | 002,016 | unattended spend |
| `024-learning-loop` | Capture → synthesize → gates → commit → demote | P8 | 011,015,017 | self-degradation |
| `025-web-desktop` | React inspector, Tauri shell | P9 | 001 | UI-driven protocol churn |
| `026-mobile` | Thin client, pairing, push approvals | P9 | 001,009 | doing it too early |
| `027-multimodal` | Vision, STT, TTS, embed/rerank, adapters | P9 | 003,014 | cost/latency |
| `028-server-provider` | Always-on daemon, vLLM profile, serve OpenAI-compatible | P10 | 016,025 | scope explosion |

## 4. The workflow per spec (and the gate between them)

```
/speckit-constitution          (once)
   ↓
/speckit-assess-*              (only for a genuinely new idea, e.g. "should the security pack exist")
   ↓
/speckit-specify  <slice>      → specs/NNN-name/spec.md          "what + why", no tech
/speckit-clarify                → resolves [NEEDS CLARIFICATION]  ← do not skip
/speckit-plan                   → plan.md + architecture delta (must cite ADRs)
/speckit-tasks                  → tasks.md, ordered, each with a test
/speckit-implement              → code + tests, one task at a time
/speckit-converge               → report: Converged | gaps
   ↓
G-B gate: eval suites green, performance budgets met, "what we didn't test" written
   ↓
next spec
```

Rules that keep this honest:

1. **A spec change is a re-plan, not a comment in code.** If implementation reveals the spec was wrong, edit the
   spec first, then the code.
2. **Every spec names its eval.** A slice with no measurement is not a slice.
3. **Every spec names its policy delta.** "What new capability does this grant, and to whom?" If the answer is
   "none", say so explicitly.
4. **`converge` is not a formality.** It is where we re-read the spec against the code with fresh eyes; run it in a
   different session/model than the one that implemented.
5. **No slice ships without an ADR if it changes a decision in `docs/adr/`.**

## 5. Questions `clarify` will have to answer (pre-seeded)

These are the ambiguities already visible in the plan. Answering them once, up front, saves a week of churn:

| # | Question | Default if unanswered |
|---|---|---|
| Q1 | Does a session survive a daemon upgrade mid-turn? | no — turn is marked interrupted and resumed from the last tool result |
| Q2 | Can two clients drive the same session concurrently? | no — one writer lease per session, others read-only |
| Q3 | What is the exact unit of `undo`? | one turn, all writes in it, atomic |
| Q4 | Are tool outputs stored in full or referenced? | referenced by hash; excerpt in the log; TTL on artifacts |
| Q5 | What happens when the model returns malformed tool args twice? | repair once, then ask the user with the raw output |
| Q6 | Is memory extraction allowed to run on a local model? | yes, if it passes S2; cheaper and private |
| Q7 | What is the retention default for raw session events? | 180 days, summaries forever, audit forever |
| Q8 | Does a subagent inherit the parent's approvals? | narrowed copy, never widened, expires with the turn |
| Q9 | What is the scope-lock granularity? | engagement → asset → host; wildcard match, explicit exclusions win |
| Q10 | Can a skill call another skill? | yes, depth ≤ 3, cycle-detected, same policy as a normal turn |
| Q11 | What does "same model" mean for replay? | provider + model id + prompt template hash + tool schema hash |
| Q12 | Where do secrets live on Windows? | OS keychain first, `.env` 600 as fallback, never in config |

## 6. First three commands to run when you start

```text
/speckit-specify  Core protocol and daemon skeleton: a local daemon that owns sessions, streams events over
                  HTTP+SSE to a CLI client, and persists an append-only event log. No model calls yet.

/speckit-specify  Agent loop v0: a single turn that calls one model provider, streams output, executes at most
                  one filesystem tool, and records every step. Failure classes: timeout, bad output, tool error.

/speckit-specify  Approval lease: a human approves an exact action (tool + canonical args + cwd), the runtime
                  verifies the hash before execution, and the decision is appended to session + audit logs.
```

Each of those is one week of real work, each is independently demonstrable, and together they are the spine.

## 7. What Spec Kit does **not** solve

- **It does not choose the architecture.** That is `docs/01` and the ADRs.
- **It does not evaluate quality.** That is `docs/05` and the suites.
- **It does not keep you honest about licensing.** That is `docs/07`.
- **It does not stop scope creep.** Only the stop rules in `docs/06` do that.

Spec Kit is a discipline for turning decisions into code with a reviewable trail. The decisions are still yours.
