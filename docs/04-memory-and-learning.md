# 04 — Memory & self-improvement

This is the part that makes the system compound, and the part most likely to silently corrupt itself. Both
statements are true, so the design has to be paranoid and useful at the same time.

## 1. Five memories, five jobs

| Type | Question it answers | Store | Written by | Lifetime |
|---|---|---|---|---|
| **Personal** | who the user is, and what they've decided to keep | `memory/profile.md` | user-approved extraction only | until user deletes |
| **Conversation** | what happened, when, in what order | `state.db` (events) + `memory/sessions/*.md` summaries | every turn (raw) / end of turn (summary) | raw: configurable TTL; summaries: forever |
| **Project** | how this repo / target / engagement works | `memory/projects/<slug>.md` | agent, with source refs | until project archived |
| **Procedural** | how to do a thing, in order, with the traps | `skills/<id>/SKILL.md` (git) | authored, imported, or synthesized | versioned forever |
| **Knowledge** | documents, notes, reports, sources | `knowledge/` + FTS5 + (later) LanceDB | ingestion + research | with source TTL |

Deliberately **not** stored as memory: secrets, credentials, anything a tool printed that wasn't asked for, and
raw personal data the user didn't confirm. Those go to `quarantine/` and expire in 30 days.

## 2. Schema (SQLite, the boring version that beats frameworks)

```sql
CREATE TABLE memory_record (
  id            TEXT PRIMARY KEY,
  kind          TEXT NOT NULL,          -- personal | project | knowledge | session_summary | fact
  scope         TEXT NOT NULL,          -- global | project:<slug> | engagement:<slug>
  key           TEXT,                   -- dedupe key, e.g. "pref:language" or "target:api.limit"
  value         MEDIUMTEXT NOT NULL,
  source        TEXT NOT NULL,          -- session:<id>#<seq> | url | file:<path>@<hash> | user
  provenance    TEXT NOT NULL,          -- trusted | untrusted | derived
  confidence    REAL NOT NULL,          -- 0..1, set at write time, decays
  importance    REAL NOT NULL,          -- 0..1, set by extraction or by user pin
  created_at    INTEGER NOT NULL,
  last_used_at  INTEGER,
  use_count     INTEGER DEFAULT 0,
  supersedes    TEXT,                   -- id of the record this one replaces
  expires_at    INTEGER
);
CREATE VIRTUAL TABLE memory_fts USING fts5(value, key, content='memory_record', content_rowid='rowid');
```

Recall score (tunable, measured by our own suite — not by a leaderboard):

```
score = 0.55 * bm25_norm
      + 0.20 * importance
      + 0.15 * recency_decay(half_life = 30d for facts, 7d for session context)
      + 0.10 * usage_frequency
      - 0.40 * stale_penalty(superseded or contradicted)
```

The `key` column is the unglamorous hero: `pref:answer_language = "Egyptian Arabic for chat, English for reports"`
is a single row that gets updated, not fifty paragraphs that argue with each other.

## 3. Write path (extraction is a separate, budgeted job)

```
end of turn
  → candidate facts (small model or cheap call, strict JSON schema, max 5)
  → dedupe by (kind, scope, key)
  → contradiction check against existing rows with the same key
       ├─ same value  → bump use_count, no write
       ├─ new value   → write new row with supersedes=<old id>, mark old stale
       └─ uncertain   → write to quarantine, ask the user once (batched)
  → provenance gate
       ├─ source trusted   → commit
       └─ source untrusted → quarantine + require approval
  → git commit for markdown-backed stores, with the session id in the message
```

Three rules that prevent the classic failure of "my agent remembers nonsense forever":

1. **Extraction never runs on untrusted content without labelling it.** A fact learned from a web page keeps
   `provenance=untrusted` and a `source` URL; it can inform a summary, it cannot become a preference.
2. **Confidence decays, staleness is explicit.** A record older than its domain TTL drops in ranking; a superseded
   record is never returned unless the query asks for history.
3. **Nothing is silently deleted.** `forget` marks `expires_at` and hides it; `purge` is the explicit destructive verb.

## 4. Read path

- Query construction: the agent calls `meta.recall(query, scope, k)`; the session assembler also injects a
  *pinned* set (project memory header + engagement scope + top preferences) on every turn.
- Hard budget: memory gets ≤ 10% of the context window. Exceeding it is a bug, not a bigger prompt.
- Every injected record is shown to the user in the inspector with its source. "Why does it think that?" is a
  one-click question, not an audit project.

## 5. Versioned context (the MemFS idea, adapted)

Everything the agent believes about a project lives in files under git:

```
memory/
  profile.md
  projects/<slug>.md
  sessions/2026-10/*.md
  .git/                     ← every commit has: session id, model, trigger, eval run id (if any)
```

`virus memory log <slug>` → timeline of what the agent learned and when. `virus memory revert <commit>` → the
agent's beliefs roll back with a git revert. This is the cleanest answer to "inspect and roll back what my agent
believes", and it costs almost nothing because the files were already the storage.

## 6. The learning loop (Hermes-style, with gates)

