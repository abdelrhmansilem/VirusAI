# Open-source agent harnesses — verified landscape, late Oct 2026

Method: every license, language, star count and activity number below was read from the GitHub REST API
(`/repos`, `/license`, `/stats/participation`, `/git/trees`) on 2026-10-30. Architecture claims come from each
repo's README/docs/source tree, not from memory. Anything I could not confirm is marked **UNVERIFIED**.
The last column is `stars · commits on default branch in the last 90 days` (participation API) — a churn/vitality proxy.

**Five renames you must know** (old paths now redirect): `sst/opencode → anomalyco/opencode`,
`block/goose → aaif-goose/goose`, `All-Hands-AI/OpenHands → OpenHands/OpenHands`,
`CodebuffAI/codebuff → CodebuffAI/freebuff`, `badlogic/pi-mono → earendil-works/pi`.

Legend: ● first-class · ◐ partial / via plugin · ○ absent · ? unverified

| Project | License | Lang | Skills | MCP | Plugins | Subagents | Memory | Sandbox | UI surfaces | Stars · c/90d |
|---|---|---|---|---|---|---|---|---|---|---|
| deepseek-harness | MIT | TS | ● `skill` pkg | ● | ● Cordis tree | ● | ◐ | ● + guard | web, desktop, ACP, SDK, CLI | 265.8k · 17.2k |
| opencode | MIT | TS | ● SKILL.md | ● | ● TS hooks | ● | ○ | ◐ | TUI, desktop, web, IDE, ACP | 223.0k · 5.3k |
| hermes-agent | MIT | Python | ● agentskills.io | ● | ● catalog | ● | ● | ● 6 backends | TUI, desktop, gateway | 258.5k · 40.4k |
| openclaw | MIT | TS+Rust | ● | ◐ | ● harness plugins | ◐ | ● | ◐ opt-in | macOS/iOS/Android/Win/Linux, 20+ chat | 393.4k · 47.9k |
| pi | MIT | TS | ● | ● | ● extensions + Chord | ○ by design | ◐ durable | ○ explicit | TUI, web, RPC, ACP | 118.8k · 2.0k |
| codex | Apache-2.0 | Rust | ● `skills` | ● | ● plugin-host | ● agent-roles | ● `memories` | ● seatbelt/landlock/bwrap | TUI, IDE, app-server | 131.6k · 4.1k |
| goose | Apache-2.0 | Rust | ○ | ● 70+ ext | ◐ MCP only | ◐ recipes | ◐ sessions | ◐ | desktop, CLI, API | 55.9k · 719 |
| OpenHands | MIT | TS | ● via SDK | ● | ● | ● | ◐ | ● Docker | web Canvas, CLI, Slack | 92.2k · 867 |
| qwen-code | Apache-2.0 | TS | ● SKILL.md | ● | ● | ● teams | ● auto | ● | TUI, web, desktop, 3 IDEs, chat | 28.8k · 3.6k |
| cline | Apache-2.0 | TS | ● | ● | ● SDK hooks | ● teams | ◐ | ◐ | VS Code, CLI, desktop | 71.0k · 1.0k |
| kilo | MIT | TS | ● | ● | ● | ● | ● | ● kilo-sandbox | VS Code, JetBrains, web, TUI | 27.8k · 6.1k |
| letta-code | Apache-2.0 | TS | ● + MemFS | ◐ | ● hooks | ● | ● MemFS | ● cloud | CLI, browser/mobile, Slack, TG | 3.7k · 964 |
| crush | **FSL-1.1-MIT** | Go | ● | ● | ○ MCP only | ○ | ◐ | ○ | TUI | 28.9k · 440 |
| kimi-code | MIT | TS | ● | ● | ● marketplace | ● | ◐ | ◐ | TUI, ACP (Zed/JetBrains) | 8.1k · 723 |
| prime-agent | MIT | Rust | ● executable | ● | ◐ | ● `rlm.spawn` | ● Continual | ○ user perms | TUI, daemon | 22.4k · 804 |
| freebuff | Apache-2.0 | TS | ● | ◐ | ◐ | ● | ◐ | ● hosted | CLI, desktop, web, GitHub | 13.9k · 4.9k |
| forgecode | Apache-2.0 | Rust | ● | ● | ◐ | ○ | ○ | ● worktree | TUI, ZSH plugin | 7.6k · 196 |
| oh-my-pi | MIT | TS | ● | ● | ● Pi ext | ◐ | ◐ | ◐ | TUI, ACP, SDK | 37.1k · 18.2k |
| grok-build | Apache-2.0 | Rust | ? | ? | ● | ? | ? | ? | TUI | 27.6k · **36** |
| SWE-agent | MIT | Python | ○ | ○ | ○ | ○ | ○ | ● | CLI (research) | 20.7k · 0 |
| gemini-cli | Apache-2.0 | TS | ○ | ● | ● extensions | ○ | ◐ GEMINI.md | ● | TUI, IDE, ACP | 108.6k · 224 |
| letta (server) | Apache-2.0 | Py/TS | ○ | ◐ | ○ | ● | ● blocks | ◐ | API only | 25.3k · **9** |
| aider | Apache-2.0 | Python | ○ | ○ | ○ | ○ | ○ | ○ | TUI | 49.8k · **0** |
| continue | Apache-2.0 | TS | ○ | ○ | ○ | ○ | ◐ | ○ | VS Code/JetBrains/CLI | 36.4k · **0** |
| Roo-Code | Apache-2.0 | TS | ● | ● | ◐ | ● modes | ○ | ○ | VS Code | 24.3k · **0** |

