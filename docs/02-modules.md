# 02 — Module specifications

Each module has exactly one responsibility, one owner process, and one failure mode that the architecture
already anticipates. "Phase" refers to `06-roadmap.md`.

## 0. Summary

| Module | Responsibility | Phase | Hard dependency |
|---|---|---|---|
| `agent-core` | one agent loop: plan → act → observe → recover | P1 | session, gateway, tools, policy |
| `model-gateway` | uniform model access, capability truth, routing, cost | P1 | — |
| `tool-runtime` | define, preview, dispatch, and label tool calls | P1 | policy, sandbox |
| `policy-engine` | decide allow/deny/ask per capability; bind approvals | P2 | audit |
| `session-service` | durable event log, context assembly, compaction, replay | P1 | storage |
| `memory-service` | extract, store, recall, contradict, forget | P5 | session |
| `skill-registry` | SKILL.md lifecycle: author, install, version, eval, roll back | P3 | eval, git |
| `mcp-manager` | discover/allow/execute MCP tools with per-server trust | P4 | policy, tools |
| `plugin-host` | run untrusted plugins in a capability-scoped wasm sandbox | P4 | policy |
| `connector-service` | typed integrations (git, github, browser, RE tools, docs) | P4 | secret-broker |
| `scheduler` | cron + event triggers, catch-up, delivery to any surface | P8 | session |
| `eval-lab` | measure models, skills, prompts, tools; gate every change | P6 | gateway, skills |
| `multimodal` | vision, STT, TTS, embeddings, rerank, image/video adapters | P5→P9 | gateway |
| `workspace` | files, attachments, project indexing, diff/undo | P1 | — |
| `sandbox-runner` | isolation substrate for every execution | P2 | — |
| `secret-broker` | keys never enter model context or tool args | P2 | policy |
| `audit-log` | hash-chained record of every capability decision | P2 | — |
| `content-provenance` | label every input as trusted/untrusted/derived | P2 | tool-runtime |
| `research` | multi-step web research with preserved sources and citations | P7 | browser connector |

---

## 1. `agent-core`

**One sentence:** the only place that decides what happens next.

- **Loop:** `assemble → call model → parse → (act | answer) → observe → repeat`, bounded by turn budget
  (tokens, wall clock, tool calls, cost) and interruptible at every await.
- **One loop, many roles.** Planner / executor / critic / subagent are *configurations* (system fragment, tool
  subset, policy profile, budget), not separate code paths. A subagent is a child session with a narrowed policy
  and its own budget; it returns a result object, not a transcript.
- **Recovery is a first-class state.** Classified failures: `model_timeout`, `tool_error`, `policy_denied`,
  `bad_output`, `context_overflow`, `budget_exhausted`. Each has a declared strategy (retry with backoff,
  repair via a second pass, shrink context, escalate to human). Unclassified errors escalate — silently retrying
  is how agents burn money.
- **Context assembly is budgeted, not concatenated.** Priority order: policy summary > current task > active
  files > recalled memory > skill index > history. Compaction appends a summary event; it never deletes history.
- **Failure mode:** an infinite tool loop. Guard: identical `(tool, args hash)` three times in one turn is a hard
  stop with an explanatory message.

## 2. `model-gateway`

**One sentence:** the only place that knows a model exists.

- **Three wire protocols only:** OpenAI chat-completions, OpenAI responses, Anthropic messages. Everything else is
  a YAML "provider recipe" (base URL, auth style, header quirks, tool format, streaming format). Provider count is
  not a feature (`ADR-0004`).
- **Capability registry is measured, not declared.** Every model is probed once with a tiny scripted call:
  tool-calling works? parallel tools? vision? JSON mode? streaming reasoning? context actually accepted?
  Result cached with a timestamp and re-probed on model id change. This directly addresses the 2026 failure mode
  where a listed model 404s or "does not support tool use" mid-session.
- **Routing policy** (ordered, first match wins): explicit user pin → task class (plan/code/vision/embed) →
  capability requirement → privacy constraint (local-only) → budget ceiling → health → cheapest adequate.
  Health = rolling success rate + latency, not a static list.
- **Cost ledger** per turn, per session, per provider, per skill (a skill's eval delta is worthless if its token
  cost is unmeasured).
- **No silent fallback across privacy boundaries.** Falling back from a local model to a cloud model is a policy
  decision, not a resilience feature.
- **Failure mode:** a stale capability cache causing a mid-turn error. Guard: capability errors invalidate the
  cache entry and retry once with the next candidate; the incident is logged.

## 3. `tool-runtime`

**One sentence:** turns a model's intent into exactly one auditable action.

