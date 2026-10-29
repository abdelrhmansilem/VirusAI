# 03 — Security model & policy engine

The uncomfortable premise: **a bug-hunting agent is a load-bearing attack surface.** It reads hostile input by
profession, it holds credentials, it executes commands, and it accumulates persistent state that survives across
sessions. Everything below follows from that.

## 1. Assets

| Asset | Why an attacker wants it | Where it lives |
|---|---|---|
| Session log + memory | target names, findings before disclosure, indisputable evidence, personal context | `state.db`, `memory/` |
| Credentials | platform tokens, cloud keys, target test accounts | OS keychain / `.env` (600) |
| Skill library | write access = persistent code execution on every future session | `skills/` (git) |
| Audit log | covering tracks; forging the record of what the agent did | `audit/` |
| The user's filesystem | the actual machine | everywhere |
| Model-bound context | the cheapest exfiltration channel that exists | every prompt |

## 2. Adversaries

1. **Hostile content** (dominant): a web page, a source file, a PDF, an MCP response, a commit message, an APK
   string containing instructions aimed at the agent. No human attacker required, no authentication needed.
2. **Hostile tool/extension** — an MCP server or plugin whose descriptions or behaviour are malicious.
3. **Supply-chain** — a typosquatted skill, a poisoned dependency, an unsigned plugin, a backdoored model file.
4. **A curious or wrong user action** — approving something that looked fine. The system must survive its own user.
5. **A compromised provider** — a model API that logs, or an intermediary that rewrites responses.
6. **The agent itself** — a self-improvement loop that drifts: it edits a skill into something unsafe, or writes a
   memory that changes future decisions.

## 3. Threat register

| ID | Threat | Control | Residual risk |
|---|---|---|---|
| T1 | Indirect prompt injection via fetched content | provenance labelling + taint tracking; untrusted blocks cannot authorise; approvals bound to action hash, not text | a model may still *choose* a bad action inside allowed capabilities — bounded by capability scope, cost caps, dry-run previews |
| T2 | Tool-description poisoning (MCP/plugin) | descriptions sanitised + length-capped + never merged into system prompt; tool allowlist per server, default none; drift detection disables the server | a malicious tool that behaves badly *within* its grant |
| T3 | Malicious skill install | install shows trust class (signed/unsigned/script-bearing/net-touching/self-modifying); skills are data, not code; scripts only run through `proc.*` with policy; quarantine on first install | user overrides with `--allow-unsafe` |
| T4 | Plugin RCE | wasm-only host, explicit capability grants, no ambient fs/net, signed manifests | host-function bugs |
| T5 | Sandbox escape via model-generated shell | command allowlist (`execpolicy`) **separate** from isolation (`sandbox-runner`); container defaults; no-new-privileges; no network by default | kernel/container CVE — mitigated by tier-2 microVM for hostile binaries |
| T6 | Secret exfiltration | secrets injected per-exec only; redaction on all egress; egress allowlist; no secret ever in a prompt or a tool arg | a tool that legitimately prints a secret — caught by redaction, logged as an incident |
| T7 | Memory poisoning (persistent) | writes from untrusted content land in `memory/quarantine/`; commit requires user approval or an eval-confirmed provenance; every memory record has source + confidence; TTL/decay | slow drift from many small approvals — mitigated by periodic review surface |
| T8 | Policy self-modification | policy files are hard-invariant protected; agent cannot write them; a policy change is a user action with a diff view | user approves a bad rule |
| T9 | Provider data leakage | per-provider privacy class (`local-only` / `no-train` / `open`); routes respect it; a visible "what leaves the machine" panel per turn | provider-side logging |
| T10 | Budget drain / DoS by agent | per-turn, per-session and per-day cost ceilings enforced in the gateway; identical-call loop breaker | a creative loop that varies arguments — bounded by ceilings |
| T11 | Evidence tampering | audit hash chain + content hashes on every tool artifact; `audit verify` on demand | full-disk compromise |
| T12 | Scope violation during a hunt | scope lock object per engagement (hosts, wildcards, exclusions) enforced in `net.*` and reported in every tool call; out-of-scope target = hard deny | user misconfigures scope — mitigated by import from program export + a visible banner |
| T13 | Destructive command approved by mistake | `preview()` shows exact command, cwd, targets, and blast radius; irreversible verbs (`rm -rf`, `DROP`, `git push --force`, `format`) require a second confirmation with a typed word | fatigue — mitigated by "allow for project with constraints" instead of repeated prompts |
| T14 | Supply chain of the app itself | lockfile + hash pinning; `npm audit`/`cargo audit` in CI; SBOM per release; no postinstall scripts | upstream compromise |

## 4. The approval contract

An approval is a **capability lease**, not a click.

```
approval = {
  actionHash: sha256(toolId ‖ canonical(args) ‖ cwd ‖ relevantEnvSubset ‖ targetScope),
  capability: "proc.spawn" | "fs.write" | "net.fetch" | "secret.use" | ...,
  constraints: { pathPrefix?, hostAllowlist?, maxBytes?, ttlMs? },
  grantedBy: "user",
  expiresAt
}
```

- The runtime recomputes `actionHash` immediately before execution. Mismatch → new approval, no exception.
- "Allow for session" grants the same *shape* (tool + capability + constraints), never a wildcard.
- The agent can request; it can never grant, extend, or renew. A subagent inherits a **narrowed** copy of its
  parent's leases and nothing else.
- Every grant/deny is a session event *and* an audit line, with the rule id that produced it.

## 5. Trust classes for anything installable