---

## Per-project: what to steal, what blocks a fork

### deepseek-ai/deepseek-harness — MIT ([LICENSE](https://github.com/deepseek-ai/deepseek-harness/blob/master/LICENSE))
- **Arch** · Cordis plugin tree: model adapter, tool registry, session log **and the agent loop itself** are all plugins; registrations are *effects that unwind* on unload, so there is no privileged core.
- **Arch** · Boot = ordered layers: profile (web/headless/sdk/sdk-minimal/acp) → bundles → `cordis.patch.yml` → `--patch` overlays; a patch targets a config **row id** and replaces it or inserts rows. `dsh --profile web --dump-config` prints the whole tree.
- **Arch** · Append-only `SessionEvent` log is the source of truth; model history is *derived and frozen* from it. Events split into session (durable), agent (live), capability (`fs/*`, `tools/*` — policy attachments). Waterfall listeners must call `next()`.
- **Arch** · Package set covers the whole matrix: `sandbox`, `guard`, `interaction`, `jobs`, `schedule`, `lsp`, `mcp`, `subagent`, `skill`, `computer-use`, `browser-use`, `ptc-runtime`, `acp`, `ssh`, `compaction`.
- **Borrow** · Patch-by-id over a dumped config tree, plus reversible plugin effects. That pair is how you let third parties extend the platform *without* vendoring your core — the single most useful idea in this survey.
- **Blocks fork** · Self-declared developer preview with explicit breaking changes; Cordis is a niche dependency you now inherit (arXiv 2608.25512). CSA published a "DeepSeek Harness Sandbox Escape" research note in Sep 2026 — I saw the title, **not** the contents (UNVERIFIED), so audit the `sandbox` package yourself before production.

### opencode (formerly sst/opencode) — MIT ([LICENSE](https://github.com/anomalyco/opencode/blob/dev/LICENSE))
- **Arch** · V2 is a real client/server split: `opencode serve` exposes an OpenAPI HTTP + SSE surface (`packages/{client,server,protocol,sdk}`), so TUI, desktop, and web are all just clients of one daemon.
- **Arch** · Session storage is SQLite via Drizzle inside Effect (`packages/effect-drizzle-sqlite`); `httpapi-codegen` + `http-recorder` keep client and server contracts generated rather than hand-written.
- **Arch** · Plugins are in-process TS/JS from `.opencode/plugins/` or npm, with hooks for events, custom tools, and compaction; skills load `SKILL.md` from `.opencode`, `.claude`, and `.agents`.
- **Borrow** · The generated-protocol discipline: one `protocol` package + codegen means every new surface (IDE, ACP, mobile) costs a client, not a fork.
- **Blocks fork** · V1 and V2 share the `opencode` binary name and cannot coexist on one machine; heavy monorepo (Effect + Drizzle learning curve); plugins are unsandboxed same-process code, so a bad plugin is RCE.

