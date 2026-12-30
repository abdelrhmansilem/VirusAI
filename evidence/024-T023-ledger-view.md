# 024 T023 - the ledger view

**Change**: the page `web/src/app/(main)/function/ledger/page.tsx`, its API module
`web/src/lib/api/ledger.ts`, the types in `web/src/lib/types.ts`, a sidebar entry, and a mock stub.
Stacked on #110 (`feat/024-t022-ledger-query`), whose response it renders.

## What it shows

A group per root cause, each with its candidate and submission counts, and inside it one row per
candidate: class, target, owning family, state, the actors who submitted it with `new` or
`duplicate`, the evidence paths, and when it was first seen and last submitted. The header carries
the totals from the response.

Two readings the page is built around. One candidate with several submitters is several agents
finding the same thing, and that is what the ledger is for. Two candidates in one group are the
same cause on different targets: the page groups them and says in its own copy that merging them
is a reviewer's call, because a merge is a judgement and cannot be undone by reading the ledger.
A candidate whose class no family owns is labelled `unowned class` rather than left blank, which
is the FR-003 state made visible.

Read-only. Candidates arrive through the submit endpoint the engine's tools call; nothing here
writes.

## Acceptance: screenshot evidence

`ledger-view.png` was taken with `NEXT_PUBLIC_MOCK=1 npx next dev` and shows: the header with
"2 root causes / 3 candidates / 4 submissions", the group "the q parameter is concatenated into
the query" holding two candidates across two targets with `recon-a (new)` and
`family-injection-b (duplicate)` on the first, the second group "the invoice id is not
ownership-checked" with one candidate, and "Candidate Ledger" selected in the sidebar.

**What that screenshot is not.** It renders the mock stub in `web/src/lib/mock/handler.ts`, not
the engine. It is evidence that the page renders the documented shape correctly; the data path is
the Go endpoint covered by T022's tests.

## Frontend checks

| Command | Exit | Result |
|---|---|---|
| `npx tsc --noEmit` | 0 | no type errors |
| `npx biome check` (changed files, after `--write`) | 0 | no errors |
| `npm run build` | 137 | **killed by the sandbox**, out of memory at Next's "Running TypeScript" step, twice, including with `NODE_OPTIONS=--max-old-space-size=1200` |

The build did not pass here and is not reported as passing. The sandbox has about 2 GB and the
build's own type check is the same compiler and config as `tsc --noEmit`, which does pass, so the
likely reading is memory rather than a type error; CI's web job runs the real `npm run build` and
that is where it is verified.

No Go code in this PR, so no Go test result to report.
