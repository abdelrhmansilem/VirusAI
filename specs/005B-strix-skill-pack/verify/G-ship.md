---
owner: 005B implementation
created: 2026-12-30
status: not run
---

# G-ship

Gate question: does a shipped build carry the pack, the NOTICE and the manifest?

## Status: not run

Shipping needs a build produced by CI and an artifact that can be inspected after it is built. This branch
cannot produce one: no release build was run here, and the web job's `npm run build` never executed in this
environment (`web/node_modules` is absent).

## What would have to happen for this to turn green

1. Run the importer as part of the build (or commit its output) so `skills/strix/**` and
   `skills/library.json` exist in the artifact.
2. Assert `skills/strix/NOTICE` is present in the artifact and names the commit that was actually imported.
3. Assert the manifest's row count matches the number of `SKILL.md` files shipped, so a partially copied
   pack cannot ship silently.
4. Open the Skills page from that build and confirm the pack filter lists the pack - the frontend half of
   T016 has never been rendered, only reviewed.

## The frontend, stated plainly

**Anything in the UI for this phase was read, never rendered.** The pack filter, the counts and the status
badge in `web/src/app/(main)/system/skills/page.tsx` have been reviewed as source only. They have never
been displayed by a browser, in this environment or anywhere else.

The CI web job runs `npm run build` in `web/`, which type-checks and compiles the page - that is a real
check of the TypeScript, and it is the reason the code is not simply unverified. But a successful build
does not render the page: it produces a compiled bundle, not a screenshot. So a green web job proves the
page compiles and says nothing about whether the filter looks right, whether the counts read correctly, or
whether the badge fits next to a long skill name. Those stay unverified until someone opens the page.

## Why a not-run is written down

An implied green here would be a claim that a shipped artifact was inspected, and it was not. The
difference between "not run" and "passed" is the whole point of this file existing.