### NousResearch/hermes-agent — MIT ([LICENSE](https://github.com/NousResearch/hermes-agent/blob/main/LICENSE))
- **Arch** · Single Python agent loop (`run_agent.py`), SQLite state split across ~30 `hermes_state_*.py` modules (WAL, FTS5 session search, rewind, compression workers).
- **Arch** · Six terminal backends (local, Docker, SSH, Modal, Daytona, Vercel Sandbox) behind one tool interface, plus plugin backends — the cleanest "execution substrate is swappable" design here.
- **Arch** · Closed learning loop: skills self-created after complex tasks, self-edited during use, agentskills.io-compatible; memory nudges + Honcho user modelling; cron scheduler that delivers to any chat platform.
- **Borrow** · Backend-abstracted execution **plus** skill self-authoring. Skills are the unit of procedural memory and the agent writes them — that is the compounding mechanism, not the chat.
- **Blocks fork** · 40.4k commits/90d against a flat module layout (88 KB `run_agent.py`, 108 KB `hermes_state_sessions.py`). Upstream merges will be unresolvable; treat it as a design reference, not a base.

### openclaw/openclaw — MIT ([LICENSE](https://github.com/openclaw/openclaw/blob/main/LICENSE))
- **Arch** · One long-lived **Gateway** daemon (WS `127.0.0.1:18789`) owns every channel and validates inbound frames against JSON Schema; control-plane clients (mac app, CLI, web) and **nodes** (macOS/iOS/Android/headless, `role: node` with declared caps/commands) share one protocol.
- **Arch** · Model harnesses (Claude, Codex, local) are swappable plugins; events `agent/chat/presence/health/heartbeat/cron`; device pairing approvals live in a pairing store.
- **Borrow** · The client-vs-node split with **declared capabilities**. It is the only protocol here that already serves desktop, mobile, and headless devices from one daemon — steal the capability declaration, not the lobster.
- **Blocks fork** · Tools run on the host unless you configure sandboxing (documented default); 47.9k commits/90d of largely machine-generated history makes upstream diff review impractical; the 20+ channel surface is an enormous maintenance tail.

### earendil-works/pi — MIT ([LICENSE](https://github.com/earendil-works/pi/blob/main/LICENSE))
- **Arch** · Deliberately decomposed packages: `pi-ai` (unified provider API), `pi-agent-core` (loop + tool calling), `pi-coding-agent` (CLI), `pi-tui`, `pi-durable`, and `chord` (typed host runtime for hot-reloadable plugins, contracts, RPC over JSON links).
- **Arch** · No subagents, no plan mode, no permission system — by explicit design; instead TS extensions, and the shipped docs are written so the agent can read them and build its own extension.
- **Borrow** · The package seams (`ai` / `agent` / `tui` / `durable`) are dependency-clean enough to embed one without the others; and "docs the agent reads to extend itself" is a cheap, high-leverage extensibility pattern.
- **Blocks fork** · Documented absence of a permission system means you must supply containerization yourself (Gondolin micro-VM or OpenShell). It is also the harness under OpenClaw, so its API churn propagates to a very large downstream.

### openai/codex — Apache-2.0 ([LICENSE](https://github.com/openai/codex/blob/main/LICENSE))
- **Arch** · ~150-crate Rust workspace `codex-rs`: `sandboxing`, `linux-sandbox`, `bwrap`, `windows-sandbox-rs`, `windows-sandbox-service`, `execpolicy`, `app-server` + `app-server-protocol`, `plugin-host`/`core-plugins`, `skills`, `hooks`, `memories`, `code-mode{,-host,-protocol,-runtime}`, `mcp`/`rmcp-client`, `thread-store`, `worktree`, `network-proxy`, `process-hardening`.
- **Arch** · `app-server` + `app-server-protocol` give one typed server surface so the TUI, IDE extension and desktop are all clients rather than separate implementations; `thread-store` persists rollout/thread state separately from the model layer.
- **Borrow** · `execpolicy` — a declarative command-execution policy engine kept *outside* the sandbox. Policy (what may run) and isolation (where it runs) are different problems; nearly everyone else conflates them.
- **Blocks fork** · Bazel + enormous Rust workspace = long builds and a steep contributor ramp; design is OpenAI-opinionated (ChatGPT auth paths, cloud tasks). Apache-2.0 is fine, but you inherit a build system, not just code.

### aaif-goose/goose — Apache-2.0 ([LICENSE](https://github.com/aaif-goose/goose/blob/main/LICENSE))
- **Arch** · Rust core + desktop app + CLI + embeddable API; extensions are MCP servers (70+); "recipes" are YAML workflow definitions; ACP *providers* let users spend Claude/ChatGPT/Gemini subscriptions instead of API keys.
- **Arch** · Now stewarded by the Agentic AI Foundation at the Linux Foundation, with `CUSTOM_DISTROS.md` for building a branded preconfigured distribution.
- **Borrow** · `CUSTOM_DISTROS` — first-class support for "ship your own preconfigured agent with your providers, extensions and branding" is exactly what a platform vendor needs and almost nobody else has.
- **Blocks fork** · Extension model is MCP-or-nothing (no in-process plugin ABI, no native skills standard); 719 commits/90d is the slowest healthy project here, so momentum is a risk.

