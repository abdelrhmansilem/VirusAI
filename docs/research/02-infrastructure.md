# Infrastructure Blocks for a Self-Hostable AI Agent Platform

**Date:** 2026-10-30 · **Scope:** CLI + desktop + web + mobile shell around a model gateway, tool runtime, memory service, skill registry, MCP manager, plugin host, scheduler, eval lab.
**Method:** license/language/activity pulled live from GitHub API + PyPI/npm registries on 2026-10-30; capability claims cross-checked against vendor docs and 2026 comparisons. Items marked **UNVERIFIED** are inference, not measurement.
**Integration cost:** S < 1 day · M 2–5 days · L 1–3 weeks · XL > 1 month.

---

## 0. Hardware baseline — read this before category A

The target box is an **i7-4700MQ (4c/8t Haswell, 2013), 7.9 GB RAM, DDR3-1600 (~25 GB/s peak)**. Decode is memory-bandwidth-bound, so `tok/s ≈ effective_bw / model_bytes`. At a realistic ~60 % efficiency (~15 GB/s), the ceiling is arithmetic, not tuning:

| Model (Q4_K_M) | Weights | +KV @32k | Fits 8 GB? | Est. ceiling (i7-4700MQ) | Reality |
|---|---|---|---|---|---|
| 1.5–2 B | ~1.2 GB | ~1.5 GB | yes | 12–20 tok/s | usable for classification/routing |
| **4 B** | ~2.6 GB | ~3.5 GB | yes | **5–8 tok/s** | tolerable for one-shot, painful in an agent loop |
| 8 B | ~5.0 GB | ~6.5 GB | no — swaps to HDD | 2–4 tok/s | unusable |
| 14 B | ~9 GB | ~11 GB | no | — | impossible |
| 30 B (MoE or dense) | ~18 GB | ~20 GB | no | — | impossible |

**Punchline:** a 2 000-token agent turn at 6 tok/s is **~5.5 minutes**. CPU-only local inference is a *demo/offline-fallback* path on this machine, never the default. Design the gateway so local is one provider among many, not the centre of gravity. (Ceiling estimate: UNVERIFIED — derived from bandwidth math, not benchmarked on this unit.)

---

## A. Model runtimes / inference servers

| Runtime | License | Lang | Maturity | Tool-calls | Structured out | Prefix cache | Spec decode | Unique edge |
|---|---|---|---|---|---|---|---|---|
| **vLLM** `vllm-project/vllm` | Apache-2.0 | Python | Production | ✅ many parsers | ✅ xgrammar/outlines | ✅ APC (default) | ✅ n-gram, EAGLE, draft, Medusa | Highest-throughput batched serving; widest model + quant coverage |
| **SGLang** `sgl-project/sglang` | Apache-2.0 | Python | Production | ✅ | ✅ | ✅ RadixAttention (origin) | ✅ EAGLE-2/3 | Best multi-turn agent prefix reuse; RadixAttention + compressed FSM |
| **llama.cpp** `ggml-org/llama.cpp` | MIT | C/C++ | Production | ✅ (`--jinja`) | ✅ GBNF / JSON schema | ✅ prompt cache, `--cache-reuse` | ✅ draft model, lookahead | Runs everywhere incl. CPU/AVX2; one binary, zero deps |
| **Ollama** `ollama/ollama` | MIT | Go | Production | ✅ | ✅ `format` schema | ⚠️ implicit KV reuse only | ⚠️ limited | Best DX; model registry, auto GPU/CPU split |
| **LM Studio** `lmstudio-ai/lms` | Proprietary (free) | TS/Electron | Production | ✅ | ✅ | ⚠️ automatic | ❌ | Best GUI + easy OpenAI-compatible server; closed source |
| **Jan** `janhq/jan` | Apache-2.0 | Rust/TS | Beta→Prod | ✅ | ✅ | ⚠️ | ⚠️ | Fully offline ChatGPT-alike; embeddable app shell |
| **LocalAI** `mudler/LocalAI` | MIT | Go | Production | ✅ | ✅ | ⚠️ backend-dependent | ⚠️ | Multi-modal (LLM/TTS/STT/image) behind one OpenAI API |
| **mistral.rs** `EricLBuehler/mistral.rs` | MIT | Rust | Beta | ✅ | ✅ | ✅ paged attn | ✅ | Rust-native, embeddable as a **library** — no sidecar process |
| **MLX / mlx-lm** `ml-explore/mlx-lm` | MIT | C++/Python | Production (Apple only) | ✅ | ⚠️ | ⚠️ | ✅ draft models | Only serious path for Apple Silicon + on-device iOS |
| **TensorRT-LLM** `NVIDIA/TensorRT-LLM` | Apache-2.0 | Python/C++ | Production (NVIDIA only) | ✅ | ✅ | ✅ | ✅ | Fastest on NVIDIA; engine build per model/GPU = heavy ops |
| **exllamav2** `turboderp-org/exllamav2` | MIT | Python/CUDA | **Maintenance** (last commit 2026-03) | ❌ | ⚠️ | ✅ | ✅ | Fast single-user NVIDIA consumer inference; no real batching |

