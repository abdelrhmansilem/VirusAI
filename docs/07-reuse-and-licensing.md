# 07 — Reuse & licensing register

**Policy: we take mechanisms, not repositories.** No upstream is a base we track. Every borrowed idea is written
down here with its source and licence, so provenance is never ambiguous later — and so a licence problem is found
at design time instead of at distribution time.

Definitions: **adopt** = dependency we ship · **adapt** = we reimplement the mechanism, concept only ·
**study** = read for ideas, no code · **avoid** = licensed or architecturally unfit, do not copy.

## 1. Harnesses — what we take and where it lands

| Source | Licence | Mechanism we take | Lands in | Verdict |
|---|---|---|---|---|
| `deepseek-ai/deepseek-harness` | MIT | patch-by-id over a dumped config tree; reversible plugin registrations (effects unwind); three event domains (session/agent/capability) | `daemon` profiles/patches, `core` event bus, `policy` capability events | **adapt** |
| `OpenHands/OpenHands` | MIT | ACP as the universal external seam; one isolated environment per conversation | `daemon` ACP surface, `sandbox-runner` unit of isolation | **adapt** |
| `anomalyco/opencode` | MIT | generated-protocol discipline: one `protocol` package + codegen so every surface is a client, not a fork; `SKILL.md` loading | `protocol`, codegen, CLI/desktop/web all clients | **adapt** |
| `NousResearch/hermes-agent` | MIT | skill self-authoring as procedural memory; swappable execution backends behind one tool interface | `skill-registry` synthesis, `sandbox-runner` backend interface | **adapt** (do not fork: 40k commits/90d) |
| `openai/codex` | Apache-2.0 | `execpolicy` (what may run) separated from `sandboxing` (where it runs); typed app-server surface; `thread-store` | `policy-engine` command allowlist vs `sandbox-runner`; `daemon` API | **adapt** |
| `earendil-works/pi` | MIT | package seams `ai` / `agent` / `tui` / `durable`; docs the agent reads to extend itself | monorepo layout; `docs/` self-extension guide | **adapt** |
| `letta-ai/letta-code` | Apache-2.0 | MemFS: all agent context under git, diffable and revertible | `memory` git-backed stores | **adapt** |
| `moonshotai/kimi-code` | MIT | trust level surfaced at install time for skills/MCP/plugins | `skills` + `mcp` install UX | **adapt** |
| `PrimeIntellect-ai/prime-agent` | MIT | immutable base + refine-able state, evidence-gated `/refine` | learning loop gates (`04` §7) | **adapt** |
| `openclaw/openclaw` | MIT | client-vs-node split with **declared capabilities** | device pairing, mobile/desktop nodes (`P10`) | **adapt** |
| `aaif-goose/goose` | Apache-2.0 | `CUSTOM_DISTROS`: first-class branded preconfigured distribution | packaging (`P9`) | **study** |
| `QwenLM/qwen-code` | Apache-2.0 | worktree-per-task isolation + agent teams | `tool-runtime` git worktree tasks | **adapt** |
| `Kilo-Org/kilocode` | MIT | vendor features as sibling packages beside an upstream core (stay mergeable) | monorepo convention | **study** |
| `Aider-AI/aider` | Apache-2.0 | repo-map: tree-sitter symbol graph ranked by graph distance + token budget | `workspace` index | **adapt** (repo is dead; take the idea only) |
| `continuedev/continue` | Apache-2.0 | one typed `@`-provider context contract | `workspace`/`connectors` context providers | **adapt** (repo read-only since acquisition) |
| `SWE-agent/SWE-agent` | MIT | ACI framing: tools and their feedback are an interface to be evaluated | `tool-runtime` design reviews | **study** |
| `charmbracelet/crush` | **FSL-1.1-MIT** | per-tool allowlist CLI grammar (UX idea only) | CLI approval grammar | **avoid code — source-available, non-compete** |
| `RooCodeInc/Roo-Code` · `google-gemini/gemini-cli` · `xai-org/grok-build` | Apache-2.0 | nothing unique | — | **avoid** (archived / slowing / idle) |

## 2. Infrastructure — pinned picks

