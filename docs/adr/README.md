# ADR log

One entry per irreversible or expensive-to-reverse decision. Format: **Context → Decision → Alternatives →
Consequences**. A decision that needs real debate gets promoted to its own file; until then it lives here.

| # | Decision | Status |
|---|---|---|
| 0001 | Modular monolith: one daemon, not microservices | accepted |
| 0002 | Thin clients over one typed, generated protocol | accepted |
| 0003 | TypeScript core; Rust only for sandbox/PTY glue | accepted |
| 0004 | Own model gateway, three wire protocols | accepted (contested) |
| 0005 | Local inference is a fallback tier, not the default | accepted |
| 0006 | Sandbox ladder; WSL2 containers as the security boundary | accepted |
| 0007 | Boring memory first: SQLite + Markdown + git | accepted |
| 0008 | Wasm plugins; SKILL.md is data, not code | accepted |
| 0009 | Loopback + explicit device pairing; no accounts | accepted |
| 0010 | Approvals bound to an action hash | accepted |
| 0011 | No upstream fork; mechanisms only | accepted |
| 0012 | Self-modification: immutable base, gated refinement | accepted |
| 0013 | Files on disk are the native data format | accepted |
| 0014 | The security/RE domain pack is the product differentiator | accepted |

---

## ADR-0001 — Modular monolith: one daemon, not microservices

**Context.** Eight subsystems with different concerns, one user, one machine, an 8 GB laptop.

**Decision.** A single daemon process hosting all subsystems as in-process modules with explicit interfaces. No
message broker, no service mesh, no separate memory/skills/eval services.

**Alternatives.** (a) microservices per module — rejected: eight failure domains and eight startup times for one
user; (b) library-only, no daemon — rejected: cannot serve five client surfaces or survive a terminal close.

**Consequences.** Module boundaries are enforced by lint rules and the protocol, not by the network. A runaway
module kills the daemon, so per-module budgets (tokens, RSS, CPU) are mandatory. Splitting a module later is
possible precisely because its interface already exists.

## ADR-0002 — Thin clients over one typed, generated protocol

**Context.** CLI now; desktop, web and mobile later. Five hand-written clients would be five divergent products.

**Decision.** One `protocol` package (OpenAPI + JSON Schema) with generated TS clients. Every surface — Ink CLI,
Tauri desktop, React web, mobile, ACP/IDE, SDK — consumes it. No surface may talk to the database or the filesystem
directly.

**Alternatives.** (a) shared library instead of a protocol — rejected: binds every client to the daemon's language
forever; (b) separate backends per surface — rejected: guaranteed drift.

**Consequences.** A protocol change is a codegen run and a version bump; clients can lag. The wire contract becomes
the most-reviewed file in the repo. A Rust daemon later is a substitution behind the same contract.

## ADR-0003 — TypeScript core; Rust only for sandbox/PTY glue

**Context.** Solo developer, 8 GB laptop, a two-year horizon, and a need for daily usability early.

**Decision.** TypeScript (Node 22) for the daemon core, gateway, tools, memory, skills and CLI. Rust binaries only
where the OS is the point: sandbox supervisor, PTY handling, optional launcher.

**Alternatives.** (a) Rust-first — better runtime, 3–5× slower to iterate solo, and the agent domain is
string-and-JSON work where Rust's advantages are small; (b) Python core — best ecosystem for ML, worst for
packaging a desktop/mobile client.

**Consequences.** Accept ~150–250 MB daemon RSS (budgeted). Benchmark P0-K1; if the daemon can't meet the startup
and RSS budgets, this ADR flips and the daemon becomes Rust before P1 ships.

## ADR-0004 — Own model gateway, three wire protocols *(contested)*

**Context.** The infrastructure research recommended LiteLLM as "the gateway". LiteLLM is Python, ships a proxy
process, and carries 100+ provider adapters.

**Decision.** Implement `model-gateway` in-process with three wire protocols (OpenAI chat-completions, OpenAI
responses, Anthropic messages) plus YAML provider recipes. LiteLLM remains an optional *server-tier* upstream and
the reference for exotic providers.

**Alternatives.** (a) embed LiteLLM — rejected: a Python runtime inside a desktop app, plus a second process to
supervise, for providers we don't use; (b) two gateways — rejected outright.

**Consequences.** We inherit the long-tail provider problem. Mitigation: recipes, not adapters; provider count is
explicitly not a feature. **This is the ADR most likely to be wrong** — the revisit trigger is "a provider you
actually need cannot be expressed as a recipe", and the escape hatch is pointing the gateway at a LiteLLM proxy.

## ADR-0005 — Local inference is a fallback tier, not the default

**Context.** The target laptop decodes ~5 tok/s on a 4B model (bandwidth math, `08-compute-strategy.md`).

**Decision.** Hosted open-weight APIs are the daily driver. Local models are a privacy/offline tier with a
narrower feature set, and the UI states which tier served each turn.

**Alternatives.** "Local-first" as marketed by every 2026 tool — rejected as dishonest on this hardware.

**Consequences.** The gateway, the privacy classes and the offline acceptance test exist from P1/P2, so the promise
is real when the hardware arrives. The plan never blocks on a GPU purchase.

## ADR-0006 — Sandbox ladder; WSL2 containers as the boundary

**Context.** Model-generated commands must run somewhere. Windows offers Job Objects and AppContainer; neither is a
security boundary against filesystem reads or egress.

**Decision.** Four tiers: dry-run → process (containment only) → rootless Podman in WSL2 (the default boundary) →
microVM (hostile binaries). A task declares its minimum tier; escalation is policy-gated.