### OpenHands/OpenHands (ex-OpenDevin, ex-All-Hands-AI) — MIT ([LICENSE](https://github.com/OpenHands/OpenHands/blob/main/LICENSE))
- **Arch** · 2026 pivot to "Agent Canvas": a harness-agnostic orchestrator that runs OpenHands, Claude Code, Codex, Gemini, Pi, opencode **or any ACP agent** across local, remote, and cloud backends.
- **Arch** · Isolation unit is a Docker container per conversation (single or multiple sandboxes); agent-server is paired with a separate `OpenHands/automation` service for schedules, webhooks and run history.
- **Borrow** · ACP as the universal seam + per-conversation container as the isolation unit. If you want to *host* many harnesses rather than be one, this is the reference.
- **Blocks fork** · Forking OpenHands no longer gets you the agent loop — that moved into `software-agent-sdk`. You would be forking an orchestrator/UI while depending on someone else's loop.

### QwenLM/qwen-code — Apache-2.0 ([LICENSE](https://github.com/QwenLM/qwen-code/blob/main/LICENSE))
- **Arch** · TS monorepo; `qwen serve` runs a daemon over HTTP+SSE speaking ACP, so TUI, web, desktop, VS Code, JetBrains, Zed and chat bridges are clients.
- **Arch** · SubAgents + "Agent Teams" + dynamic workflows; auto-memory and auto-skills; LSP integration; sandbox and git worktrees per task; lifecycle hooks.
- **Borrow** · Worktree-per-task combined with agent teams — cheap isolation with a real merge story, and it doubles as the audit trail.
- **Blocks fork** · Multi-protocol but Qwen-tuned defaults; 3.6k commits/90d of feature sprawl means the surface is broad and shallow. Pick packages, not the repo.

### cline/cline — Apache-2.0 ([LICENSE](https://github.com/cline/cline/blob/main/LICENSE))
- **Arch** · One engine behind VS Code, CLI, desktop and JetBrains (JetBrains client explicitly **not** open source); `sdk/` exposes the same engine with a plugin system for custom tools and lifecycle hooks.
- **Arch** · Plan vs Act modes; `.clinerules`; skills; scheduled routines; human-in-the-loop approval on every tool; MCP.
- **Borrow** · SDK lifecycle hooks as the **policy/audit** seam (logging, enforcement, redaction) rather than as a feature API — same lesson as dsh capability events, different shape.
- **Blocks fork** · Mixed open/closed surface (JetBrains), VS Code-shaped state, and a very high churn rate make it a moving target.

### Kilo-Org/kilocode — MIT ([LICENSE](https://github.com/Kilo-Org/kilocode/blob/main/LICENSE))
- **Arch** · Package list is essentially opencode V2's core (`effect-drizzle-sqlite`, `codemode`, `session-ui`, `httpapi-codegen`, `protocol`) plus vendor packages: `kilo-sandbox`, `kilo-memory`, `kilo-indexing`, `kilo-gateway`, `kilo-jetbrains`.
- **Borrow** · How to add vendor features as **sibling packages** beside an upstream core instead of patching it — the most practical "we forked and stayed mergeable" example in this list.
- **Blocks fork** · Lineage is Cline + opencode + own code, so provenance of any given file is unclear; 6.1k commits/90d.

### letta-ai/letta-code — Apache-2.0 ([LICENSE](https://github.com/letta-ai/letta-code/blob/main/LICENSE)) · server: [letta](https://github.com/letta-ai/letta/blob/main/LICENSE)
- **Arch** · Memory blocks + **MemFS**: all context including memory blocks is tracked in git and can sync to your own GitHub repo — memory becomes diffable, revertible state rather than a vector blob.
- **Arch** · Sleep-time compute ("dreaming"), system-prompt self-editing, background subagents (`general-purpose`, `forked`, `recall`), hooks, permission modes, crons/heartbeats, channels (Slack/Telegram/browser/mobile), `--computer cloud` sandbox.
- **Borrow** · MemFS. Version-controlling the agent's context is the most defensible answer to "how do I inspect and roll back what my agent believes".
- **Blocks fork** · The `letta` server is effectively frozen (9 commits/90d) while the product lives in `letta-code` (964/90d); real memory features assume Letta Cloud. Fork the client, expect to re-implement state.

