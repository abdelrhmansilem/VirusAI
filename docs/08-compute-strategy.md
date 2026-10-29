# 08 — Compute strategy

The uncomfortable arithmetic first, then the plan that follows from it.

## 1. Why this laptop cannot be the model tier

Decode speed is bounded by memory bandwidth: `tok/s ≈ effective_bandwidth / model_size_in_GB`. The target machine
is an i7-4700MQ (Haswell, 2013) with DDR3-1600 dual-channel — about 25 GB/s peak, ~15 GB/s effective.

| Model at Q4 | Weights | Fits in 7.9 GB? | Ceiling | A 2 000-token answer takes |
|---|---|---|---|---|
| 3 B (Granite 4.2) | 2.24 GB | yes | 5–7 tok/s | ~5–6 min |
| 4 B (Qwen3.5-4B) | 2.74 GB | yes | 4–6 tok/s | ~6–8 min |
| 8 B | ~5.0 GB | swaps to disk | 2–4 tok/s | unusable |
| 27 B | ~20 GB | no | — | — |

A 4 000-token agent prompt also costs 2–4 minutes of prefill. This is not an agent loop; it is an offline
fallback. Any plan that assumes "we'll just run it locally" is a plan to spend two years waiting for tokens.

**Conclusion:** local inference is a *privacy mode* and a *disaster-recovery mode*, never the daily driver on this
hardware. The architecture treats it as one provider among many (`ADR-0005`).

## 2. The four tiers

| Tier | What | Cost | When it becomes the default |
|---|---|---|---|
| **T0 — laptop CPU** | llama.cpp sidecar + Ollama detection, 3–4 B models, ≤ 8k context, single-shot tasks (classify, extract, summarise, embed, rerank, STT) | $0 | offline/private tasks only, always available |
| **T1 — hosted APIs** (now) | DeepSeek V4.1-Flash, GLM-5.3-Flash, Qwen3.8, Kimi K2.7, plus the free tiers already on this box | pay-per-token; a heavy month is single-digit dollars at current open-model pricing | **the daily driver from P1** |
| **T2 — rented GPU** (P6–P8) | vLLM on a 24–48 GB card serving Qwen3.8-27B (FP8 ~28 GB) or Qwen3.6-35B-A3B (Q4 ~22 GB) | ~$0.4–1.2 / GPU-hour, or ~$150–400/month dedicated | when privacy or volume justifies it; always-on only if it replaces more than it costs |
| **T3 — owned workstation** (2027+, optional) | one 24–48 GB GPU box at home | $2–4k one-off + electricity | only after a year of measured usage proves the pattern |

**What is not a tier:** self-hosting GLM-5.3 / Kimi K3 / DeepSeek V4-Pro (0.5–2.8 T parameters, 8×H200 class).
That is a datacentre, not a personal setup. The correct relationship with those models is *use their weights via a
provider you can switch away from*, which is exactly what the gateway exists for.

## 3. The cost model that decides the tier

Cost per agent turn ≈ `(input_tokens × price_in + output_tokens × price_out)`. An agent turn is input-heavy:
15–40k input tokens and 500–2 000 output tokens is normal, because every turn re-sends context.

At current open-model API pricing (DeepSeek V4.1-Flash class: ~$0.14 / 1M in, ~$0.28 / 1M out):

- 1 000 turns/month × 30k input + 1k output ≈ 30 M in + 1 M out ≈ **$4.50/month**.
- Caching, compaction and routing typically cut this by half again.

That number is the reason the plan does not buy hardware early: at this scale, a rented GPU is 30–100× more
expensive than the API, and it buys privacy you don't need yet and latency you won't notice.

**Upgrade triggers for T2 (write them down, respect them):**

1. Monthly hosted spend > $40 for two consecutive months, **or**
2. A real privacy constraint (client data that must not leave the machine) appears in the work, **or**
3. Offline operation becomes a requirement (travel, outage, policy), **or**
4. Latency on a specific recurring task becomes the bottleneck and a local 27B genuinely fixes it.

None of these are true today. Budget for T2 when one of them is.

## 4. What runs where (target allocation at P6)

| Task | Tier | Model class |
|---|---|---|
| Orchestration, planning, long-horizon code | T1 | GLM-5.3 / DeepSeek V4.1-Flash |
| Cheap high-volume subagent work | T1 | smallest adequate model that passed S1 |
| Vision / screenshots / RE evidence | T1 (later T2) | MiMo-V2.6-Flash, GLM-5.3-Flash, Qwen3.8-27B |
| Embeddings, rerank, STT | T0 | Nemotron-Embed-8B (GPU) / Granite-Speech-470M, Qwen3-Reranker-4B |
| Classification, routing, extraction | T0 | Granite 4.2-3B or Qwen3.5-4B |
| Private/offline chat | T0 | Qwen3.5-4B, ≤ 8k, one-shot |
| Bulk repo operations | T2 | Qwen3.8-27B / Qwen3.6-35B-A3B |

## 5. Offline mode: what actually works

`virus --offline` must degrade honestly, and say so in the UI:

| Feature | Offline behaviour |
|---|---|
| Chat with local model | ✅ 3–4 B, slow, single-shot prompts |
| Read/edit files, run commands, approvals, audit | ✅ fully local (the daemon needs no network) |
| Memory, skills, sessions, search | ✅ fully local |
| Embeddings/rerank | ✅ small models on CPU (slow but real) |
| Web research, GitHub, hosted models | ❌ unavailable, clearly marked |
| Reporting from existing evidence | ✅ local templates |

The test that matters: **pull the network cable and a full file-editing session must still work.** That is the
"companies disappeared" scenario made concrete, and it is a P5 acceptance criterion.

## 6. Serving your own endpoint later (T4, if ever)

If the goal becomes "other tools consume *my* agent", the economically sane version is **expose the daemon**, not
the model: an OpenAI-compatible endpoint that includes tools, memory, policy and audit. Compute stays where it is;
the differentiator is the loop, which is the whole thesis of this project.

If you later want to serve *weights* to other people, that is a business with GPU economics, licensing clauses
(GLM-5.3, MiniMax, Qwen Community all have revenue triggers) and abuse handling. Not a personal-infrastructure
project. Revisit only with a concrete consumer.

## 7. Machine hygiene notes (this box specifically)

- Pagefile is fixed at 8 GB on C:; the HDD pagefile was removed. Any process that balloons past ~4 GB will thrash —
  which is why the daemon has a hard RSS budget in `05-evaluation.md` §6.
- Node service processes leak per "location" in the current agent setup (measured: 40+ child processes). virusd
  must be **one** process with an explicit child cap, or the same failure returns in a new costume.
- jadx JVMs accumulate (`-Xmx3g` each). The RE connector must own one JVM with an idle timeout, or run headless
  one-shot with `-Xmx2g` and exit.
- Large downloads: use aria2c in WSL (multi-connection) — GitHub release downloads are throttled to ~75 KB/s per
  connection here. Model weights are 2–160 GB; this matters.
- Never put `$VIRUS_HOME` on the HDD. It is SQLite + git + artifacts, all random I/O.
