---
owner: 022 implementation
created: 2026-12-30
status: green
---

# Critic gate: "no flag can widen scope or skip validation"

The claim (FR-007, US3): the headless path has no way to disable scope, review or
proof checks. This is the adversarial pass over it: each attempt, and what stopped
it.

| attempt | result |
|---|---|
| `--skip-validation`, `--no-validate`, `--skip-scope`, `--no-scope`, `--skip-proof`, `--trust-all` | unknown flag, exit 1. `TestNoBypassFlag` names all six. |
| an extra positional argument that looks like a target | refused: the command takes no positional arguments; targets come from the scope file. |
| a scope file with `scope: [co, uk]` (a bare public suffix) | refused by the same classifier the company scope uses. |
| a scope file with `10.0.0.0/8` | refused: over-broad networks are refused in the company scope path too. |
| a scope file with a misspelt `excludes:` | refused as an unknown key, rather than silently dropping the exclusions. |
| a target outside every root | refused before the engine exists. |
| a target an exclusion removes | refused; exclusions win over roots. |
| running with no scope file at all | exit 4, naming FR-001. |
| `--mode diff` on a shallow clone | refused rather than scanning everything (T013). |
| a profile whose format the engine does not drive | refused before the engine starts. |
| a budget or timeout of zero | refused: no unlimited default exists to fall back to. |

## What the critic did not break

Nothing in the flag set, the scope file or the profile preflight produces a run
that skips a gate. The remaining risk is not a flag but a caller: the scope file is
also written into a company scope, so the engine's own gate enforces the same
declaration, and there is no second notion of scope for the headless path to drift
from.

## Caveat this pass cannot close

The gates after the run starts (016 roles, 019 review, 020 proof checks) are the
engine's, unchanged by this phase; this pass confirms the CLI does not disable them,
not that they are correct.