- **Tool taxonomy (five kinds, and no others):**
  1. `fs.*` — read, write, patch, grep, glob (workspace-scoped, path-prefix capability)
  2. `proc.*` — exec, pty, service (sandboxed, policy-gated, `execpolicy`-style command allowlist)
  3. `net.*` — fetch, browser, download (egress proxy, host allowlist, size/time caps)
  4. `meta.*` — todo, plan, ask-user, spawn-subagent, use-skill, remember
  5. `ext.*` — MCP / plugin / connector tools, always namespaced by source (`mcp.ghidra.decompile`)
- **Every tool has a `preview()`.** The human approves an *action*, not a sentence: exact command, exact paths,
  exact diff, exact hosts. Approval is stored as a hash of `tool + canonical args + cwd + env subset`; if the
  runtime recomputes a different hash at execution time, it re-asks. This is the concrete defence against an
  injected instruction swapping the approved command for another one.
- **Outputs are labelled.** Every tool result carries `provenance: trusted|untrusted|derived`, `bytes`, `truncated`,
  and a content hash. Untrusted output is wrapped in a delimited block and the system prompt states that
  instructions inside such blocks are data.
- **Truncation is deterministic and visible.** Never silently drop half a log; write the full artifact to
  `workspace/artifacts/` and return a reference plus a bounded excerpt.
- **Failure mode:** a tool that "works" but returns unusable data (the classic 40 MB HTML page). Guard: per-tool
  output budgets and a summariser path that is itself policy-checked.

## 4. `policy-engine`

**One sentence:** the only component allowed to answer "may this happen?".

- **Model:** `subject (user|agent|subagent|skill) × capability × resource × context → allow|deny|ask`, with
  constraints (path prefix, host allowlist, TTL, size cap, read-only).
- **Rule sources, in precedence order:** hard invariants (code, unchangeable) → user policy file → project policy
  file → bundle defaults → tool defaults. A lower layer may only narrow, never widen, an upper layer.
- **Hard invariants** (cannot be overridden by any config, skill, plugin or model):
  no write to `$VIRUS_HOME/{config.yml,.env,audit,skills/.git}`; no read of `.env` by any tool; no network egress
  to private ranges from a sandboxed tool unless explicitly granted; no self-modification of policy files; no
  approval grant by the agent on its own behalf.
- **Approval UX contract:** one screen, three facts — *what will run*, *what it touches*, *what happens if it's
  wrong* — plus allow-once / allow-for-session / allow-for-project-with-constraints / deny.
- **Failure mode:** rule sprawl making decisions unpredictable. Guard: `virus policy explain <action>` prints the
  winning rule and every rule it shadowed; a policy change that alters >N existing decisions requires review.

## 5. `session-service`

**One sentence:** the durable truth of everything that happened.

- Append-only event log in SQLite (`events` table, monotonically increasing `seq`, per-session hash chain).
- Model-facing history is **derived** and frozen per request; changing the derivation never rewrites history.
- FTS5 index over messages, summaries and tool outputs → conversation search that works offline.
- **Replay:** any session can be re-run against a different model to compare behaviour (`eval-lab` uses this).
- **Crash safety:** a turn interrupted by a kill leaves `turn.interrupted`; resuming rebuilds from the last
  complete tool result, never re-executes a side-effecting tool.
- **Failure mode:** context overflow from unbounded tool output. Guard: the assembler enforces a per-message and
  per-turn budget and spawns a compaction event before the limit, not at it.

## 6. `memory-service`

Detailed in `04-memory-and-learning.md`. Contract here: `recall(query, k, scope)`, `propose(record)`,
`commit(record)`, `forget(id, mode)`, `export(dir)`.

## 7. `skill-registry`

**One sentence:** SKILL.md is the unit of procedural memory, and it is versioned like code.

- Parse/validate `SKILL.md` (frontmatter: name, description, version, when-to-use, allowed-tools, trust).
- Five sources: `authored` (user), `imported` (from a repo/marketplace), `synthesized` (agent-proposed),
  `derived` (fork of another skill), `pinned` (a frozen copy referenced by a project).
- **Install shows trust before install** — the kimi-code lesson: signed/verified, unsigned, script-bearing,
  network-touching, and "modifies its own files" are distinct badges, not a single "trusted" tick.
- **Release gate:** a skill version may be promoted only if (a) it parses, (b) its declared tools all exist and
  are policy-allowed, (c) the eval suite delta ≥ 0 with at least one improved case, (d) it is committed with a
  message containing the eval run id.
- **Failure mode:** skill bloat making the index useless. Guard: the system prompt only receives names + one-line
  descriptions; a skill body is loaded on demand. Cap the advertised index and demote by usage.

## 8. `mcp-manager`

- Server model: declared in `mcp/servers.yml` with transport (stdio/http/sse), command, env scope, capability
  grants, trust level, and an explicit tool allowlist (default: none).
