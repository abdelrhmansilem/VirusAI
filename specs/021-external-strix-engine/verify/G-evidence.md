---
owner: builder (T028)
created: 2027-01-02
status: green
---

# G-evidence

Gate question (plan §9): what the engine reports becomes evidence that can be reviewed and re-checked - a candidate with a task id, the run's files hashed and attached, a score recomputed rather than copied, and a refusal that keeps its reason.

## Commands

```bash
export VIRUSAI_PG_DSN='postgres://virusai@127.0.0.1:55433/virusai_test?sslmode=disable'
go test -count=1 ./server \
  -run 'TestEvidenceAttached|TestIncompleteNotFiled|TestCandidateActor|TestCvssRecomputed|TestTwoRecordsInOneImport|TestRefusedRecordIsRecorded|TestStrixImportsView' -v
go test -count=1 ./db -run 'TestExternalScansSchema|TestLabAllowlistEntries' -v
```

## Observed output (verbatim, trimmed)

```
--- PASS: TestCandidateActor (0.08s)
--- PASS: TestCvssRecomputed (0.06s)
--- PASS: TestIncompleteNotFiled (0.08s)
--- PASS: TestEvidenceAttached (0.07s)
--- PASS: TestRefusedRecordIsRecorded (0.07s)
--- PASS: TestTwoRecordsInOneImport (0.07s)
--- PASS: TestStrixImportsView (0.06s)
```

```
--- PASS: TestExternalScansSchema (0.17s)
--- PASS: TestLabAllowlistEntries (0.06s)
```

Both commands exit 0.

## What the cases hold

- **The row is a candidate, not a finding**: `TestCandidateActor` asserts `found_by='tool'`, `lifecycle_state='candidate'`, the scan's task id, `verification_status='unverified'`, and zero rows past candidate for that task.
- **The score is 020's**: `TestCvssRecomputed` imports a record whose own severity word says `low` and asserts the stored row reads `critical` at 9.1 from the eight metrics, with a canonical CVSS 3.1 vector.
- **A short report cannot be filed**: `TestIncompleteNotFiled` asserts the `incomplete_import: missing ...` note names both missing fields and that the transition to `reported` is still refused with a reason.
- **The run's files are attached**: `TestEvidenceAttached` asserts both artifacts arrive in the finding's evidence event with a 64-character sha256 and a real size, and that a second import of the same request lands on the same candidate and the same ledger row.
- **A refusal is recorded, not dropped**: `TestRefusedRecordIsRecorded` asserts the ledger keeps `refused` with the unknown CVSS metric named, and `TestStrixImportsView` asserts the panel's read shows that reason with no finding attached.
- **The import ledger's own constraints hold** (`TestExternalScansSchema`): one live scan per task, a closed status set, a unique `(scan_id, external_key)`, and a duplicate allowlist entry refused.

## What this does not prove

The artifacts hashed here are the bridge's report files as the tests write them. A real engine run's directory is not in this evidence, because no engine has run: the runner is T010-T014, and `G-run.md` says what will be recorded when it lands.