**Alternatives.** (a) AppContainer/Sandbox — rejected: capability granting is unusable for real toolchains;
(b) E2B/Firecracker locally — rejected: needs Linux+KVM, no Windows path; (c) no sandbox, "we trust the model" —
not a design.

**Consequences.** WSL2 is a hard dependency on Windows (documented, checked by `virus doctor`). Container startup
(0.5–2 s) is added to command latency; the runtime keeps a warm pool for interactive work.

## ADR-0007 — Boring memory first: SQLite + Markdown + git

**Context.** Memory frameworks add a service, a truth-owner and a benchmark narrative; an independent 2026 test had
a folder of Markdown plus `grep` beating a published framework score.

**Decision.** SQLite (records + FTS5) and Markdown files under git as the only stores at P5. Vectors (LanceDB) only
after a measured recall failure on our own suite. Graphiti only after a measured contradiction failure.

**Alternatives.** mem0 / Letta / Zep / Qdrant on day one — all add a service and a schema we don't control.

**Consequences.** We must write our own extraction, dedupe and decay logic (~1 module, well understood). We get
`export = native format`, diffable memory, and a rollback story no framework gives us.

## ADR-0008 — Wasm plugins; SKILL.md is data, not code

**Context.** Third-party extensions from the internet, on a machine that holds credentials.

**Decision.** Executable extensions are wasm modules with declared, granted capabilities. Skills are `SKILL.md`
markdown + referenced resources; they orchestrate existing tools and cannot add capabilities.

**Alternatives.** In-process JS plugins (the 2026 norm) — rejected: that is RCE with a friendly API.

**Consequences.** Plugin authors pay a wasm toolchain cost. Skills remain trivially shareable and reviewable, and
the existing ~130-skill corpus imports without a port.

## ADR-0009 — Loopback + explicit device pairing; no accounts

**Context.** One user, several devices, later a home server.

**Decision.** Bind to loopback. Any remote access requires `--listen` + TLS + an explicit pairing flow that issues
a device token with declared capabilities. No user accounts, no passwords, no OAuth provider of our own.

**Alternatives.** A login system ("just in case") — rejected: it is a security liability with one user.

**Consequences.** Multi-device is a pairing UX problem, not an auth problem. Revocation is per device and instant.

## ADR-0010 — Approvals bound to an action hash

**Context.** The cheapest attack on an agent is not a jailbreak; it is getting a human to approve A while the
system executes B.

**Decision.** An approval is a lease over `hash(tool, canonical args, cwd, env subset, scope)`. The runtime
recomputes the hash immediately before execution; mismatch means re-ask. The agent can request, never grant.

**Alternatives.** Approving a natural-language description — rejected: unenforceable and trivially swapped.

**Consequences.** Approvals are slightly noisier (different args = new prompt). This is the single most important
control in the system and it is non-negotiable.

## ADR-0011 — No upstream fork; mechanisms only

**Context.** The best candidate bases push 17k–48k commits per 90 days; three attractive projects are archived,
acquired or FSL-licensed.

**Decision.** Reimplement mechanisms in our own structure. Track no upstream branch. Licence decisions per
mechanism, recorded in `07-reuse-and-licensing.md`.

**Alternatives.** Fork opencode / deepseek-harness / Hermes and rebrand — rejected: unmergeable within a month, and
the parts we actually need are a few hundred lines of concept, not a codebase.

**Consequences.** Slower at first (we write the loop). Faster forever after (we understand every line, and no
upstream can break us). Requires discipline: every "borrow" is documented.

## ADR-0012 — Self-modification: immutable base, gated refinement

**Context.** The product promise includes an agent that writes and improves its own skills.

**Decision.** A fixed immutable core (policy, invariants, sandbox ladder, audit format, loop control flow) that no
agent action can touch, and a refineable layer (skills, memory, prompt fragments, project notes) that changes only
through static gate → eval gate → git commit → observation → auto-demote.

**Alternatives.** Full self-modification (the "self-evolving agent" pitch) — rejected: unbounded failure with no
rollback; no self-modification at all — rejected: gives up the compounding advantage.

**Consequences.** The agent can get better at tasks but cannot weaken its own guardrails. Every promoted change has
an eval run id and a revert path.

## ADR-0013 — Files on disk are the native data format

**Context.** "Independence from companies" is meaningless if the knowledge is trapped in a proprietary store.

**Decision.** Sessions, memory, skills, audit and eval results are SQLite + Markdown + JSONL in `$VIRUS_HOME`,
readable and exportable without the app. There is no cloud account and no proprietary sync format.

**Alternatives.** A hosted backend — rejected: it recreates the dependency the project exists to escape.

**Consequences.** Sync between devices must be solved later (append-only log + Lamport seq). Schema migrations are
our job forever. Backups are `cp -r`.

## ADR-0014 — The security/RE domain pack is the product differentiator

**Context.** Every harness does coding. Almost none does scoped hunting with evidence, triage gates and target
memory — because the authors don't hunt.

**Decision.** P7 (scope lock, recon connectors, RE connectors, evidence model, triage gates, report export) is a
first-class phase, not a skill pack bolted on later. It is the reason to build this instead of using an existing
harness.

**Alternatives.** Be a better general coding agent — rejected: competing with 200k-star projects on their turf.

**Consequences.** The domain gets its own eval suite (S5) and its own acceptance criteria. Generic features that
don't serve hunting are deprioritised when budgets collide.
