# virusAI

A personal, modular, self-hostable AI agent platform — built for one user first, designed to survive
the day the big providers get expensive, restricted, or disappear.

Codename: `virus` · Owner: Abdelrhman Silem (`virusboda`) · Status: **planning / dossier phase**

---

## Why this exists

Every capable agent today is somebody else's product. The skills, the memory, the permissions and the
session state all live inside a vendor's process, and the thing that actually improves over time — your
working knowledge — is either trapped or thrown away.

virusAI is the opposite arrangement:

- **The loop is mine.** Model providers are interchangeable adapters, not the architecture.
- **The knowledge compounds.** Sessions, decisions, tool outcomes and skills are durable, searchable, versioned.
- **The policy is explicit.** What the agent may read, write, execute and send is declared, enforced, and audited —
  not implied by a vendor's defaults.
- **Nothing is a fork.** We take mechanisms, not repositories. Every borrowed idea is written down with its source
  and its licence (`docs/07-reuse-and-licensing.md`).

## Scope of the build

Not a chatbot wrapper. A platform with a daemon, a typed protocol, thin clients, and six subsystems that
each have one job:

`agent-core` · `model-gateway` · `tool-runtime` · `policy-engine` · `memory-service` · `skill-registry`
plus `mcp-manager`, `plugin-host`, `connectors`, `scheduler`, `eval-lab`, `workspace`.

## Read in this order

| # | Document | What it answers |
|---|---|---|
| 00 | [Vision & scope](docs/00-vision-and-scope.md) | what this is, what it refuses to be, how success is measured |
| 01 | [Architecture](docs/01-architecture.md) | the daemon, the protocol, the six layers, the core contracts |
| 02 | [Modules](docs/02-modules.md) | every module: responsibility, contract, failure mode, phase |
| 03 | [Security & policy](docs/03-security-and-policy.md) | threat model of the agent itself, approval gates, sandbox ladder |
| 04 | [Memory & learning](docs/04-memory-and-learning.md) | five memory types, the self-improvement loop, anti-poisoning |
| 05 | [Evaluation lab](docs/05-evaluation.md) | the numbers that decide whether a change ships |
| 06 | [Roadmap](docs/06-roadmap.md) | phases P0→P10, exit criteria, honest effort estimates |
| 07 | [Reuse & licensing](docs/07-reuse-and-licensing.md) | what we take from which project, and what we must not touch |
| 08 | [Compute strategy](docs/08-compute-strategy.md) | why an 8 GB laptop cannot be the model tier, and the four-tier plan |
| 09 | [Decisions](docs/adr/) | the ADR log — every irreversible call, with the alternative that lost |
| 10 | [Spec Kit handoff](docs/10-spec-kit-handoff.md) | how this plan becomes specs, tasks and accepted changes |

Research inputs (verified against primary sources on 2026-10-30, not from memory):

- [Agent harness landscape](docs/research/01-agent-harnesses.md) — 24 harnesses, licences + activity + what to steal
- [Infrastructure blocks](docs/research/02-infrastructure.md) — runtimes, gateways, memory, sandboxes, evals, app shells
- [Model shortlist](docs/research/03-models.md) — open-weight roster, licences that bite, hardware floors

## Non-negotiables

1. **Approval by default.** File writes, shell commands and network egress outside an allowlist require an explicit
   human decision, bound to the exact action (hash), not to a description of it.
2. **Reversibility.** Every skill, policy and memory mutation is a versioned commit with a one-command rollback.
3. **Untrusted input is never authority.** Web pages, source files, PDFs, MCP responses and tool output can inform;
   they can never authorise.
4. **One process per responsibility.** No second gateway, no second memory service, no third sandbox runtime.
5. **No silent capability growth.** A tool, skill, MCP server or connector that gains a new permission is a new
   review, not an update.

## Status

Nothing is implemented yet. This repository currently contains the research dossier and the master plan.
Implementation starts at Phase P0 and every phase is specified through Spec Kit before code is written.
