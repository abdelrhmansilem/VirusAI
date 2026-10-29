# 00 — Vision & scope

Date: 2026-10-30 · Status: accepted as planning baseline

## 1. The thesis in one paragraph

A capable agent is not a model. It is a **loop** plus a **memory** plus a **tool surface** plus a **policy**.
Models are the only part you cannot own, and they are also the part that changes every quarter. Therefore:
own the other four, keep the model behind a narrow adapter, and the system survives every provider shock,
price change and model generation. The compounding asset is not the weights — it is the accumulated
procedural knowledge (skills), the accumulated context (memory) and the accumulated trust (policy + audit).

## 2. Who this is for

**Primary user: one person — a security researcher and software engineer.** Every design decision is
optimised for that, not for teams. Multi-user, tenancy and RBAC are explicitly deferred (P10+), because
designing for a fictional team is how solo projects die.

The user's actual jobs, in priority order:

| # | Job | Why the current tools fail at it |
|---|---|---|
| J1 | Hunt bugs: recon → surface mapping → exploit → evidence → triage → report | Agents forget the engagement, cannot hold a scope lock, and produce prose instead of request/response evidence |
| J2 | Read and audit code, and reverse APKs / binaries | Context dies between sessions; no persistent per-target knowledge; tool integration is bolted on |
| J3 | Build software (features, fixes, refactors, tests) | Harnesses are good at this already — this is the baseline, not the differentiator |
| J4 | Research: multi-source, cited, reproducible | Web research is a bolt-on, sources are not preserved, claims are not verified |
| J5 | Personal assistant: schedule, documents, media, recurring tasks | Lives in a different app from the work, so context never accumulates |

## 3. What virusAI refuses to be

- **Not a model.** We do not train foundation models. We may later fine-tune small ones (LoRA) on our own traces
  as an optimisation, never as the product.
- **Not a fork.** No repository is adopted as the base and tracked upstream. We reimplement mechanisms.
  (Rationale: the three best candidates push 17k–48k commits per 90 days; a fork would be unmergeable within a month.)
- **Not a marketplace-first product.** Skills are local-first and versioned in git; a registry comes after the loop works.
- **Not multi-tenant.** One user, one daemon, one machine, until the daemon protocol is frozen.
- **Not "autonomous".** The agent proposes; the policy engine disposes. Autonomy is a permission scope the user grants
  per task, not a property of the system.

## 4. What "independence" legitimately means

The user's goal — "when AI gets expensive or restricted, I still have mine" — is achievable, but not in the way it is
usually imagined. Splitting the claim:

| Claim | Verdict | Reality |
|---|---|---|
| **Code independence** — the harness keeps working if a vendor changes terms | ✅ achievable | This repo. MIT/Apache-only dependencies, no proprietary runtime required to start |
| **Provider independence** — swap model or vendor in one config change | ✅ achievable | Gateway + capability registry + eval lab |
| **Data independence** — every session, memory, skill and audit record is a file you own | ✅ achievable | SQLite + Markdown + git; export is the native format, not a feature |
| **Capability independence** — keep working at the same quality with zero external API | ⚠️ partial | A 4B local model on this laptop is an *offline fallback*, not a daily driver (see `08-compute-strategy.md`) |
| **Frontier independence** — self-host GPT-class quality on owned hardware | ❌ not solo-realistic | The models that matter are 0.3–2.8 T parameters; serving GLM-5.3 needs ~8×H200 class. Reframing this as a hardware-purchase goal is the single fastest way to waste two years |

**Therefore the stated goal is restated as:** *the system never depends on one company's continued goodwill, and can
degrade to a weaker model without losing its knowledge, its workflows or its safety properties.* That is real
sovereignty for an individual. The rest is a datacentre budget.

## 5. Design principles (ordered — later ones yield to earlier ones)

1. **Survive.** No feature is worth a design that cannot be maintained by one person in 10 hours a week.
2. **Reversible.** Every mutation has a version and a rollback. Irreversible operations are the exception and need a gate.
3. **One owner per responsibility.** Two gateways = two lies about cost. Two memory stores = two truths.
4. **Protocol before implementation.** Shells talk to the daemon through one typed contract; the daemon can be rewritten
   without touching a client. This is what makes a later Rust rewrite possible.
5. **Evidence over assertion.** For a security finding *and* for a system change: control vs attack, before vs after,
   measured, replayable.
6. **Untrusted by default.** Any text the user did not type is data, never instruction.
7. **Boring store, clever index.** Plain files and SQLite first; vector/graph layers only once a measured problem exists.
8. **The model is a dependency, not an identity.** No prompt, skill or protocol may assume a specific vendor's format.
9. **Latency is a feature on a slow machine.** Stream, cache, precompute, never block the UI on a model call.
10. **Detail is the product.** Apple's lesson is not polish — it is that the boundary cases are designed, not discovered.

## 6. Success criteria

Measured on the user's own work, not on a leaderboard.

**v1 is a success if, after Phase P6:**

- 80% of a normal working day's agent interaction happens inside virusAI instead of the current harness.
- A new engagement can be resumed after a week with full context in under 60 seconds.
- Zero reported findings leave the system without a control-vs-attack evidence pair attached.
- Every skill change has a recorded eval delta and a rollback commit.
- A provider outage or price change is absorbed by a config edit, with no code change.
- The daemon idles under 200 MB RSS and 1% CPU on the target laptop.

**v1 is a failure if:** it becomes a second job that produces fewer findings than the tool it replaced.
That failure mode is the default outcome for projects of this shape, so the roadmap is built around shipping a
usable daily driver at P1 rather than a complete platform at P9.

## 7. What is deliberately out of scope for v1

- Multi-user, org tenancy, SSO, RBAC beyond a single owner identity.
- A public skill marketplace (export/import of a git repo is enough).
- Mobile apps (thin client only, after the protocol freezes).
- Self-hosted training of large models; any fine-tuning beyond LoRA on a rented GPU.
- Video generation and real-time voice (adapters are stubbed, not built).
- Windows-native sandboxing as a security boundary (WSL2 containers only — see ADR-0006).