### charmbracelet/crush — **FSL-1.1-MIT** ([LICENSE.md](https://github.com/charmbracelet/crush/blob/main/LICENSE.md))
- **Arch** · Go, single binary; LSPs feed extra code context; MCP over http/stdio/sse; skills incl. agentskills; Charm/bubbletea TUI.
- **Borrow** · `crush permissions allow view edit` — a CLI-native, per-tool allowlist grammar. Best developer experience for pre-approving tools that I found in any harness.
- **Blocks fork** · **FSL-1.1-MIT is source-available, not open source**: it converts to MIT only two years after each release, and forbids competing use before then. You cannot build a product on a fork. Read the license before you read the code.

### MoonshotAI/kimi-code — MIT ([LICENSE](https://github.com/MoonshotAI/kimi-code/blob/main/LICENSE))
- **Arch** · TS; ACP over stdio so Zed/JetBrains drive it; built-in `coder`/`explore`/`plan` subagents in isolated contexts; lifecycle hooks that can gate risky tool calls.
- **Arch** · Conversational MCP config (`/mcp-config`); marketplace installs skills, MCP servers and data sources **with each install's trust level surfaced up front**.
- **Borrow** · Trust level shown at install time for skills/MCP. Small UX decision, large security payoff — most ecosystems surface trust only after something breaks.
- **Blocks fork** · 8.1k stars, Moonshot-first tuning, and its predecessor `MoonshotAI/kimi-cli` is archived — do not fork the old repo by mistake.

### PrimeIntellect-ai/prime-agent — MIT ([LICENSE](https://github.com/PrimeIntellect-ai/prime-agent/blob/main/LICENSE))
- **Arch** · RLM: the model's **only** tool is a persistent IPython kernel — file edits, shell, subagents (`rlm.spawn`) and context management are all Python.
- **Arch** · "Continual Harness" keeps supplemental prompts, memories, skill descriptions and subagent specs as durable state; `/refine` applies small evidence-backed updates and **never rewrites the immutable base**. Daemon-backed sessions survive detach; heartbeats + schedules.
- **Borrow** · The immutable-base + refine-able-state split is the cleanest self-improvement contract in this survey: bounded, reviewable, and reversible by construction.
- **Blocks fork** · Executes model-generated Python with your user permissions (documented, not sandboxed); Rust for a Python-shaped idea; small team.

### CodebuffAI/freebuff — Apache-2.0 ([LICENSE](https://github.com/CodebuffAI/freebuff/blob/main/LICENSE))
- **Arch** · TS; subagents + browser use + hosted sandboxes; desktop can drive locally installed Claude Code and Codex agents as sub-workers.
- **Borrow** · Treating rival harnesses as callable agents inside your product — a pragmatic integration stance for a platform that must coexist.
- **Blocks fork** · Ad-supported model shapes the code, and `freebuff` is the free tier — how much of the paid production engine is actually here is **UNVERIFIED**.

### tailcallhq/forgecode — Apache-2.0 ([LICENSE](https://github.com/tailcallhq/forgecode/blob/main/LICENSE))
- **Arch** · Rust; `--sandbox <name>` creates an isolated git worktree + branch and starts there; skills, MCP, approvals; ZSH plugin mode (`:` prefix) so the agent is invoked from the shell prompt.
- **Borrow** · Git-worktree-as-sandbox plus shell-native invocation — the lowest-friction isolation story for a CLI-first product.
- **Blocks fork** · 7.6k stars, 196 commits/90d; thin ecosystem.

### can1357/oh-my-pi — MIT ([LICENSE](https://github.com/can1357/oh-my-pi/blob/main/LICENSE))
- **Borrow** · It is the proof that Pi's extension surface is sufficient: permissions, ACP, IDE integration and an SDK were added *around* a minimal core without forking internals. Read it as the counter-argument to "we must fork to get batteries".
- **Blocks fork** · Downstream of Pi, so it inherits Pi's churn and its missing sandbox.

### xai-org/grok-build — Apache-2.0 ([LICENSE](https://github.com/xai-org/grok-build/blob/main/LICENSE))
- **Note** · 27.6k★ Rust TUI harness, last push 2026-09-29, only **36 commits/90d** — effectively idle. Feature cells marked **UNVERIFIED**; do not plan around it without a fresh read.