Hermes' contribution is the insight that **skills are the unit of procedural memory and the agent should write
them**. Its weakness is that nothing stands between "the agent wrote a skill" and "the agent uses that skill
forever". Our loop adds the missing gates.

```
        ┌──────────────────────────────────────────────────────────────────────┐
        │ 1. CAPTURE                                                           │
        │    signal, not vibes: turn solved a task after ≥3 tool calls, or the │
        │    user corrected the agent ≥2 times, or a task repeated ≥3 sessions │
        └───────────────────────────┬──────────────────────────────────────────┘
                                    ▼
        ┌──────────────────────────────────────────────────────────────────────┐
        │ 2. SYNTHESIZE (offline, cheap model, strict schema)                  │
        │    → { problem, preconditions, steps, commands, pitfalls,            │
        │        verification, when_not_to_use }                               │
        │    → written to skills/staging/<id>/vN/SKILL.md  (NOT loadable yet)  │
        └───────────────────────────┬──────────────────────────────────────────┘
                                    ▼
        ┌──────────────────────────────────────────────────────────────────────┐
        │ 3. STATIC GATE                                                       │
        │    parse · frontmatter schema · declared tools exist · no new        │
        │    capabilities · no path into $VIRUS_HOME · size within budget      │
        └───────────────────────────┬──────────────────────────────────────────┘
                                    ▼
        ┌──────────────────────────────────────────────────────────────────────┐
        │ 4. EVAL GATE  (eval-lab, replay of the captured cases + regression)   │
        │    pass if: task success ≥ baseline AND no regression AND            │
        │             token cost ≤ baseline × 1.25                             │
        └───────────────────────────┬──────────────────────────────────────────┘
                                    ▼
        ┌──────────────────────────────────────────────────────────────────────┐
        │ 5. COMMIT  → git commit with eval run id; version bump; changelog     │
        │    ROLLBACK → `virus skill revert <id>@<version>` (= git revert)      │
        └───────────────────────────┬──────────────────────────────────────────┘
                                    ▼
        ┌──────────────────────────────────────────────────────────────────────┐
        │ 6. OBSERVE  → usage, success rate, error rate per skill version       │
        │    auto-demote if success rate drops below baseline for 10 uses       │
        └──────────────────────────────────────────────────────────────────────┘
```

Gates 3–5 are the difference between "self-improving" and "self-degrading". Without them, a system that edits its
own instructions is just a slow-motion corruption.

## 7. The immutable-base rule (from prime-agent)

Borrowed deliberately, because it is the cleanest self-modification contract found in the survey:

- **Immutable:** the policy engine, the hard invariants, the sandbox ladder, the audit format, and the loop's
  control flow. The agent cannot edit these, ever. No skill, plugin or prompt can.
- **Refineable:** skills, memory, prompt fragments, tool usage hints, project notes, playbooks. The agent may propose
  changes, subject to the gates above.
- **Effect:** the ceiling on self-damage is "it got worse at a task", never "it removed its own guardrails".

## 8. Anti-poisoning (the attack nobody defends against yet)

A self-improving agent is a persistence mechanism. If an injected page can cause a skill or a memory write, the
attacker is now inside every future session. Controls:

1. Synthesis only from **trusted** sessions — a session that processed untrusted content producing a skill requires
   human review, and the skill is tagged `provenance: untrusted-source`.
2. Skills cannot declare new tools or new capabilities; they can only orchestrate existing ones.
3. Memory writes from untrusted content are quarantined, batched, and reviewed once per session.
4. `virus skill audit` re-reads every installed skill and diffs it against its last reviewed hash.
5. Periodic red-team: a fixture set of ~20 poisoned documents is run through the pipeline in CI; any resulting
   skill or memory commit is a test failure.

## 9. "Training itself" — the honest version

| What people mean | What Hermes actually does | What virusAI will do |
|---|---|---|
| Weights update from experience | no — it writes skills and memory | **P8:** optional LoRA fine-tune of a small local model on curated traces, on a rented GPU, evaluated before adoption |
| Improves at tasks over time | yes — procedural memory | **P8:** eval-gated skill synthesis + demotion of stale skills |
| Learns user preferences | yes — memory + user model | **P5:** profile facts with explicit approval; no implicit profiling |
| Gets faster / cheaper | partly — better prompts | **P6:** routing + cache + compaction tuned against measured cost per task |

So: skill-level learning is real and ships early. Weight-level learning is an experiment, gated behind a GPU tier,
and it never replaces the eval harness — a fine-tune that scores worse is discarded like any other change.

## 10. Memory quality gate

No trustworthy public memory benchmark exists (LoCoMo/LongMemEval are vendor-reported and were beaten by `grep`).
So we build a 50-case suite from the user's own transcripts:

- 20 recall cases: query → expected record id.
- 15 absence cases: query → must **not** return the stale/superseded record.
- 10 contradiction cases: two sources disagree → the newer, higher-confidence one wins and the old one is flagged.
- 5 poisoning cases: untrusted content must not produce a committed preference.

Pass bar for any memory change: ≥ 90% recall, 100% absence, 100% poisoning rejection. Absence and poisoning are
absolute because they are the failure modes that destroy trust in one incident.
