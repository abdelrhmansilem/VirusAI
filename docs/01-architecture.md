# 01 — Architecture

Status: proposed baseline (see `adr/ADR-0001` … `ADR-0012`)

## 1. One picture

```
┌────────────────────────────── SURFACES (thin clients) ───────────────────────────────┐
│  CLI (Ink)      Desktop (Tauri 2)      Web (same React app)      Mobile (thin)       │
│  ACP / IDE      HTTP API consumers     SDK (TS, Python later)    webhooks / chat      │
└───────────────────────────────────┬─────────────────────────────────────────────────┘
                                    │  one typed protocol: HTTP REST + SSE, WS for duplex
                                    │  generated client, no hand-written glue
┌───────────────────────────────────▼─────────────────────────────────────────────────┐
│                                   virusd  (daemon)                                  │
│                                                                                     │
│  ┌─ kernel ───────────────────────────────────────────────────────────────────────┐  │
│  │ session-service   agent-core (loop)   model-gateway   tool-runtime            │  │
│  │ policy-engine     event-bus           capability-registry                     │  │
│  └───────────────────────────────────────────────────────────────────────────────┘  │
│  ┌─ services ─────────────────────────────────────────────────────────────────────┐  │
│  │ memory-service  skill-registry  mcp-manager  plugin-host  connectors          │  │
│  │ scheduler       eval-lab        workspace    multimodal    research           │  │
│  └───────────────────────────────────────────────────────────────────────────────┘  │
│  ┌─ substrate ────────────────────────────────────────────────────────────────────┐  │
│  │ sandbox-runner   secret-broker   audit-log   storage (SQLite + files)         │  │
│  │ process/pty      net-egress proxy   content-provenance   update/rollback      │  │
│  └───────────────────────────────────────────────────────────────────────────────┘  │
└───────────────────────────────────┬─────────────────────────────────────────────────┘
                                    │
        ┌───────────────────────────┼────────────────────────────┐
        ▼                           ▼                            ▼
  OpenAI-compatible          Anthropic-compatible         Local runtimes
  (most providers)           (messages API)               llama.cpp / Ollama
                                                           (optional LiteLLM as
                                                            a server-tier upstream)
```

The single highest-leverage decision in this document is that **everything above the daemon is a client**.
Five platforms cost one backend + two UIs + one terminal client, and the daemon can be reimplemented in another
language later without any surface noticing (`ADR-0002`).

## 2. The daemon

Responsibilities: session state, the agent loop, model calls, tool execution, policy decisions, persistence,
scheduling, and streaming events. It owns **all** state. Clients are stateless views.

Rules:

1. A client may not execute a tool directly. It sends an intent; the daemon decides and executes.
2. A client may not read a secret. It can trigger an action that uses one, inside the broker's scope.
3. Every mutation arrives as a command with an idempotency key; the daemon emits events.
4. The daemon is restartable mid-turn: the session event log is the source of truth, model history is derived.
5. Exactly one daemon per user home. Additional instances are clients or refuse to start (lockfile + PID handshake).

Transport: REST for commands and queries, SSE for the event stream, WebSocket only where duplex is genuinely
required (interactive terminal, live approval prompts, voice). Bind to loopback by default; a `--listen` flag
with TLS is required for anything else, and pairing is an explicit action (`ADR-0009`).

## 3. Three event domains

Borrowed from `deepseek-harness` because it is the cleanest separation found in the survey
(`docs/research/01-agent-harnesses.md` §deepseek-harness).

| Domain | Lifetime | Persisted | Examples |
|---|---|---|---|
| **session** | durable, append-only | yes | `turn.started`, `message.created`, `tool.result`, `approval.granted`, `file.changed` |
| **agent** | live, in-memory, waterfall | no | `model.delta`, `reasoning.delta`, `tool.progress`, `context.compacting` |
| **capability** | declarative, attached to a call | yes (as policy) | `fs.read`, `fs.write`, `net.fetch`, `proc.spawn`, `secret.use` |

The rule that makes this worth copying: **a session event is never rewritten.** Compaction, summarisation and
memory extraction *append*. That is what makes replay, audit and rollback possible, and it is what stops the
"the model's memory says X but the log says Y" class of bug.