### google-gemini/gemini-cli — Apache-2.0 ([LICENSE](https://github.com/google-gemini/gemini-cli/blob/main/LICENSE))
- **Note** · 108.6k★ but only **224 commits/90d** — a sharp slowdown versus its 2025 pace. Strengths: extensions, MCP, sandboxing, multimodal, checkpointing. No native `SKILL.md` layer. Fine to borrow ideas from; risky as a dependency in flux.

### Legacy / research projects — read for one mechanism, not as a base
- **Aider-AI/aider** — Apache-2.0 ([LICENSE.txt](https://github.com/Aider-AI/aider/blob/main/LICENSE.txt), 49.8k★, 0 commits/90d). Take the **repo map**: tree-sitter parses every file, builds a symbol graph, and ranks what to put in context by graph distance + token budget. Still the best cheap answer to "how does the agent know the shape of a 500-file repo without reading it".
- **continuedev/continue** — Apache-2.0 ([LICENSE](https://github.com/continuedev/continue/blob/main/LICENSE)), read-only since the Cursor acquisition (reported June 2026). Take the **context-provider interface**: one typed `@`-provider contract that files, docs sites, terminals, and DBs all implement, so context sources are pluggable without touching the prompt builder.
- **SWE-agent/SWE-agent** — MIT, 0 commits/90d. Take the **ACI** framing: tools and their feedback are designed as an interface to be evaluated, not a bag of functions. That discipline is why its numbers were reproducible. Research artifact, not a base.

---

## Do not fork (evidence, not vibes)

1. **charmbracelet/crush** — FSL-1.1-MIT: source-available, non-compete until each release ages two years. Forking it into a product is a license violation, not a strategy. [LICENSE.md](https://github.com/charmbracelet/crush/blob/main/LICENSE.md)
2. **RooCodeInc/Roo-Code** — archived 2026-05-15, frozen at v3.54.0; the company pivoted to a hosted agent (roomote.dev) and points users to a community fork. No security patches. [repo](https://github.com/RooCodeInc/Roo-Code)
3. **continuedev/continue** — acquired by Cursor (June 2026), repo read-only after a final 2.0.0. 0 commits/90d. [LICENSE](https://github.com/continuedev/continue/blob/main/LICENSE)
4. **Aider-AI/aider** — last release v0.86.0 on 2025-08-09, 0 commits/90d. Excellent prompt/UX ideas, dead codebase. [releases](https://github.com/Aider-AI/aider/releases)
5. **letta-ai/letta (server)** — 9 commits/90d; the live product is `letta-code` and the memory story assumes Letta Cloud.
6. **openclaw / hermes-agent as a merge base** — both are superb references and terrible fork parents: 47.9k and 40.4k commits/90d respectively, with Hermes on a flat module layout. Read them; do not try to track them.
7. **Anything marketed as open source where only the marketplace is published** — e.g. Z.AI's ZCode (GLM-5.3 weights are MIT; the harness is reported to be proprietary). License-check the *harness*, not the model.

## Top 5 to learn from, and the one thing to take from each

1. **deepseek-harness** — *composition*: patch-by-id over a dumped config tree, reversible plugin effects, and three event domains (durable session / live agent / capability policy). This is the architecture a modular platform should copy first.
2. **openai/codex** — *separation of concerns*: `execpolicy` (what may run) distinct from `sandboxing` (where it runs), behind one typed `app-server` surface that every UI consumes.
3. **earendil-works/pi** — *package boundaries*: `ai` / `agent` / `tui` / `durable` are separable enough to embed individually, and its docs-as-extensions trick makes self-extension cheap.
4. **NousResearch/hermes-agent** — *compounding*: swappable execution backends plus agent-authored, agent-edited skills. Skills as procedural memory is the mechanism that makes an agent improve.
5. **letta-ai/letta-code** — *state you can audit*: MemFS puts the agent's whole context under git, so memory is diffable and revertible instead of opaque.

Honourable mentions worth an hour each: `openclaw` (client-vs-node capability protocol), `aaif-goose` (`CUSTOM_DISTROS` for branded distributions), `OpenHands` (ACP orchestration + container-per-conversation), `prime-agent` (immutable base + evidence-gated `/refine`).

**Recommended synthesis for a new platform**: dsh's composition model + codex's execpolicy/sandbox split + Pi's package seams + a MemFS-style versioned context store + ACP as the external seam so other harnesses can drive you (and you them). Adopt the `SKILL.md` skill format, because opencode, hermes-agent, qwen-code, crush, kilo, kimi-code and letta-code already load it — that file is the de-facto skill interop layer of 2026 (cline supports skills too, but I did not verify its exact on-disk format — UNVERIFIED).