| Layer | Pick | Licence | Why | Alternative rejected |
|---|---|---|---|---|
| Local inference | **llama.cpp** (`llama-server`) sidecar | MIT | one binary, CPU/AVX2, OpenAI API, GBNF grammars | LocalAI (heavier, multi-modal we don't need at first) |
| Local UX | **Ollama** detection | MIT | users already have it; zero integration | Jan (it's an app, competes with us) |
| Server inference (P10) | **vLLM** | Apache-2.0 | batched, prefix cache, tool parsers | SGLang (pick one, not both), TensorRT-LLM (ops burden) |
| Gateway | **own `model-gateway`** + YAML recipes; **LiteLLM** optional as a server-tier upstream | MIT | see ADR-0004 | LiteLLM as a mandatory embedded service (Python runtime inside a desktop app) |
| Structured store | **SQLite** + FTS5 + Markdown + git | public domain / MIT | measured to beat memory frameworks; zero lock-in | mem0 / Letta server / Zep (all add a service and a truth-owner) |
| Vectors (later) | **LanceDB** (primary), `sqlite-vec` (< 100k) | Apache-2.0 | embedded, versioned, active | Chroma (slowing), Qdrant (extra process), pgvector (needs Postgres) |
| Temporal memory (later) | **Graphiti** | Apache-2.0 | only real bi-temporal contradiction handling | Zep CE (deprecated, self-host path gone) |
| Sandbox default | **rootless Podman in WSL2** + bwrap/landlock/seccomp | Apache-2.0 / LGPL / kernel | cheap, reproducible, real boundary | E2B + Firecracker (need Linux+KVM, no Windows path), Daytona (closed-source since 2026-06) |
| Sandbox hard mode | **microsandbox** (WHP) | Apache-2.0 | native Windows microVM | gVisor (Linux only, XL integration) |
| Plugin host | **wasmtime** | Apache-2.0 (LLVM exception) | capability isolation, no ambient authority | in-process JS plugins (RCE) |
| Eval (tools/regression) | **promptfoo** | MIT | YAML suites, trajectory assertions, CI-native | — |
| Eval (security/research) | **inspect_ai** | MIT | rigorous sample/solver/scorer, sandboxed samples | — |
| Eval (coding) | **Terminal-Bench** via Harbor | Apache-2.0 | closest public proxy to our product | SWE-bench Verified (saturated ~97%) |
| Eval (security agent) | **BountyBench**, **CVE-Bench** | research licences | dollar-denominated + real CVEs | Cybench (secondary), CyberGym (too heavy) |
| Desktop + mobile | **Tauri 2** | Apache-2.0 / MIT | 5 targets, ~5 MB, one React bundle | Electron (150 MB + RSS on an 8 GB box) |
| CLI | **Ink** | MIT | shares the TS core and mental model | ratatui (only if the daemon becomes Rust) |
| Protocol codegen | OpenAPI/JSON-Schema → TS client | MIT | one contract, many clients | hand-written clients |

## 3. Model licence register (short form)

Full detail with source URLs: `docs/research/03-models.md` §5.

| Model family | Licence | What actually restricts us |
|---|---|---|
| DeepSeek V4 / V4.1 | **MIT** | nothing material |
| GLM 5.2 | **MIT** | nothing material |
| GLM 5.3 | Custom GLM-5.3 | MaaS operator > $10 B/yr revenue needs a discretionary Z.AI security review — irrelevant at our scale, but record it |
| Kimi K2.6/K2.7 | Modified MIT | UI attribution above 100 M MAU or $20 M monthly revenue |
| Kimi K3 | Kimi K3 licence | signed agreement above $20 M/yr MaaS revenue |
| MiniMax M3 line | MiniMax Community | non-commercial by default; commercial needs attribution; > $20 M/yr needs written authorisation (covers fine-tunes) |
| Qwen3.8-27B, Qwen3.6-35B-A3B, Granite, Gemma 4 | **Apache-2.0** | nothing material — **this is why they are the local default** |
| Qwen3.8-Flash-Next | Qwen Community 1.0 | a separate commercial licence if you run a MaaS / "AI work assistant" |
| OpenMDW-1.1 (Laguna, Nemotron, MiMo?) | OpenMDW-1.1 | permissive + patent-termination clause; redistribute licence + notices |
| LFM Open 1.0 | LFM Open | free below $10 M annual revenue |
| FLUX.2 klein **9B** | Non-commercial | do not ship; the 4B is Apache-2.0 |
| Llama family | Llama licence | excluded: 700 M MAU clause + naming + no-training-on-outputs |

**Rule:** a model may be *used* under any licence; it may only be *redistributed or served commercially* after the
licence is recorded here with the exact trigger clause. The gateway stores the licence id per model so the
"can I ship this?" question is answered by data, not memory.

## 4. Dependency policy

- Allowed by default: **MIT, Apache-2.0, BSD, ISC, public domain, OpenMDW-1.1**.
- Allowed with a recorded exception: **MPL-2.0** (file-level copyleft), **LGPL** (dynamic link only, e.g. bwrap).
- Forbidden in the shipped product: **AGPL-3.0** (e.g. Honcho) and **FSL/BUSL/source-available** (e.g. crush),
  and anything with a "non-compete" clause.
- Dev-only tools (benchmarks with research licences) never enter the runtime dependency graph; they live in
  `eval/` with their licence file alongside.
- `pnpm licenses` + `cargo-deny` in CI; SBOM per release; any new dependency with a postinstall script is a review.

## 5. Provenance discipline (how we avoid a clean-room mess)

1. Every ADR that borrows a mechanism names the source repo, its licence, and the file/commit read.
2. We reimplement in our own structure and naming; we do not paste code from a repo we are not licensed to copy
   (all "adapt" rows above are concept-level only).
3. A `NOTICE` file aggregates the licences of shipped dependencies; generated at release, not by hand.
4. If a borrowed mechanism ends up looking like a line-for-line port, that is a bug: rewrite it or change the
   licence decision explicitly in the ADR.