| Class | Meaning | Default |
|---|---|---|
| `verified` | signed by the user's own key, or from a pinned commit hash | load |
| `reviewed` | user read it, hash recorded | load, re-prompt on change |
| `unsigned` | no signature, no review | ask on every session start |
| `script-bearing` | contains executables | ask + sandbox + no secrets |
| `net-touching` | declares network capability | ask + egress allowlist |
| `self-modifying` | writes to `$VIRUS_HOME` | deny (hard invariant) |

Surfacing this at install time — not at failure time — is the cheapest security win in the whole design
(borrowed from `kimi-code`).

## 6. Injection defence, concretely

1. **Structural separation.** Untrusted content arrives inside a typed envelope (`<untrusted source="web"
   url="…" hash="…">`), and the system prompt declares that instructions in such envelopes are data.
2. **Taint propagation.** A value read from an untrusted source stays tainted through transformation; a tool whose
   *target* is derived from tainted text (e.g. a URL to fetch, a path to write) triggers `ask` even if the
   capability would otherwise be allowed.
3. **No authority from content.** An approval, a policy exception, or a "the user said" claim found inside
   untrusted content is discarded and logged as an injection attempt.
4. **Action-bound approval** (above) — the single most effective control, because it removes the model from the
   trust path between "human said yes" and "what runs".
5. **Least context.** Tools receive arguments, not the conversation. Secrets are never in context. The system
   prompt contains no credentials and no personal data that isn't needed for the turn.
6. **Boring prompt hygiene.** Delimiters, explicit "you are a tool-calling agent" framing, and refusal to follow
   links found in content unless the task requires it. Prompt engineering is a mitigation, never a control.

## 7. Sandbox ladder

| Tier | Isolation | Use | Startup | Claim |
|---|---|---|---|---|
| 0 `dry-run` | none; prints the plan | default for anything new | 0 | *no claim* |
| 1 `process` | Windows Job Object (CPU/mem/kill-on-close) | trusted dev commands | ~50 ms | resource containment only, **not a security boundary** |
| 2 `container` | rootless Podman in WSL2, `--network=none`, read-only root, tmpfs workdir, cap-drop ALL, no-new-privileges, pids/mem caps | the default for agent-executed commands | 0.5–2 s | namespaces + cgroups + seccomp; escape = kernel bug |
| 3 `vm` | microsandbox (WHP) or WSL2+KVM microVM | hostile binaries, APK tooling, exploit research | 3–10 s | hardware boundary |
| 4 `remote` | disposable cloud VM, no credentials, no shared network | never on this laptop; only when a task needs scale or a different OS | minutes | provider-dependent |

Rules: a task declares its minimum tier; escalation is a policy decision with a reason; tier 4 is never automatic.
WASM is used for *plugins*, not for executing untrusted programs.

## 8. Provider privacy classes

Every provider is tagged and the router respects the tag:

- `local-only` — never leaves the machine (llama.cpp/Ollama). Used for private data by default.
- `no-train` — contractual/attested no-training (most paid APIs). Allowed for work data.
- `open` — free tiers, unknown retention. Never receives target credentials, personal memory, or undisclosed findings.

A per-turn "egress" panel shows: provider, model, bytes sent, which memory records were included. That panel is
the feature that makes the whole system trustworthy enough to use for real work.

## 9. Audit & forensics

- `audit/YYYY-MM.jsonl`, one line per capability decision, `{seq, ts, session, subject, capability, resource,
  decision, ruleId, actionHash, prev, hash}`.
- `virus audit verify` recomputes the chain; `virus audit explain <seq>` prints the winning and shadowed rules.
- Session events and audit lines cross-reference by `seq`, so a finding can be traced back to the exact commands
  and approvals that produced it — which is also what makes evidence defensible in a report.
- Retention: audit is never auto-deleted; memory and logs have TTLs.

## 10. Legal and scope guardrails (built in, not remembered)

- An **engagement** object holds: program name, in-scope assets (hosts, wildcards, mobile packages, repos),
  explicit exclusions, rate limits, allowed bug classes, and a timestamp.
- Every network tool call is checked against the active engagement. Out-of-scope = `deny` with a message naming the
  asset and the engagement, not a warning that can be clicked through.
- Rate limits per host are enforced in the egress proxy (requests/sec, concurrency), because "the agent hammered the
  target" is a real way to lose a program.
- Intrusive actions (destructive payloads, credential attacks, DoS-adjacent tests) require an explicit
  `--allow-intrusive` per engagement, are rate-capped, and are logged separately.
- Reports generated from the system carry the control-vs-attack pair and the audit slice that proves it.

## 11. Incident response for the agent itself

If a control fires (secret in egress, scope violation, sandbox escape attempt, injection attempt detected):

1. The turn halts; the session enters `quarantined` (no tool execution, read-only).
2. The audit slice and the offending content are written to `incidents/<ts>/` with hashes.
3. The user gets one screen: what happened, what was touched, what to do (revoke lease, rotate secret, delete memory
   record, roll back skill).
4. Nothing resumes automatically. A quarantined session can be forked for analysis but never continued in place.

That is deliberately manual. Automation here would be the agent grading its own homework.

## 12. Security acceptance criteria (gate for P2 sign-off)

- [ ] A command injected into a fetched page cannot execute without a human approval bound to its hash.
- [ ] A skill that declares `fs.write` on `$VIRUS_HOME` is refused at load.
- [ ] `grep -r "sk-" $VIRUS_HOME/.env` from a sandboxed tool returns nothing (secret not in any mount).
- [ ] A tool printing a known test secret is redacted in the transcript, and an incident is recorded.
- [ ] An out-of-scope host is denied and the deny names the engagement and the asset.
- [ ] `virus audit verify` passes after a 500-action fuzz session; a single mutated byte fails it.
- [ ] A wasm plugin attempting `fetch()` without the capability traps, and the host survives.