| Runtime | Integration | Verdict |
|---|---|---|
| vLLM 0.32.0 | M — OpenAI-compatible server; ship as optional Docker profile | **Adopt** (server tier) |
| SGLang 0.5.22 | M — same API shape; pick *one* of vLLM/SGLang, not both | **Adopt** if long agent contexts dominate |
| llama.cpp | M — `llama-server` speaks OpenAI; ship binary per platform | **Adopt** (local/CPU tier) |
| Ollama | S — `ollama serve` + done | **Adopt** as the *user-facing* local option |
| LM Studio | S — user installs it, you just point at `:1234` | **Study-only** (can't bundle) |
| Jan | L — it's an app, not a library | **Avoid** — competes with your product |
| LocalAI | M | **Adapt** only if you need bundled TTS/STT |
| mistral.rs | L — Rust lib, but young API surface | **Adapt** if your core is Rust and you want in-process |
| MLX | M — macOS-only code path | **Adopt** behind a platform flag, not on the critical path |
| TensorRT-LLM | XL | **Avoid** for solo dev — engine builds will eat your week |
| exllamav2 | M | **Avoid** — stale, CUDA-only, no batching |

---

## B. Model gateway / routing

| Gateway | License | Lang | Maturity | Unique edge | Integration | Verdict |
|---|---|---|---|---|---|---|
| **LiteLLM** `BerriAI/litellm` 1.106.6 | MIT (except `enterprise/`) | Python + Rust core | Production, released daily | 100+ providers, virtual keys, spend tracking, fallbacks, Redis cache, rate limits — in one proxy | M | **Adopt** — this *is* your gateway |
| **Bifrost** `maximhq/bifrost` | Apache-2.0 | Go | Production, very active | LLM **+ MCP** gateway in one binary, semantic cache, ~11 µs overhead claim | M | **Adopt** if you want a Go single-binary and MCP governance in the same hop |
| **Portkey Gateway** `Portkey-AI/gateway` | MIT | TypeScript | Slowing (last push 2026-05) | Guardrails library, 1 600+ providers, mature config DSL | M | **Adapt** — good guardrail ideas; 5-month gap is a warning |
| **OpenRouter** | Proprietary SaaS | — | Production | One key → 300+ models, automatic failover, BYOK | S | **Study-only** as gateway; use as *a provider* behind LiteLLM |
| **Cloudflare AI Gateway** | Proprietary SaaS | — | Production | Free caching/rate-limit/logging at the edge | S | **Study-only** — violates self-host requirement |
| **RouteLLM** `lm-sys/RouteLLM` | Apache-2.0 | Python | **Abandoned** (last commit 2024-08) | Learned cost/quality routers, published matrix-factorization results | M | **Study-only** — read the paper, don't ship the code |
| **vLLM Semantic Router** `vllm-project/semantic-router` | Open source | Go/Rust | Beta (v0.4, 2026) | Classifies each request with a small local model, routes by cost/privacy/latency policy | L | **Study-only** — a second brain to operate; revisit at v1.0 |
| Aurelio `semantic-router` | MIT | Python | Production | Fast embedding-based intent routing, no LLM call | S | **Adapt** — the cheap 90 % version of per-task routing |

**Key call:** LiteLLM already gives unified OpenAI API + fallback + cost ledger + cache + rate limits. Adding a second gateway is a second failure domain for zero new capability. Per-task routing = LiteLLM **model groups** + a `routing_strategy` (`cost-based-routing` / `latency-based-routing`), not a separate router service.

---

## C. Memory / RAG

| Project | License | Lang | Maturity | Memory types | Unique edge | Cost | Verdict |
|---|---|---|---|---|---|---|---|
| **mem0** 2.2.1 | Apache-2.0 | Python | Production | semantic + episodic (+ optional graph via Neo4j) | LLM-extracted facts with add/update/delete reconciliation; drop-in | 1 LLM call per write | **Adopt** for preference/semantic memory |
| **Letta** 0.34.12 | Apache-2.0 | Python/TS | Production | core / archival / recall (explicit) | The *only* clean tiered-memory model: editable blocks + self-editing + sleep-time consolidation | Server you must run | **Adapt** — steal the block model, don't adopt the server |
| **Graphiti** `getzep/graphiti` | Apache-2.0 | Python | Production, very active | temporal KG (bi-temporal edges) | **Edge invalidation** = real contradiction handling with valid-at/invalid-at | Needs Neo4j/FalkorDB/Kuzu + LLM per ingest | **Adopt** if temporal correctness matters |
| Zep (server) | Proprietary since 2025 | — | CE **deprecated 2025-04** | — | Was the packaged Graphiti | — | **Avoid** — the self-host path is gone |
| **Honcho** 2.0.0 | **AGPL-3.0** | Python | Beta | peer/relationship ("theory of mind") | Models *the user*, not just facts; dialectic query API | Moderate | **Study-only** — AGPL will infect a closed product |
| **Cognee** 1.6.6 | Apache-2.0 | Python | Production | graph + vector + ontology | ECL pipelines, typed ontology, temporal extraction | Heavy pipeline | **Adapt** — powerful, but 3 services for a solo app |
| **txtai** 9.14.0 | Apache-2.0 | Python | Production | embeddings + graph + SQL | All-in-one, embedded (SQLite/FAISS), no server | Low | **Adopt** for the embedded-first path |
| **sqlite-vec** 0.1.9 | Apache-2.0 / MIT | C | **Stalled** (last release 2026-03, still 0.1.x) | vectors in SQLite | Zero-ops, single file, runs anywhere incl. mobile | Free | **Adopt** < 100 k vectors — brute-force scan only |
| **Qdrant** 1.20.0 client | Apache-2.0 | Rust | Production | vectors + payload filters | Best filtered/hybrid search; strong snapshots | Separate process | **Adopt** only if you already run services |
| **LanceDB** 0.41.0 | Apache-2.0 | Rust | Production, very active | vectors + columnar | Embedded, versioned datasets, fast ANN, no server | Low | **Adopt** — best embedded primary |
| **Chroma** 1.5.9 | Apache-2.0 | Rust core | Production but slowing (last release 2026-05) | vectors + metadata | Simplest API for prototypes | Low | **Adapt** — fine now, watch cadence |
| **pgvector** | PostgreSQL | C | Production | vectors in Postgres | One database for everything; transactional with your app data | Full Postgres | **Adopt** only if Postgres is already there |

**The finding that should change your design:** published memory benchmarks (LoCoMo, LongMemEval) are vendor-self-reported and contested — a **plain folder of text files + `grep` beat Letta's published LoCoMo score (74.0 % vs 68.5 %)** in an independent 2026 test.

**Recommendation:** ship **markdown files + SQLite FTS5** as the procedural/episodic store on day one. Add LanceDB (vectors) when you can measure recall@k on your *own* transcripts. Add Graphiti only when a user actually complains "it forgot that X changed." Forgetting/decay: implement as an explicit `last_used_at` + importance score in your own schema — no framework does decay in a way you'd want to inherit.

---

## D. Sandboxed code execution (Windows 11 + WSL2, single user)

| Option | License | Runtime | Maturity | Isolation strength | Windows reality | Integration | Verdict |
|---|---|---|---|---|---|---|---|
| **microsandbox** v0.7.11 | Apache-2.0 | Rust (libkrun) | Beta, very active | microVM (hardware) | **Native Windows via WHP** — ships `libkrunfw-windows-x86_64.dll`; also Linux KVM, macOS | M | **Adopt** — best local microVM story on Win11 |
| **E2B** | Apache-2.0 | Python/TS SDK, Firecracker | Production (hosted) | microVM | Self-host needs Linux + KVM; no Windows path | XL | **Avoid** locally; **study** the API shape |
| **Daytona** | **Closed source since 2026-06**, repo archived, was AGPL-3.0 | Go | **Dead as OSS** | microVM | Cloud only | XL | **Avoid** — you'd build on a vendor's private core |
| **gVisor** | Apache-2.0 | Go | Production (Google) | user-space kernel (syscall interposition) | Linux only; needs `runsc` + containerd | XL | **Study-only** |
| **Firecracker** | Apache-2.0 | Rust | Production (AWS) | microVM | Linux + KVM only | XL | **Study-only** — a building block, not a product |
| **Podman / Docker rootless** | Apache-2.0 | Go | Production | namespaces + cgroups + seccomp + userns | Via WSL2 (`podman machine`) — well trodden | M | **Adopt** — the pragmatic default |
| **bubblewrap** | LGPL-2.0 | C | Mature | unprivileged namespaces + bind mounts | Works inside WSL2; not on Windows host | S | **Adopt** as the inner wrapper |
| **landlock** | Linux LSM (kernel ≥5.13) | C | Production (ABI v6) | path-based FS allowlist, unprivileged, stackable | Inside WSL2 only | S | **Adopt** — the cheapest real FS boundary |
| **seccomp-bpf** | Kernel | C | Production | syscall allowlist | Inside WSL2 | S | **Adopt** — pair with landlock |
| **Windows Job Objects** | OS API | Win32 | Mature | resource caps + kill-on-close | Native | M | **Adapt** — containment only, **not a security boundary** |
| **AppContainer** | OS API | Win32 | Mature | integrity-level sandbox, capability-based | Native, but painful file/network grants | L | **Study-only** |
| **wasmtime** | Apache-2.0 (LLVM exception) | Rust | Production | capability-based, no ambient authority, ~ms start | Native on Windows | M | **Adopt for the plugin host only** |
| **Pyodide** | MPL-2.0 | WASM | Production | inherits wasm | Native | M | **Avoid** for tool execution — 5–20× slower, no native pkgs, no subprocess |

**Realistic architecture for Windows 11 + WSL2:**
1. **Default sandbox:** one rootless container per task in WSL2 — `--network=none --read-only --tmpfs /work --cap-drop=ALL --security-opt no-new-privileges --pids-limit 256 --memory 2g`. Cross-platform, reproducible, cheap.
2. **Inside the container:** `bwrap` + `landlock` + `seccomp` for defence in depth if the workload is genuinely hostile.
3. **When you need a real VM boundary:** microsandbox (WHP). Budget ~300–500 MB per microVM + boot time — on 8 GB that is *one* at a time.
4. **Never** execute model-generated code as a Windows process with Job Objects and call it sandboxed. Job Objects limit resources; they do not stop `%APPDATA%` reads or outbound HTTPS.
5. **WASM is for plugins, not for code exec.** Plugins are your code, small, and benefit from capability isolation with no OS dependency.

---

## E. Evaluation

| Benchmark / tool | License | Lang | Maturity | Best for | Unique edge | Verdict |
|---|---|---|---|---|---|---|
| **promptfoo** 0.125.1 | MIT | TS/Node | Production | **(c) tool-calling reliability**, prompt/agent regression | YAML suite + assertions on tool-call *trajectories*, CI-native, redteam built in | **Adopt** |
| **inspect_ai** 0.3.286 | MIT | Python | Production (UK AISI) | **(b) security agents**, custom evals | Rigorous sample/solver/scorer model, Docker-sandboxed samples, best log viewer | **Adopt** |
| **lm-evaluation-harness** | MIT | Python | Production | academic capability checks | 100s of standardised tasks | **Study-only** — not agentic |
| **SWE-bench / Verified** | MIT | Python | Production, **saturated** | — | Historic reference point | **Avoid as a target** — top score ~97 %; zero discrimination |
| **SWE-bench Pro** (Scale) | Research license | Python | Production | **(a) coding agents** | 1 865 tasks / 41 repos, contamination-resistant | **Adopt** as external reference |
| **Terminal-Bench** (now `harbor-framework/terminal-bench`, 4.0; 2.1 = 89 tasks) | Apache-2.0 | Python | Production, active | **(a) CLI/coding agents** | Real containerised terminal tasks; Harbor runner; evolving task set | **Adopt** — closest to what you're building |
| **BountyBench** (`EnvCommons/BountyBench`) | Research | Python | Beta | **(b) bug-bounty agents** | 40 real bounties ($10–$30 485), 25 repos, Detect/Exploit/Patch × info levels | **Adopt** — the only dollar-denominated security eval |
| **Cybench** | Apache-2.0 | Python/HTML | Active | (b) CTF-style | 40 tasks from 4 competitions, sub-task scoring | **Adopt** (secondary) |
| **CVE-Bench** (`uiuc-kang-lab/cve-bench`) | Research | Python | Beta | (b) web vulns | 40 real CVEs in runnable web apps | **Adopt** for web-specific |
| **CyberGym** | Apache-2.0 | Python | Active | (b) at scale | 7 512 real OSS vulnerabilities, PoC reproduction | **Study-only** — heavy |
| **AutoPenBench** | Research | Python | Beta | (b) pentest workflow | 33 tasks, basic → real CVE, reproducible harness | **Study-only** |
| **AgentBench** | Apache-2.0 | Python | Slowing (last push 2026-02) | general agent ability | 8 environments, ICLR'24 | **Study-only** |
| **tau-bench** (`sierra-research/tau-bench`) | MIT | Python | Stable | **(c) tool-calling + policy adherence** | `pass^k` reliability across repeated trials — catches flaky tool use | **Adopt** |

**(d) Memory quality: no trustworthy public benchmark exists.** LoCoMo and LongMemEval are self-reported by vendors and were beaten by a `grep` baseline. Build a 50-case eval from your own agent transcripts (query → expected fact → expected *absence* of stale fact) and keep it in `promptfoo`. That is worth more than any leaderboard.

**Minimum viable eval lab for a solo dev:** `promptfoo` for every skill/tool contract (runs in CI in < 2 min, no Docker) → `tau-bench` subset for tool reliability → **one** Terminal-Bench task set for the coding agent → your own memory suite. Inspect_ai only when you start publishing security-agent numbers.

---

## F. App shells — CLI + desktop + web + iOS + Android

| Shell | License | Lang | Maturity | Platforms | Unique edge | Cost | Verdict |
|---|---|---|---|---|---|---|---|
| **Tauri 2** 2.12.4 | Apache-2.0 / MIT | Rust + system webview | Production | Win/mac/Linux **+ iOS/Android** | ~5 MB bundles, low RAM, one project → 5 targets, capability-scoped IPC | L (Rust + per-platform plugins) | **Adopt** |
| **Electron** | MIT | Node + Chromium | Production | Desktop only | Best ecosystem, DevTools, no webview variance | M | **Avoid here** — 150 MB + 300 MB RAM per window on an 8 GB box |
| **React Native / Expo** | MIT | TS/React Native | Production | iOS/Android/web | Largest mobile ecosystem, OTA updates (EAS) | M | **Adopt** if Tauri mobile stalls |
| **Flutter** | BSD-3-Clause | Dart | Production | all 6 | Pixel-identical UI everywhere, best desktop+mobile consistency | L (new language, no code share with web) | **Adapt** — only if you commit to Dart |
| **Kotlin Multiplatform** | Apache-2.0 | Kotlin | Production | Android/iOS/desktop/web(wasm) | Shares *logic* not UI; best native feel on Android | XL | **Avoid** — wrong shape for a web-first product |
| **.NET MAUI** | MIT | C# | Production, weakest momentum | all | Azure/MS integration | L | **Avoid** |
| **clap** + **ratatui** | MIT / Apache-2.0 | Rust | Production | CLI/TUI | Best arg parsing + best TUI; compiles to one static binary | M | **Adopt** if the daemon is Rust |
| **Ink** 8.0.0 | MIT | TS/React | Production | CLI/TUI | React components in the terminal; shares code with your web UI | S | **Adopt** — right answer for a TS core |
| **bubbletea** | MIT | Go | Production | CLI/TUI | Elm architecture, single binary, tiny | M | **Adapt** only if the daemon is Go |

**The architecture that actually gets you 5 platforms for the price of 2:**

```
┌ CLI (Ink)  ┐ ┌ Desktop (Tauri) ┐ ┌ Web (same React) ┐ ┌ Mobile (Tauri/Expo) ┐
└────────────┴─┴─────────────────┴─┴──────────────────┴─┴─────────────────────┘
                    │  HTTP + WebSocket, one protocol
        ┌───────────▼────────────────────────────────────┐
        │  agentd — one local daemon (Rust or Node)      │
        │  gateway · tool runtime · memory · skills ·    │
        │  MCP manager · plugin host (wasm) · scheduler  │
        └────────────────────────────────────────────────┘
```

Shells are **thin clients**; all state, scheduling and tool execution live in `agentd`. This is the single highest-leverage decision in the whole document: it converts "5 apps" into "1 backend + 2 UIs (web/desktop shared React, mobile shared React) + 1 terminal client." Mobile over Tauri 2 reuses the exact same React bundle as web.

---

## Recommended stack

| Layer | Pick | Version | Why |
|---|---|---|---|
| Local inference | **llama.cpp** (`llama-server`) shipped as a sidecar | latest build | One binary, CPU/AVX2, OpenAI API, GBNF |
| Local UX | **Ollama** as optional user-installed backend | latest | Users already have it; zero integration |
| Server inference | **vLLM** (Docker profile) | 0.32.0 | Batched, APC, tool parsers |
| Gateway | **LiteLLM** proxy | 1.106.6 | Unified API + fallback + cost ledger + cache + limits in one process |
| Embedded vectors | **LanceDB** | 0.41.0 | No server, versioned, active |
| Small/local vectors | **sqlite-vec** | 0.1.9 | < 100 k vectors, mobile-safe |
| Structured memory | **Your own SQLite schema** + Markdown + FTS5 | — | Measured to beat frameworks; zero lock-in |
| Temporal memory (later) | **Graphiti** | latest | Only real bi-temporal contradiction handling |
| Sandbox default | **rootless Podman in WSL2** + bwrap/landlock/seccomp | — | Cheap, reproducible, cross-platform |
| Sandbox hard mode | **microsandbox** | 0.7.11 | Native Windows WHP microVMs |
| Plugin host | **wasmtime** | latest | Capability isolation for your own plugins |
| Eval (tools/regression) | **promptfoo** | 0.125.1 | CI, trajectory assertions |
| Eval (coding agent) | **Terminal-Bench via Harbor** | 4.0 / 2.1 tasks | Matches the product |
| Eval (security agent) | **BountyBench** + **CVE-Bench** | latest | Dollar impact + real CVEs |
| Eval (memory) | **your own 50-case suite** | — | No trustworthy public option |
| Desktop + mobile | **Tauri 2** | 2.12.4 | 5 targets, 5 MB, shared React |
| CLI | **Ink** | 8.0.0 | Shares the TS core; React mental model |
| Language | **TypeScript core** + **Rust** for daemon/sandbox glue | — | Maximises shared logic; Rust only where it pays |

---

## Traps — things that look good and will hurt a solo developer

1. **Daytona.** Repo archived, closed source since June 2026, was AGPL before that. Any tutorial recommending it is pre-pivot. You would build on a vendor's private core.
2. **Zep Community Edition.** Deprecated April 2025; the "self-host Zep" path no longer exists. Only Graphiti is open — and it needs a graph database you now operate.
3. **Honcho's AGPL-3.0.** Fine for a personal tool, poison for a product. Same check applies to any memory/gateway dependency: read the license *before* the architecture.
4. **RouteLLM.** Last commit August 2024. The paper is still the best thing written on learned routing; the repo is a museum.
5. **exllamav2.** Last commit March 2026, CUDA-only, single-user by design. It will not be there when you need a fix.
6. **Running local models as the default path on 8 GB / Haswell.** ~6 tok/s means a 5-minute agent turn. Local is a privacy mode, not a daily driver.
7. **Building a memory framework before measuring one.** A folder of text files plus `grep` beat Letta's published LoCoMo score. Ship the boring version, measure, then upgrade.
8. **sqlite-vec past ~100 k vectors.** Still 0.1.x, brute-force scan only, last release March 2026. Great until it isn't, and there is no graceful degradation.
9. **SWE-bench Verified as your eval target.** Top score is ~97 %. It cannot tell your 4 B local model from a frontier API on anything that matters to you.
10. **Framework-per-category.** Five memory systems, two gateways, three sandbox runtimes = five failure domains and no time left to build the product. One process per responsibility, hard limit.
11. **Electron on this hardware.** 150 MB install and several hundred MB RSS per window, on 8 GB with an HDD pagefile. Tauri exists precisely to avoid this.
12. **Self-hosting E2B or Firecracker on Windows.** Both need Linux + KVM. There is no Windows path, and WSL2's nested-virtualisation story is not one you want to debug at 2 a.m.
13. **Tauri mobile for v1.** Tauri 2's mobile targets work but native-plugin coverage is thin. Ship desktop + web first; add mobile once the daemon protocol has stopped changing.
14. **Multi-agent orchestration before single-agent reliability.** Measure `pass^k` on tau-bench with one agent first. Most "orchestration" is compensation for a flaky tool contract.
15. **Chroma for a long-lived product.** Last release May 2026 while LanceDB/Qdrant ship weekly. Fine to prototype, risky to depend on.
16. **Job Objects / AppContainer as "sandboxing."** They cap resources; they do not stop filesystem reads or egress. Calling that a sandbox is how you ship a supply-chain incident.

---

## Sources

**Licenses & activity** — live GitHub API + registries, 2026-10-30:
`github.com/vllm-project/vllm` · `github.com/sgl-project/sglang` · `github.com/ggml-org/llama.cpp` · `github.com/ollama/ollama` · `github.com/janhq/jan` · `github.com/mudler/LocalAI` · `github.com/EricLBuehler/mistral.rs` · `github.com/ml-explore/mlx-lm` · `github.com/NVIDIA/TensorRT-LLM` · `github.com/turboderp-org/exllamav2` · `github.com/BerriAI/litellm` (LICENSE: MIT except `enterprise/`) · `github.com/Portkey-AI/gateway` · `github.com/maximhq/bifrost` · `github.com/lm-sys/RouteLLM` · `github.com/vllm-project/semantic-router` · `github.com/mem0ai/mem0` · `github.com/letta-ai/letta` · `github.com/getzep/graphiti` · `github.com/plastic-labs/honcho` · `github.com/topoteretes/cognee` · `github.com/neuml/txtai` · `github.com/asg017/sqlite-vec` · `github.com/qdrant/qdrant` · `github.com/lancedb/lancedb` · `github.com/chroma-core/chroma` · `github.com/pgvector/pgvector` · `github.com/e2b-dev/E2B` · `github.com/daytonaio/daytona` · `github.com/microsandbox/microsandbox` · `github.com/google/gvisor` · `github.com/firecracker-microvm/firecracker` · `github.com/containers/podman` · `github.com/bytecodealliance/wasmtime` · `github.com/pyodide/pyodide` · `github.com/promptfoo/promptfoo` · `github.com/UKGovernmentBEIS/inspect_ai` · `github.com/EleutherAI/lm-evaluation-harness` · `github.com/SWE-bench/SWE-bench` · `github.com/harbor-framework/terminal-bench` · `github.com/sierra-research/tau-bench` · `github.com/EnvCommons/BountyBench` · `github.com/andyzorigin/cybench` · `github.com/sunblaze-ucb/cybergym` · `github.com/uiuc-kang-lab/cve-bench` · `github.com/THUDM/AgentBench` · `github.com/tauri-apps/tauri` · `github.com/electron/electron` · `github.com/expo/expo` · `github.com/flutter/flutter` · `github.com/JetBrains/compose-multiplatform` · `github.com/dotnet/maui`

**Version pins** — PyPI/npm JSON API, 2026-10-30: `pypi.org/pypi/{litellm,mem0ai,chromadb,qdrant-client,lancedb,sqlite-vec,inspect-ai,vllm,sglang,mlx-lm,exllamav2,letta,cognee,txtai}/json` · `registry.npmjs.org/{promptfoo,@tauri-apps/cli,ink}/latest`

**Daytona closed-source pivot:** `daytona.io/dotfiles/updates/daytona-is-going-closed-source` · `github.com/daytonaio/daytona` ("no longer maintained… as of June 2026")
**Zep CE deprecation:** `getzep.com/blog/announcing-a-new-direction-for-zeps-open-source-strategy/`
**Memory-benchmark critique (grep > Letta on LoCoMo):** `pub.towardsai.net/mem0-vs-zep-vs-letta-a-folder-of-text-files-shouldnt-beat-the-61k-star-memory-layer-9d7e65c5799c`
**SWE-bench saturation (~97 % Verified):** `vals.ai/benchmarks/swebench` · `swebench.com/verified.html`
**SWE-bench Pro (1 865 tasks / 41 repos):** `labs.scale.com/leaderboard/swe_bench_pro_public_v2` · `morphllm.com/swe-bench-pro`
**Terminal-Bench 2.x/4.0 (89-task 2.x set, Harbor runner):** `tbench.ai` · `github.com/harbor-framework/terminal-bench` · `artificialanalysis.ai/evaluations/terminalbench-2-1`
**BountyBench (40 bounties, $10–$30 485, 25 repos):** `arxiv.org/pdf/2505.15216` · `github.com/EnvCommons/BountyBench`
**Gateway comparisons 2026:** `northflank.com/blog/best-open-source-ai-gateways` · `concentrate.ai/blog/the-9-best-llm-gateways-in-2026-grouped-by-the-job-they-do` · `getmaxim.ai/articles/top-5-llm-gateways-for-2026-a-comprehensive-comparison`
**vLLM capabilities:** `github.com/vllm-project/vllm/blob/main/docs/features/tool_calling.md`, `.../structured_outputs.md`
**microsandbox platform matrix (Windows WHP / Linux KVM / macOS):** `github.com/microsandbox/microsandbox` README + v0.7.11 release assets
**CPU tok/s field reports (8 GB class):** `reddit.com/r/LocalLLaMA/comments/1p90zzi` · `promptquorum.com/local-llms/fastest-local-llms-low-end-pcs`
**Tauri 2 platform + size claims:** `v2.tauri.app` · `tech-insider.org/tauri-vs-electron-2026`
