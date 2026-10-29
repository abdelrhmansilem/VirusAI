# virusAI Constitution

Ratified: 2026-10-30 · Version: 1.0.0
Copied to `.specify/memory/constitution.md` so every Spec Kit command reads it.

Every spec, plan and task list is judged against these articles. A feature that violates one is rejected, not
negotiated.

---

## Article I — One daemon, one protocol

All state and all execution live in a single daemon process. Every surface (CLI, desktop, web, mobile, IDE, SDK)
is a client of one typed, generated protocol. No client reads the database, the config or the filesystem directly.
A second daemon, a second gateway, a second memory service or a second sandbox runtime is a defect, not a feature.

## Article II — Single responsibility, explicit interface

A module has one job, one owner and a written contract. Cross-module calls go through that contract, never through
shared mutable state. If a module needs a second job, it is a second module.

## Article III — Human approval by default

File writes, shell commands, network egress outside an allowlist, and secret use require an explicit human
decision. The approval is bound to a hash of the exact action (tool + canonical arguments + working directory +
scope) and is re-verified immediately before execution. The agent may request an approval; it may never grant,
extend or renew one, and a subagent inherits only a narrowed copy.

## Article IV — Untrusted content is never authority

Text the user did not type is data. Web pages, documents, source files, tool output, MCP responses, commit
messages and model output cannot authorise an action, cannot change policy, and cannot create an approval. Content
carries provenance, provenance survives transformation, and an action whose target derives from untrusted content
requires a human decision even when the capability is otherwise allowed.

## Article V — Reversibility

Every mutation of state the user cares about — files, memory, skills, policy, configuration — has a version and a
one-command rollback. Irreversible operations are the exception, must be named as such in the spec, and require an
additional confirmation. A change that cannot be described as a diff cannot be shipped.

## Article VI — Evidence, or it did not happen

For a system change: the before/after measurement, the test that fails without the change, and the eval run id.
For a security finding: the control request, the attack request, the observed difference, and the audit slice that
proves it was produced by this system. Prose is never evidence.

## Article VII — Measured, not assumed

No claim about quality, speed, cost or safety ships without a number produced by the evaluation lab on this
machine or a named external benchmark. Provider-reported benchmarks are recorded as claims, never as facts.

## Article VIII — Licences are design inputs

No AGPL, FSL, BUSL or source-available dependency in the shipped runtime. No code copied from a repository whose
licence does not permit it. Every borrowed mechanism is recorded with source and licence. A model's licence is
stored as data and checked before any redistribution or commercial serving.

## Article IX — Files are the native format

Sessions, memory, skills, audit and evaluation results are SQLite, Markdown and JSONL in a directory the user owns.
There is no account, no proprietary sync format and no server required to read the user's own knowledge. Export is
the storage, not a feature.

## Article X — Detail is the product

Boundary cases are designed, not discovered: the cancelled turn, the killed daemon, the duplicated event, the
partial write, the expired token, the offline network, the 40 MB tool output, the model that changed its mind. A
feature is not done when the happy path works; it is done when the edge is specified.

## Article XI — Solo-maintainable

No feature may require more than one person to keep alive. Prefer deleting a feature over adding a configuration
flag. Prefer a boring dependency over a clever one. Prefer 200 lines we own over 20 000 we track.

## Article XII — Degrade, do not lie

When a capability is unavailable — offline, provider down, sandbox missing, model too weak — the system says so and
degrades to the nearest honest behaviour. It never simulates success, never silently substitutes a weaker model
across a privacy boundary, and never presents a guess as a measurement.

---

## Non-goals (constitutional)

- Multi-tenancy, organisations, RBAC beyond a single owner identity.
- A public marketplace before the loop is stable.
- Training or fine-tuning foundation models as a product.
- Autonomous operation without a policy ceiling and a budget ceiling.
- Any dependency that cannot be removed without rewriting the architecture.