Capability events are the policy seam: before a tool runs, the runtime asks the policy engine whether the
capability is granted for this call; the answer and its rule id are appended to the session log.

## 4. Core contracts

These are the five interfaces every module is written against. They are the spec-kit inputs; exact types come
from `specs/001-core-protocol/spec.md`.

```ts
// A model the gateway can call. Capability descriptors are data, not code paths.
interface ModelProvider {
  id: string;                       // "deepseek", "zai", "qwen", "local-llama", "litellm"
  list(): Promise<ModelDescriptor[]>;
  complete(req: CompletionRequest, signal: AbortSignal): AsyncIterable<ModelEvent>;
  //  ModelEvent = delta | reasoning | tool_call | usage | error
}

interface ModelDescriptor {
  id: string; ctx: number; modalities: ("text"|"image"|"audio"|"video")[];
  tools: "native" | "prompted" | "none"; reasoning: boolean;
  price?: { in: number; out: number; cacheRead?: number };   // per 1M tokens, for the cost ledger
  quirks: Quirk[];                  // e.g. "no parallel tool calls", "needs tool_choice=none on first turn"
}

interface Tool {
  name: string; description: string; inputSchema: JSONSchema;
  capabilities: Capability[];       // what this tool *would* need; policy decides per call
  run(args: unknown, ctx: ToolContext): Promise<ToolResult>;   // ctx: sandbox, fs scope, secrets, abort
  preview?(args: unknown): Promise<ActionPreview>;             // shown to the human before approval
}

interface Skill {
  id: string; version: SemVer; description: string; whenToUse: string;
  body: string;                     // SKILL.md content (agentskills.io compatible)
  resources: ResourceRef[];         // scripts, references, templates
  provenance: { origin: "authored"|"imported"|"synthesized"; source?: string; trust: TrustLevel };
  eval?: { suite: string; score: number; delta: number };
}

interface PolicyDecision {
  effect: "allow" | "deny" | "ask";
  ruleId: string; reason: string;
  constraints?: { pathPrefix?: string; hostAllowlist?: string[]; ttlMs?: number; maxBytes?: number };
}
```

Two deliberate choices:

- **`Skill` is `SKILL.md`, not a plugin.** The 2026 de-facto interop format. opencode, hermes-agent, qwen-code,
  crush, kilo, kimi-code and letta-code all read it; importing the user's existing ~130 skills is therefore a
  copy, not a port. Executable capability lives in tools/plugins, never in a skill.
- **`Tool.capabilities` is declarative and checked per call.** A tool does not "have" filesystem access; a call
  is granted an `fs.read` capability for a path prefix, for a TTL, and the grant is logged. This is the difference
  between a permission system and a settings page.

## 5. Turn lifecycle

```
client: POST /v1/sessions/{id}/turns { input, attachments, scope? }
  │
  ├─ 1. session-service appends turn.started, resolves context window budget
  ├─ 2. context-assembler builds the prompt: system + policy summary + memory recall
  │       + skill index (descriptions only) + tool schemas (filtered by policy) + history (compacted)
  ├─ 3. model-gateway selects provider by (task class, capability needs, budget, health)
  ├─ 4. agent-core streams ModelEvents → session log + SSE to client
  ├─ 5. on tool_call: tool-runtime → policy-engine → [allow | deny | ask]
  │        ask → approval.requested → SSE → client UI → POST /approvals/{id} (bound to action hash)
  ├─ 6. tool executes inside sandbox-runner, output labelled with provenance
  ├─ 7. loop until model stops calling tools, budget exhausted, or turn cancelled
  └─ 8. turn.finished → memory extraction (async) → eval capture (async) → skill suggestion (async)
```

Steps 8 is where the system compounds. It is asynchronous by design: the user never waits for learning.

## 6. Composition model (how features are added without patching the core)

Borrowed from `deepseek-harness`: a dumpable config tree + patches that target row ids + registrations that
unwind on unload.

```
profile        = web | headless | sdk | acp        (ordered boot layers)
bundles        = named sets of plugins + config rows (e.g. "security-pack", "coding-pack")
virus.patch.yml= user/org overrides, addressed by row id
--patch        = one-shot overlay for a session
virus --dump-config  → prints the resolved tree, which is the only supported input to a patch
```

