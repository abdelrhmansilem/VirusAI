# Headless runs and CI

`virusai scan` runs one hunt without the desktop shell and exits with a code a
pipeline can read. It is a front end, not a second engine: it starts the same
planner and workers the app starts, under the same scope gate, and writes the
same artifacts the app's export produces.

## Usage

```
virusai scan \
  --scope scope.yml \
  --profile 3 \
  --budget-tokens 500000 \
  --budget-turns 200 \
  --timeout 30m \
  --run-dir out/
```

| flag | meaning |
|---|---|
| `--scope` | the scope file (required); see below |
| `--profile` | LLM profile id to run on (required) |
| `--budget-tokens` | maximum tokens for the run (required, no default) |
| `--budget-turns` | maximum model turns for the run (required, no default) |
| `--timeout` | wall-clock limit, e.g. `30m` (required) |
| `--run-dir` | where the artifacts go (required) |
| `--mode` | `quick`, `standard` (default), `deep` or `diff` |
| `--data` | runtime data directory, as the server's `-data` |
| `--pg`, `--pg-port`, `--pg-home` | database source, as the server's flags |
| `--json` | JSON lines on stdout; the default follows the terminal |

There is no flag that widens scope or skips a check, and an unknown flag is an
error rather than something quietly ignored. A run that needs one of those is a
run that should not happen.

## The scope file

YAML, or JSON (which is YAML's subset):

```yaml
targets:
  - https://app.example.com/login
  - 198.51.100.10
scope:
  - example.com
  - 198.51.100.0/24
exclude:
  - staging.example.com
```

`scope` is what authorises work, `targets` is what the run is for, and `exclude`
takes hosts back out. Entries are classified by the same parser the company
scope uses, so a bare public suffix or an over-broad network is refused here for
the same reason it is refused there. A target the file does not cover is a
refusal, not a warning: the run never starts.

The file is also written into a company scope, so the engine's own target gate
enforces exactly the declaration the operator wrote.

## Exit codes

| code | meaning |
|---|---|
| 0 | the run finished, closed its coverage, and found nothing |
| 1 | the run did not finish (timeout or fatal error) |
| 2 | the run finished with at least one validated finding |
| 3 | the run finished, found nothing, and did not close its coverage |
| 4 | the scope was missing or unusable; nothing ran |

Only 0 is a pass, and nothing but a complete, clean run produces it. Codes 1 and
2 keep the meaning they have in Strix's contract, so a wrapper written against
that reads the same thing; 3 is the state that contract had no number for.

Exit 0 means "no findings in what was analyzed", not "nothing is wrong" - what
was analyzed is in `run.json` and `coverage.json`.

**Exit 3 with `token_usage: 0` and no coverage entries means nothing was
analyzed.** That is what a provider that never answered looks like from
outside: the run has no work to show and no coverage to claim. Treat it as a
failed run, not as a quiet one.

## Artifacts

`--run-dir` receives the same set the desktop export writes:

- `penetration_test_report.md` - the human report, findings then the gaps the run did not close
- `vulnerabilities/<severity>_<title>__<id>.md` - one file per finding
- `vulnerabilities.json`, `vulnerabilities.csv`
- `findings.sarif`
- `coverage.json` - the ledger, including what was never examined
- `run.json` - status, mode, targets, model, token usage, the budget the run was bounded by, and why it stopped

Each file is staged and renamed into place, so a reader never sees a half-written
artifact, and secrets are redacted on the way out. `run.json` carries
`budget_tokens` and `budget_turns`, not a dollar figure: the engine bounds a run
in tokens and turns, and a cost it cannot measure is left out rather than written
as zero.

## In CI

```yaml
- uses: actions/checkout@v4
  with:
    fetch-depth: 0        # diff mode needs the full history
- run: |
    virusai scan --scope scope.yml --profile 3 \
      --budget-tokens 500000 --budget-turns 200 --timeout 30m \
      --run-dir out --mode diff
- uses: actions/upload-artifact@v4
  if: always()
  with:
    name: virusai-run
    path: out
```

Upload with `if: always()`: a run that failed is the run whose artifacts matter
most. Diff mode refuses a shallow clone instead of scanning everything, which is
why `fetch-depth: 0` is not optional there.
