# Open-Weight Model Shortlist — Agent Platform (SWE · Sec/RE · Research · Multimodal)

**Date:** 2026-10-30 · **Tiers:** (1) 8 GB CPU-only laptop · (2) rented GPU server · (3) hosted APIs.
**Method:** HF Hub API metadata (params, license tag, `lastModified`) + raw `README.md` / `LICENSE` / `chat_template.jinja` pulled live on 2026-10-30; benchmark rows copied from model cards with the harness the card names. Anything inferred rather than read is tagged **UNVERIFIED**. Scores are provider-reported unless marked otherwise — none are independently reproduced here.
**Hardware baseline** (same as `INFRA-RESEARCH-2026-10.md` §0): i7-4700MQ, 7.9 GB, DDR3-1600. Decode ≈ effective_bw (~15 GB/s) ÷ weights; 4 B Q4 ⇒ 5–8 tok/s ceiling.

---

## 1. Recommended roster (the only models worth wiring)

| Role | Model | Why this one |
|---|---|---|
| Orchestrator / long-horizon planner | **GLM-5.3** | 1M ctx, TB2.1 **88.2**, DeepSWE **66.9**, CyberGym **84.5**, native `reasoning_effort`. Best open agentic brain; custom license is fine under $10 B MaaS revenue. |
| Cheap high-volume worker (hosted) | **DeepSeek V4.1-Flash-1017** | 8 B active prefill / 16 B decode, 1M ctx, **vision in**, MIT, TB4.0 **42.3**. Best cost-per-agent-turn of anything open. |
| Repo-scale code agent | **Kimi K2.7-Code** | 1 T / 32 B, 256 K, −30 % thinking tokens vs K2.6. Modified MIT: true MIT below 100 M MAU / $20 M monthly, attribution above. No GLM-style $10 B gate. |
| Frontier multimodal / deep research | **Kimi K3** | 2.78 T / 104 B, 1M ctx, **native video**, full technical report. Hosted-only in practice. |
| Local GPU code+vision (24–48 GB) | **Qwen3.8-27B** | Apache-2.0, dense 27.8 B, 262 K→1 M, image+video, SWE-Pro **61.7**. The single best "one GPU, no license lawyer" model. |
| Local GPU code (80 GB) | **Laguna S 2.1** | 118 B / 8 B, 1M ctx, OpenMDW, TB2.1 **70.2**, SWE-ML **78.5**. Fits one H100 at FP8. |
| 8 GB laptop | **Qwen3.5-4B** | 4.66 B, **Q4 = 2.74 GB**, Apache-2.0, vision, 262 K ctx, native `<tool_call>`. Fits with room for KV; largest vision-capable checkpoint that still fits. |
| Smallest credible tool caller | **Granite 4.2-3B** | Apache-2.0, BFCL v4 **52.41** self-reported, Hermes-style tools. |
| Vision/RE screenshot+audio evidence | **MiMo-V2.6-Flash** | 309 B / 15 B, MIT, omnimodal (T/I/V/**A**), 1M ctx, TB2.1 **87.6**. |
| Embedding | **Nemotron-3-Embed-8B** | OpenMDW-1.1, 8 B, strong multilingual retrieval. |
| Reranker | **Qwen3-Reranker-4B** | Apache-2.0, drop-in cross-encoder. |
| STT | **granite-speech-5.0-470m** | Apache-2.0, 470 M, runs on CPU; pair with `whisper-large-v3-turbo` for hard audio. |
| TTS | **Qwen3-TTS-12Hz-1.7B** | Apache-2.0, 1.9 B, voice cloning. Fallback: Kokoro-82M (Apache). |
| Image gen | **FLUX.2-klein-4B** | Apache-2.0 **only on the 4B**; 9B is non-commercial. 8.4 GB VRAM. |
| Video gen | **Wan2.2-TI2V-5B** | Apache-2.0, 5 B, runs on 24 GB. |

---

## 2. Detailed table — agentic / text-first

| Model (exact HF id) | Params T/A | Ctx | Modality | License | Tool-call format | Serve floor | Verified signal (harness) | Verdict |
|---|---|---|---|---|---|---|---|---|
| `deepseek-ai/DeepSeek-V4.1-Flash-1017` | 763 B stored / 8 B prefill, 16 B decode (552 B backbone) | 1 M | T+I → T | MIT | **No Jinja** — custom `encoding.py` + `deepseek-recipe` (Rust); OpenAI/Anthropic APIs | ~404 GB NVFP4, ~470 GB Q4; 613 GB FP8 | TB4.0 42.3 (Claude Code), DeepSWE 77.0 (mini-SWE-V2), HLE 42.6 | **KEEP** — default worker |
| `deepseek-ai/DeepSeek-V4-Pro-0813` | 1.65 T / 49 B | 1 M | T → T | MIT | custom encoding | 8×H200 FP8 | TB2.0 67.9 (V4-Pro-Max, HF blog); LCB 93.5 (DeepInfra) | CUT — DeepSeek is phasing V4-Pro out for V4.1-Flash |
| `deepseek-ai/DeepSeek-V4-Flash-0731` | 304 B / 13 B | 1 M | T → T | MIT | custom encoding | ~150 GB NVFP4 | card table only | CUT — superseded by V4.1-Flash |
| `deepseek-ai/DeepSeek-V3.2` | 685 B / 37 B | 128 K | T → T | MIT | custom | 8×H100 | — | CUT — two generations stale, text-only |
| `deepseek-ai/DeepSeek-R1` | 671 B / 37 B | 128 K | T → T | MIT | Hermes-ish prompt | 8×H100 | — | CUT — reasoning-only, no tools, 2025 |
| `zai-org/GLM-5.3` | 753 B / ~40 B | 1 M | T → T | Custom **GLM-5.3 License** | `<tool_call>`/`<tool_response>` Jinja; OpenAI-shaped calls | 8×H200 FP8 (743 GB) | TB2.1 88.2, TB3.0 28.3, DeepSWE 66.9, **CyberGym 84.5** | **KEEP** — planner + vuln research |
| `zai-org/GLM-5.2` | 753 B / ~40 B | 1 M | T → T | **MIT** | same | 8×H200 | TB2.1 81.0, DeepSWE 46.2 | KEEP as MIT fallback only if 5.3 license blocks you |
| `zai-org/GLM-5.3-Flash` | 320 B / 18 B | 1 M | **T+I** → T | **MIT** | `<tool_call>` | ~320 GB FP8 | card reports TB2.1 / DeepSWE / Toolathlon, but its HTML table did not extract cleanly — read the card, not this doc | **KEEP** — best licence/price multimodal mid-tier |
| `moonshotai/Kimi-K3` | 2.78 T / 104 B | 1 M | T+I+V → T | **Kimi K3 License** | `<|tool_call…` | 32×H200 class | TB2.1 88.3, FrontierSWE 81.2, DeepSWE 67.5 | **KEEP** — research/vision, hosted |
| `moonshotai/Kimi-K2.7-Code` | 1 T / 32 B | 256 K | T+I → T | **Modified MIT** | `<|tool_call…` | 8×H200 FP8 (~1 TB) | card: −30 % thinking tokens vs K2.6; no table extracted | **KEEP** — code agent |
| `moonshotai/Kimi-K2.6` | 1 T / 32 B | 256 K | T+I → T | Modified MIT | `<|tool_call…` | 8×H200 | — | CUT — K2.7 strictly better |
| `MiniMaxAI/MiniMax-M3` | 428 B / 23 B | 1 M | T+I+V → T | **MiniMax Community** | `<tool_call>`/`<tool>` | ~430 GB FP8 | card is figure-only — **UNVERIFIED** | CUT — licence taxes you, no number advantage |
| `MiniMaxAI/MiniMax-M3.1-Flash` | 428 B / 23 B | 1 M | T+I+V → T | MiniMax Community | same | ~430 GB FP8 | — | CUT — same licence, same size |
| `MiniMaxAI/MiniMax-M2.7` | 228.7 B (active not on card — UNVERIFIED) | 204.8 K | T → T | MiniMax Community | OpenAI tool_calls | ~228 GB FP8 | SWE-Pro 56.22, TB2 57.0, GDPval ELO 1495 | CUT — M3 line replaces it |
| `Qwen/Qwen3.8-27B` | 27.8 B dense | 262 K → 1 M | T+I+V → T | **Apache-2.0** | `<tool_call><function=…>` | **20 GB Q4 / 28 GB FP8** | SWE-Pro 61.7 (Claude Code, 256 K) | **KEEP** — the local workhorse |
| `Qwen/Qwen3.8-Flash-Next` | 180 B stored / 6 B (+51 B n-gram +4 B MTP) | 262 K → 1 M | T+I+V → T | **Qwen Community 1.0** | `<tool_call>` | ~180 GB FP8 | — | CUT — licence worse than Apache for the same tier |
| `Qwen/Qwen3.6-35B-A3B` | 35 B / 3 B | 262 K → 1.01 M | T+I → T | Apache-2.0 | `<tool_call>` | **22.1 GB Q4 / 35 GB FP8** | card figure only | **KEEP** — 35 B MoE on one 24 GB card |
| `Qwen/Qwen3.5-35B-A3B` | 35 B / 3 B | 262 K → 1.01 M | T+I → T | Apache-2.0 | `<tool_call>` | ~22 GB Q4 | — | CUT — 3.6 supersedes |
| `Qwen/Qwen3-Coder-480B-A35B-Instruct` | 480 B / 35 B | 256 K → 1 M | T → T | Apache-2.0 | Qwen function-call XML | 4×H100 FP8 | — | CUT — non-thinking only, 2025 vintage |
| `Qwen/Qwen3.8-Max`, `Qwen3.7-Max`, `Qwen3.7-Plus` | n/a | n/a | n/a | **not open** | n/a | API only | — | CUT — **no HF weights exist** (verified: 0 repos) |
| `inclusionAI/Ling-3.1-flash` | 560 B / 25 B | 1 M | T → T | **MIT** | `<tool_call>` | ~560 GB FP8 | card figure only | CUT — same slot as DeepSeek V4.1-Flash, bigger |
| `poolside/Laguna-S-2.1` | 118 B / 8 B | 1 M | T → T | **OpenMDW-1.1** | native tool calls | **~118 GB FP8 / ~60 GB Q4** | TB2.1 70.2, SWE-ML 78.5, SWE-Pro 59.4 | **KEEP** — one-GPU code agent |
| `stepfun-ai/Step-5-Preview` | 600 B / 27 B | 1 M | T+I+V → T | **StepFun Model License 1.0** | `<tool_call>` | ~600 GB FP8 | — | CUT — finance-tuned, no tool-call edge |
| `XiaomiMiMo/MiMo-V2.6-Flash-RL` | 309 B / 15 B | 1 M | **T+I+V+A** → T | **MIT** | `<tool_call><function=…>` | ~310 GB FP8 / ~160 GB Q4 | TB2.1 87.6, TB4.0 28.8, DeepSWE 67.9 | **KEEP** — omnimodal evidence reader |
| `XiaomiMiMo/MiMo-V2.6-Pro-RL` | 1.02 T / 42 B | 1 M | T+I+V+A → T | MIT | same | 8×H200 | TB2.1 89.9, DeepSWE 71.9 | CUT — 3.3× the size for +2 pts |
| `nvidia/NVIDIA-Nemotron-3-Ultra-550B-A55B-BF16` | 550 B / 55 B | 1 M | T → T | **OpenMDW-1.1** | `<tool_call><function=…>` | 8×B200 / 16×H100 | card has table (GPQA/HLE), columns ambiguous — read card | CUT — hardware cost buys nothing over GLM-5.3 |
| `nvidia/NVIDIA-Nemotron-3-Super-120B-A12B-BF16` | 120 B / 12 B | 1 M | T → T | **NVIDIA Nemotron Open Model License** | same | 8×H100-80GB | — | CUT — 8-GPU floor for a 120 B is bad engineering |
| `nvidia/NVIDIA-Nemotron-3-Nano-30B-A3B-BF16` | 31.6 B / 3.5 B | **256 K** (config.json) | T → T | NVIDIA Nemotron Open Model License | same | **~18 GB Q4 / 63 GB BF16** | config: `NemotronH` hybrid Mamba, 128 experts / top-6 | **KEEP** (alt) — cheap local reasoner |
| `nvidia/NVIDIA-Nemotron-3.5-Lightning-30B-A3B-BF16` | 30 B / 3 B | 1 M (256 K on 1×H100) | T → T | OpenMDW-1.1 | `<tool_call>` | **1×H100 80 GB; Q4 ~17 GB** | — | **KEEP** — latency-optimised local agent |
| `nvidia/NVIDIA-Nemotron-3.5-Bolt-74B-A9B-24GB-GGUF` | 74 B / 9 B | 256 K | **T+I+V** → T | OpenMDW-1.1 | `<tool_call>` | **24–32 GB GGUF, llama.cpp** | TB2.1 50.98 (IQ2) | **KEEP** — best vision model that fits 32 GB |
| `nvidia/NVIDIA-Nemotron-3.5-Super-VL-120B-A12B` | 120 B / 12 B | 256 K (**repo gated — 401**) | T+I+V → T | OpenMDW-1.1 (**assumed from 3.5 line — UNVERIFIED**) | `<tool_call>` | 2×H100 or Q4 ~70 GB | — | CUT — Bolt covers the same need cheaper |
| `openai/gpt-oss-120b` | 117 B / 5.1 B | 128 K | T → T | **Apache-2.0** | **harmony** (`<|channel|>`) | 1×H100 80 GB (MXFP4 ~63 GB) | — | CUT — 128 K ctx and 2025 tooling |
| `openai/gpt-oss-20b` | 21 B / 3.6 B | 128 K | T → T | Apache-2.0 | harmony | **12.8 GB MXFP4** | — | CUT — needs 16 GB, so misses the 8 GB tier; harmony parser is extra work |
| `ibm-granite/granite-4.2-3b` | 3.66 B dense | 128 K → 512 K | T → T | **Apache-2.0** | `<tool_call><function=…>` (Hermes) | **2.24 GB Q4** | BFCL v4 **52.41**, τ³-bench 45.78 | **KEEP** — 8 GB tier |
| `ibm-granite/granite-4.2-8b` / `-30b` | 8 B / 30 B dense | 128 K | T → T | Apache-2.0 | Hermes | 5.5 GB / 18 GB Q4 | — | CUT — 8 B swaps on 8 GB; 30 B loses to Qwen3.6-35B-A3B |
| `LiquidAI/LFM2.5-24B-A2B` | 24 B / 2 B | 131 K | T → T | **LFM Open 1.0** ($10 M rev cap) | `<|tool_call…` | ~13 GB Q4 | — | CUT — licence cap + no benchmark edge |
| `mistralai/Devstral-Small-2-24B-Instruct-2512` | 24 B dense | 256 K | T+I → T | **Apache-2.0** | OpenAI tool_calls (native) | 14 GB Q4 / 24 GB FP8 | — | **KEEP** (alt) — Apache code model for 1×4090 |

---

## 3. Detailed table — local / multimodal / media

| Model | Params | Ctx | In → Out | License | Notes | Verdict |
|---|---|---|---|---|---|---|
| `google/gemma-4-E2B-it` | 2.3 B eff (5.1 B w/ emb) | 128 K | T+I+**A** → T | **Apache-2.0** | **Q4_K_M = 3.11 GB**; ~5 tok/s ceiling here (est.) | **KEEP** — fastest local |
| `google/gemma-4-E4B-it` | 4.5 B eff (8 B w/ emb) | 128 K | T+I+**A** → T | **Apache-2.0** | **Q4_K_M = 4.98 GB** — too tight on 7.9 GB Windows; audio ≤ 30 s | KEEP for the 16 GB tier, not 8 GB |
| `google/gemma-4-12B-it` | 11.95 B dense | 256 K | T+I+**A** → T | Apache-2.0 | **Q4_K_M = 7.12 GB** | KEEP for 16 GB GPU tier |
| `google/gemma-4-26B-A4B-it` | 25.2 B / 3.8 B | 256 K | T+I → T | Apache-2.0 | **Q4_K_M = 16.95 GB**; measured ~7 tok/s on i5-8500 CPU | **KEEP** — best 24 GB-GPU quality/speed |
| `google/gemma-4-31B-it` | 30.7 B dense | 256 K | T+I → T | Apache-2.0 | MMLU-Pro 85.2; Q4 ≈ 19 GB, ~1 tok/s on CPU | CUT — 26B-A4B is faster and close |
| `Qwen/Qwen3.5-4B` | 4.66 B | 262 K | T+I → T | Apache-2.0 | **Q4_K_M = 2.74 GB** — best 8 GB fit | **KEEP** — 8 GB default |
| `nvidia/Nemotron-3-Embed-8B-BF16` | 7.95 B | — | T → vec | OpenMDW-1.1 | 4096-d class; GPU recommended | **KEEP** — embeddings |
| `Qwen/Qwen3-Reranker-4B` | 4.02 B | — | (q,doc) → score | Apache-2.0 | cross-encoder | **KEEP** — rerank |
| `openai/whisper-large-v3-turbo` | 809 M | 30 s chunks | A → T | MIT | still the accuracy baseline | KEEP (baseline) |
| `ibm-granite/granite-speech-5.0-470m-turboctc` | 473 M | streaming | A → T | **Apache-2.0** | CTC, CPU-real-time | **KEEP** — STT |
| `nvidia/nemotron-3.5-asr-streaming-0.6b` | 638 M | streaming | A → T | OpenMDW-1.1 | streaming ASR + diarization siblings | KEEP (alt) |
| `Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice` | 1.92 B | — | T → A | Apache-2.0 | voice cloning, 12 Hz tokens | **KEEP** — TTS |
| `hexgrad/Kokoro-82M` | 82 M | — | T → A | Apache-2.0 | tiny, CPU-fast, preset voices | KEEP (fallback) |
| `Tongyi-MAI/Z-Image-Turbo` | 6.15 B | — | T → I | Apache-2.0 | 8-step turbo; alt to FLUX | KEEP (alt) |
| `black-forest-labs/FLUX.2-klein-4B` | 4 B | — | T/I → I | **Apache-2.0 (4B only)** | ~8.4–13 GB VRAM | **KEEP** — image |
| `Wan-AI/Wan2.2-TI2V-5B` | 5 B | — | T/I → V | Apache-2.0 | 24 GB VRAM class | **KEEP** — video |
| `Qwen/Qwen-Image-2.1` | 7.1 B | — | T → I | **qwen-research** (non-commercial) | better output, wrong licence | CUT |

---

## 4. Explicit answers

### 4.1 What actually runs on 8 GB CPU-only at Q4

Four checkpoints fit with room for a KV cache. A fifth loads and runs but leaves ~2.9 GB for Windows — treat it as a swap experiment, not a deployment.

| Model (exact HF id) | Q4_K_M weights | Est. decode on i7-4700MQ | Tool calling |
|---|---|---|---|
| `LiquidAI/LFM2.5-2.6B` | ~1.6 GB | 6–9 tok/s | weak, licence-capped |
| **`ibm-granite/granite-4.2-3b`** | **2.24 GB** | **5–7 tok/s** | **best of the four that fit** |
| **`Qwen/Qwen3.5-4B`** | **2.74 GB** | **4–6 tok/s** | good, vision |
| `google/gemma-4-E2B-it` | 3.11 GB | ~5 tok/s | native, weakest |
| `google/gemma-4-E4B-it` *(rejected)* | 4.98 GB | 2–3 tok/s | good, vision+audio — loads, but leaves ~2.9 GB for Windows: **not a deployment** |

**Expect 4–9 tok/s decode** (4–6 for the two 3–4 B defaults) **and 15–40 tok/s prefill.** A 4 000-token agent prompt therefore costs **2–4 minutes before the first token**, and a 2 000-token answer another 5–8 minutes. That is not an agent loop; it is an offline fallback. Speeds are bandwidth-math estimates (UNVERIFIED on this unit); the only measured anchor found is ~7 tok/s for 26B-A4B on an i5-8500 (32 GB), which is consistent with the model above.
**Design consequence:** on this laptop run a 3–4 B model with **≤ 8 K context and single-shot prompts** (classify, summarise, extract, draft). Anything multi-turn belongs on tier 2/3.

### 4.2 Smallest open model with genuinely reliable tool calling

**Granite 4.2-3B** — 3.66 B, Apache-2.0, BFCL v4 **52.41** (self-reported), τ³-bench 45.78. It is the smallest checkpoint with a published, credible function-calling number and a Hermes-style template that every runtime already parses.
Below it reliability collapses: LFM2.5-VL-3B scores 32.5 and MiniCPM5-1B 25.1 on the same BFCL v4 board. For **multi-turn** agent loops (not single-shot selection) the real floor is the 7–8 B class — Qwen3-8B, an 8 B dense, scores only 42.57 on the official BFCL v4 run. Treat "3 B does tools" as true for one-shot dispatch, false for a 20-step agent.

### 4.3 Licences that bite

| Licence | The restriction that matters |
|---|---|
| **Modified MIT** (Kimi K2.6/K2.7) | Must print "Kimi K2.6/2.7" in the UI if you exceed 100 M MAU **or** $20 M monthly revenue; otherwise MIT. |
| **Kimi K3 License** | MaaS business over **$20 M/yr** needs a separate signed agreement with Moonshot; attribution above 100 M MAU / $20 M monthly. |
| **GLM-5.3 License** | MaaS operator with **>$10 B** revenue over any 12 months must pass a Z.AI "security review" before any commercial use — a discretionary gate, not a licence fee. |
| **MiniMax Community** (M3/M3.1) | Non-commercial by default; commercial use requires "**Built with MiniMax M3**" attribution, and >$20 M/yr revenue requires **prior written authorisation** — which explicitly covers serving *fine-tuned/modified* weights commercially. |
| **Qwen Community 1.0** (Qwen3.8-Flash-Next) | Separate Qwen licence required if you run a **MaaS or "AI Work Assistant"** (coding/office assistant) commercially — i.e. exactly this product; plus attribution above 100 M MAU / $20 M monthly. |
| **OpenMDW-1.1** | Genuinely permissive, but patent-termination clause: sue anyone over the weights and your rights end; must redistribute the licence + notices. Outputs are unrestricted. |
| **NVIDIA Nemotron Open Model License** | Not OSI; commercial use allowed but governed by NVIDIA's agreement — read §commercial before shipping (specific clauses **UNVERIFIED**, page is JS-rendered). |
| **LFM Open 1.0** | Free below **$10 M** annual revenue; above that it is not a commercial licence. |
| **FLUX Non-Commercial** | Klein **9B** only: no commercial use at all. Klein **4B** is Apache-2.0 — do not mix the two weights. |
| **qwen-research** (Qwen-Image-2.1) | Non-commercial research only. |
| **Gemma 4** | **No longer the Gemma Terms** — Gemma 4 ships under **Apache-2.0**. Verified at `ai.google.dev/gemma/docs/gemma_4_license`; the old Gemma Prohibited-Use Policy does **not** apply. |
| **Llama family** | Not in this shortlist for a reason: 700 M MAU clause, "Built with Llama" naming, and a ban on using outputs to train other LLMs. |

### 4.4 Which families can actually be reimplemented

| Family | What is published |
|---|---|
| **DeepSeek V4 / V4.1** | Best in class: arXiv **2606.19348**, `DeepSeek_V4.pdf`, `DeepSeek_V41_Tech_Report.pdf`, `inference/` conversion scripts, `encoding.py` reference for the prompt/tool protocol, `deepseek-recipe` Rust lib. Enough to rebuild the tokenizer→prompt→parse path exactly. |
| **GLM-5.x** | arXiv **2602.15763** (GLM-5), IndexShare paper **arXiv 2603.12201**, full `config.json` (78 layers, 256 experts, top-8, DSA indexer 2 048 tokens, 1 MTP), vLLM recipe. Architecture is reproducible; training data is not. |
| **Kimi K3** | "Full Report" linked from the card plus explicit KDA / AttnRes / Stable-LatentMoE (16 of 896 experts) descriptions. |
| **Gemma 4** | Separate **Gemma 4 Technical Report** (arXiv, cited on the card) covering the MoM/Per-Layer-Embedding design. |
| **Nemotron 3 Ultra** | `NVIDIA-Nemotron-3-Ultra-Technical-Report.pdf` **plus** the end-to-end NeMo training recipe in `NVIDIA-NeMo/Nemotron` — the only family shipping a runnable training pipeline. |
| **MiMo-V2.6** | Technical report + blog linked from the card (omnimodal encoder details). |
| **MiniMax M3** | Partial: the **MSA sparse-attention operator** is open-sourced (`MiniMax-AI/MSA`), architecture otherwise only in the card. |
| **Qwen3.8-Flash-Next** | Architecture prose only (QSA micro-block sparse attention, Gated DeltaNet) — **no technical report found, UNVERIFIED**. |

---

## 5. Licence URLs

- Kimi K2.6 Modified MIT — https://huggingface.co/moonshotai/Kimi-K2.6/blob/main/LICENSE
- Kimi K2.7-Code Modified MIT — https://huggingface.co/moonshotai/Kimi-K2.7-Code/blob/main/LICENSE
- Kimi K3 — https://huggingface.co/moonshotai/Kimi-K3/blob/main/LICENSE
- GLM-5.3 — https://huggingface.co/zai-org/GLM-5.3/blob/main/LICENSE
- MiniMax M3 — https://huggingface.co/MiniMaxAI/MiniMax-M3/blob/main/LICENSE
- Qwen Community 1.0 — https://huggingface.co/Qwen/Qwen3.8-Flash-Next/blob/main/LICENSE
- OpenMDW-1.1 — https://github.com/OpenMDW/OpenMDW/blob/main/1.1/LICENSE.OpenMDW-1.1
- NVIDIA Nemotron Open Model License — https://www.nvidia.com/en-us/agreements/enterprise-software/nvidia-nemotron-open-model-license/
- LFM Open 1.0 — https://huggingface.co/LiquidAI/LFM2.5-24B-A2B/blob/main/LICENSE
- FLUX.2 klein (4B Apache / 9B NCL) — https://bfl.ai/models/flux-2-klein
- Gemma 4 (Apache-2.0) — https://ai.google.dev/gemma/docs/gemma_4_license
- StepFun Model License 1.0 — https://huggingface.co/stepfun-ai/Step-5-Preview/blob/main/LICENSE.txt

---

## 6. What I cut, and why it matters

- **The whole Qwen3.7/Max/Plus and Qwen3.8-Max tier** — zero HF repos. They are API products; planning a self-hosted tier around them is a planning error.
- **DeepSeek V3.2, R1, V4-Flash, V4-Pro** — all superseded inside their own family. V4-Pro is being retired in favour of V4.1-Flash on DeepSeek's own API.
- **MiniMax M2.7 / M3 → M3.1-Flash** — three checkpoints, one licence, no published edge for any of them.
- **MiMo-V2.6-Pro, Nemotron Ultra, Kimi K3 self-hosting** — 0.5–2.8 T models that only make sense as hosted APIs. Keep the API, skip the weights.
- **gpt-oss-20b** — 12.8 GB at MXFP4 misses the 8 GB tier by 5 GB and is beaten on context by everything above it. Its only remaining argument is Apache-2.0, which Gemma 4 and Qwen now also offer.
- **Gemma 4 31B** — dense, ~1 tok/s on CPU; the 26B-A4B has a quarter of the weights and runs ~7× faster, so the 31B only earns its slot if a benchmark you actually care about says so.

**Net:** 15 agentic/text checkpoints in §2 (3 flagged alt/fallback: GLM-5.2, Nemotron-Nano, Devstral) and 15 local perception/retrieval/media checkpoints in §3. Every other model named in the brief is cut above with a stated reason — the shortlist is a wiring plan, not a catalogue.
