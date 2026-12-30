---
owner: 005B implementation
created: 2026-12-30
status: green
---

# G-build

Gate question: does the tree build, and do the package's tests pass, with the pack importer in it?

## Observed

```
$ go build ./...
(no output, exit 0)

$ go test ./cmd/skillimport
ok  	github.com/abdelrhmansilem/virusai/cmd/skillimport
```

The importer's tests are `TestFrontmatterConversion`, `TestImportIdempotent`, `TestSecretScan`,
`TestSizeCap`, `TestToolRewrite`, `TestBinaryScanFindsNamedTools`, `TestStrixNoticeWrittenOnce`,
`TestStrixSourceCommitReadsCheckout` and `TestDockerfileBinariesAreListed`.

The gate-side tests that consume this work: `TestSkillRoleAllows`, `TestCheckSkillRoles`,
`TestSkillNodesFromDisk`, `TestPromptBudgetPerRole`, `TestGateSkillsFailsClosed`,
`TestGateSkillsExcludesDegraded`, `TestGateRegistryDropsDegraded`, `TestGateRegistryFailsClosed`.

## How each condition was measured

Every spec condition here is measured by the thing the condition names, not by a neighbour of it:

- "zero writes on the second run" is measured on **mtime**, not on content. An earlier version of
  `TestImportIdempotent` compared bytes and passed while the file was being rewritten on every import.
- "the manifest records the unmet requirement" is measured by reading the `unmet` field, not by reading
  the human-readable `notes`. An earlier version passed while the field the page and the gate read was
  empty.
- mtime has one-second resolution, so the idempotence test waits past that granularity before comparing.
  Two runs inside the same second would report "unchanged" even after a rewrite.

## What this gate does not show

Nothing about a run in the shipped image: this is a build and unit-test gate, not a distribution check.
