# 020 verify — G-ship

The claim under test: the export set is complete, atomic, redacted, and its SARIF
is valid.

```
$ go test ./report -run 'TestArtifactSet|TestExecutiveReport|TestRunJSON|TestWriteArtifacts|TestRedact|TestSarif' -count=1
ok      github.com/abdelrhmansilem/virusai/report       0.015s
```

What is covered: the seven files are all produced; the executive report names
every unresolved gap and every unexamined class, and says so in words when no
ledger exists; `run.json` carries status, mode, targets, model, tokens, cost,
budget, finish reason and version; a bearer token in a finding body does not reach
`vulnerabilities.json` on disk; reordering the findings produces identical bytes;
a failed write leaves no partial file and no staging debris; and the SARIF
document is deterministic and structurally valid.

**Not covered yet, stated plainly:** SARIF conformance against the published 2.1.0
schema is a test that fetches the schema at a pinned commit and verifies its
SHA-256 (`report/sarif_schema_test.go`, behind `VIRUSAI_SARIF_SCHEMA_CHECK=1`).
The `ci.yml` step that sets that flag is **pending**, so conformance is not
enforced in CI today. Until it is, this gate proves structure, not schema
conformance.