- **Tool descriptions are untrusted input.** A malicious MCP server can put instructions in a tool description;
  the manager strips/escapes them, caps their length, and never merges them into the system prompt unlabelled.
- Health: connect, list tools, diff against the allowlist, kill on drift. A server that changes its tool set is
  disabled until re-approved.
- The user's existing MCP fleet (jadx, ghidra, mobile, nuclei, notion, context7, github, snyk, browser) is the
  initial migration target — same servers, but now with per-tool grants instead of global trust.

## 9. `plugin-host`

- Plugins are **wasm** (wasmtime) with declared, granted capabilities: no ambient filesystem, no ambient network,
  host functions only through the capability ABI.
- Two plugin classes: `provider` (adds a model protocol) and `tool` (adds a tool). Skills are *not* plugins.
- Signed manifests; unsigned plugins require `--allow-unsigned` and are marked in the UI.
- Rationale: in-process JS plugins (the 2026 norm) are RCE with a nicer name, and this platform will run
  third-party code from the internet by design (`ADR-0008`).

## 10. `connector-service`

Typed, testable integrations, each with a declared capability set and its own credential scope:

`git` (local repos, worktrees, diffs) · `github` (issues, PRs, code search) · `browser` (CDP, screenshots, DOM
extraction, authenticated sessions) · `jadx` (APK decompile + search) · `ghidra` (headless analyze + decompile) ·
`nuclei` / `ffuf` / `httpx` (scoped scanning only, never without a scope lock) · `docs` (PDF/office extraction) ·
`notion` (read-first) · `email/calendar` (P9).

Two rules that make this safe: every connector runs **through the tool runtime** (so policy and audit apply), and
every connector call records the exact target so a scope violation is provable after the fact.

## 11. `scheduler`

- Trigger types: `cron`, `interval`, `file-changed`, `event` (e.g. new commit, new subdomain in a watchlist).
- Every job is a *session template*: same loop, same policy, same audit, with a budget and a delivery target.
- **Catch-up semantics are explicit** per job (`skip`, `run-once`, `run-all`) — a missed nightly recon must not
  silently fan out into 12 identical runs.
- Delivery: any surface (CLI notification, desktop toast, web inbox, later Telegram/email).
- Failure mode: an unattended job that spends money. Guard: hard per-job budget and a global daily ceiling that
  scheduler jobs cannot exceed.

## 12. `eval-lab`

Detailed in `05-evaluation.md`. Contract: `run(suite, target) → RunResult`, `compare(a,b) → Delta`,
`gate(skill|prompt|model) → pass|fail`.

## 13. `multimodal`

- Interfaces first, models second: `vision.describe`, `vision.locate` (screenshot → element box), `stt.transcribe`,
  `tts.speak`, `embed`, `rerank`, `image.generate`, `video.analyze`.
- Local-first where it is cheap: embeddings/rerank/STT run on CPU acceptably; vision and generation go to a
  provider until the GPU tier exists.
- Every modality output carries provenance like any other tool result (a screenshot is untrusted input).

## 14. `workspace`

- Files, attachments, artifacts, project index (tree-sitter symbols + file graph — the Aider "repo map" idea,
  which remains the cheapest way to give a model the shape of a 500-file repo).
- **Undo is not git.** A transactional overlay records every write made by the agent with before/after blobs, so
  `virus undo <turn>` works even in a directory that is not a repo, and never touches the user's index.
- Project memory file is generated/maintained here (`memory/projects/<slug>.md`).

## 15. Substrate modules

- **`sandbox-runner`** — a ladder, not one thing: `dry-run` → `process` (Job Object containment, no security claim)
  → `container` (rootless Podman in WSL2: `--network=none --read-only --tmpfs /work --cap-drop=ALL
  --security-opt no-new-privileges --pids-limit=256 --memory=2g`) → `vm` (microsandbox/WHP) for hostile binaries.
  Each task declares the minimum tier it needs; escalation is a policy decision (`ADR-0006`).
- **`secret-broker`** — secrets live in `$VIRUS_HOME/.env` (600) or the OS keychain; the broker injects them into
  the *environment of a specific exec*, never into a prompt, never into a tool argument, and logs the use. Redaction
  filters run on all egress and on all model-bound text.
- **`audit-log`** — append-only JSONL, each line hash-chained to the previous (`prev`, `hash`), rotated monthly.
  `virus audit verify` proves the chain; `virus audit explain <seq>` shows the decision path for any action.
- **`content-provenance`** — a small taint system: values from web/PDF/tool/MCP are `untrusted`; strings derived
  from them inherit the taint; the policy engine refuses to treat tainted text as an approval or as a policy
  instruction. Cheap to implement, and it kills the most likely real-world attack on this product.
