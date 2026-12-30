---
owner: 005B implementation
created: 2026-12-30
status: green
---

# Critic pass: the provenance and prompt-budget claims (T018)

Adversarial read of the two claims this phase rests on. For each: what is claimed, what would falsify it,
and what was found.

## Claim 1 - "every imported skill has real provenance"

**Would be falsified by:** a row with a commit that was typed rather than read; a sha256 that does not
match the file on disk; a pack shipped without the Apache-2.0 change statement.

**Checked:**

- The commit in `skills/strix/NOTICE` is the full 40-character `a1ccf777d80e812edf23fc8b82bdc17def6143ac`,
  read with `git rev-parse HEAD` in the checkout. `--source-ref` was `a1ccf77` (short) and was not used,
  which is the proof the value came from git and not from the flag.
- `sha256` is computed over the converted `SKILL.md`, so it detects drift after import.
- `skills/strix/NOTICE` exists and carries the change statement; the repository `NOTICE` points at it.

**Found:** the first version of the importer wrote no NOTICE at all, and the repository NOTICE covered only
the lifecycle table ported from `strix/core/agents.py`. Distributing modified Apache-2.0 material without
the statement is a licensing failure, not a documentation gap. Fixed in T011.

**Residual risk:** `git rev-parse` proves the commit of the working tree it read, not that the tree was
clean. An import from a checkout with local modifications would record the commit and import the modified
content. The manifest's per-file sha256 is what catches that later, not the commit.

## Claim 2 - "a re-import writes nothing"

**Would be falsified by:** an mtime change on the second run.

**Checked:** two consecutive imports of the same source into the same destination, comparing mtimes of
`library.json` and `strix/NOTICE`.

**Found, twice:**

1. The first version compared *bytes* and the manifest was rewritten every run because `imported_at` was
   set to `now`. Bytes differed by a timestamp; the file was touched every time.
2. After fixing that, the test still passed for the wrong reason: two runs inside the same second produce
   the same mtime even after a rewrite. The test now waits past the one-second granularity, and a
   re-import of unchanged content keeps its original `imported_at`.

This is the third instance today of a test measuring something next to the requirement - after the
Postgres-backed tests that were skipping, and the `unmet` field that existed but was never written. The
rule that comes out of it: **measure the condition the spec names, in the units it names - "zero writes"
means mtime, not content.**

## Claim 3 - "the pack cannot blow the prompt budget"

**Would be falsified by:** a role whose worst-case five skills exceed 24 KB of descriptions.

**Checked:** `TestPromptBudgetPerRole` takes, per role, the five most expensive descriptions that role may
carry. Measured: manager/qa 2,652 B, webapp 2,632, cloud 2,418, api 2,003, recon 1,643, reporter 1,449,
validator 923, mobile 532, critic 395 - against 24,576 B.

**Found:** the headroom is about nine times, and it is structural rather than lucky: five skills times the
500-character description clip plus name overhead is about 2.8 KB. The budget only binds if the spawn cap
or the clip moves, which is exactly the change the test exists to catch.

**Residual risk:** the test measures the shipped library, not the Strix pack (which is not imported into
the repository). The arithmetic above is why that does not change the answer - the cap bounds the prompt,
not the pack size - but if the spawn cap rises, this reasoning has to be redone rather than assumed.

## Claim 4 - "a degraded skill is never offered to an agent"

**Would be falsified by:** a degraded skill appearing in the registry an agent is handed.

**Checked:** `TestGateRegistryDropsDegraded` builds a real registry from a real skills directory with one
`ok` and one `degraded` skill and asserts only the `ok` one survives; `TestGateRegistryFailsClosed` covers
the no-role and corrupt-manifest cases.

**Found:** before T013 nothing enforced this at all - the registry was built straight from the DB binding.
A degraded skill was listed and loadable, and 005A FR-005 was a sentence with no code behind it.

## What this pass did not cover

The frontend half of T016 was never rendered (no `node_modules` here), so the pack filter and the status
badge are reviewed but not observed. That is recorded in G-ship rather than claimed as verified.