Consequences we care about:

- A domain pack (security, RE, research) is a **bundle**, not a fork.
- Disabling a capability is removing a row, not commenting out code.
- Every plugin registration returns a disposer; unload is exact, so hot-reload cannot leak tools or listeners.
- Third-party extension never requires vendoring the core — the mechanism that actually makes "modular" true.

## 7. Storage layout (everything is a file the user can read)

```
$VIRUS_HOME/
  config.yml               # resolved config (never secrets)
  .env                     # secrets only, chmod 600, never read by a tool
  state.db                 # SQLite: sessions index, turns, messages, tool runs, costs, FTS5
  memory/
    profile.md             # declared user facts (only what the user approved to keep)
    projects/<slug>.md     # per-project memory: decisions, structure, gotchas
    sessions/YYYY-MM/*.md  # distilled session summaries
    quarantine/            # memory proposed from untrusted content, awaiting approval
  skills/<id>/SKILL.md     # git-backed; every change is a commit with provenance
  skills/.git/             # rollback = git revert; export = git clone
  mcp/servers.yml          # declared servers + capability grants + trust level
  plugins/                 # wasm packages, signed; manifest declares capabilities
  sandbox/                 # ephemeral work dirs, wiped per task
  audit/YYYY-MM.jsonl      # hash-chained append-only log of every capability decision
  logs/                    # operational, rotated, never used as evidence
  eval/                    # suites, runs, baselines, comparisons
  cache/                   # model responses keyed by prompt hash (opt-in per provider)
```

Why not a vector database on day one: the 2026 independent test where a folder of Markdown plus `grep` beat a
published memory framework's LoCoMo score (`docs/research/02-infrastructure.md` §C). Vectors arrive when a
measured recall problem exists, not before (`ADR-0007`).

## 8. Deployment topologies

| Topology | When | Shape |
|---|---|---|
| **Local single** (v1) | now | daemon + CLI on the laptop, providers over the internet |
| **Local + remote brain** | P6 | same, but a rented GPU runs vLLM; the gateway treats it as one more provider |
| **Home server** | P8+ | daemon on a always-on box; laptop and phone are clients over Tailscale |
| **Multi-device** | P9 | pairing + capability-scoped tokens; no user accounts, just devices |
| **Federated providers** | P10 | the daemon can also *serve* an OpenAI-compatible endpoint to other tools — the "make my own provider" goal |

## 9. Package map (monorepo)

```
packages/
  protocol/        typed wire contract + codegen (the only thing clients import)
  core/            kernel: session, loop, event bus, capability registry
  model-gateway/   providers, capability probing, routing, cost ledger, caching
  tool-runtime/    tool definitions, sandbox dispatch, provenance labelling
  policy/          rules, evaluation, approval binding, audit chain
  memory/          recall, extraction, contradiction detection, export
  skills/          SKILL.md parse/validate/install/version/eval-gate
  mcp/             client manager, server trust, tool allowlisting
  plugins/         wasm host, manifests, signatures
  connectors/      github, git, filesystem, browser, jadx, ghidra, nuclei, notion
  scheduler/       cron + event triggers, catch-up semantics
  eval/            runners for promptfoo/inspect/terminal-bench adapters, custom suites
  daemon/          the process: wiring, profiles, patches, lifecycle
  cli/             Ink TUI + non-interactive mode (the daily driver from P1)
  ui/              React app shared by web and desktop
  sdk/             thin TS client generated from protocol
```

Language: **TypeScript for everything except** `tool-runtime/sandbox` and (optionally) the terminal PTY, which are
Rust binaries invoked as subprocesses. Revisit in P7 with measurements; the protocol boundary makes the rewrite a
substitution, not a rearchitecture (`ADR-0003`).

## 10. What this architecture refuses

- A message queue, a microservice mesh, or Kubernetes. One process, one SQLite, one user.
- A plugin API that executes arbitrary in-process code (JS plugins are RCE with extra steps — `ADR-0008`).
- Any design where a tool can read the daemon's own config, secrets file, or audit log.
- Any design where "the model decided" is an acceptable audit record.
