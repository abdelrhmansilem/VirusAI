---
owner: 022 implementation
created: 2026-12-30
status: not run
---

# G-ship

Gate question (plan §Gates): does the shipped action gate a pull request in a
fixture repository?

## Status: not run

This gate needs a GitHub runner: the workflow at `.github/workflows/virusai-scan.yml`
has to check out a repository, build the engine, run the scan in diff mode and
upload the artifacts. Nothing in this sandbox can execute it, and a local
approximation would not answer the question the gate asks.

## What it will check when it runs

1. A pull request with full history runs the scan in diff mode and the job's
   verdict follows the exit code alone.
2. A shallow checkout is refused by the CLI (T013) rather than scanning
   everything, and the job fails rather than passing on a full scan.
3. A run that exits 3 or 1 fails the job; only exit 0 passes.
4. The run directory is uploaded with `if: always()`, including on failure.
5. A repository with no scope file skips with a notice instead of running against
   nothing.

## Until then

The workflow is validated as YAML and its step conditions read back (eight steps,
the scan gated on the scope check, the upload and summary gated on the same, the
failure step on the scan's outcome). That is structure, not behaviour, and the
difference is the point of this file existing with status `not run`.
