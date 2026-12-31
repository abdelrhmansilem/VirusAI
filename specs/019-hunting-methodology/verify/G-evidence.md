# G-evidence — 019 hunting methodology

Date: 2026-12-31 | Base: `main` at `f0e0ad6`

| Claim | Where it lives | What verifies it | Verdict |
|---|---|---|---|
| A validation review needs a PoC **and** a clean-session replay | `db/finding_artifacts_test.go:12` `TestReporterNeedsReplay` | that test | PASS |
| A finding whose proof does not bind is refused before the row exists, in enforce mode | `server/finding_gate.go`, `server/finding_gate_critic_test.go` | `TestCriticEnforceRefusesAQuoteNotInTheBody`, `...AQuoteFromAnotherExchange`, `...AShortQuote`, `...NoProofAndLowPOE` | PASS |
| Evidence from another task cannot verify this one | `server/finding_gate.go` (`evidenceAttribution`) | `TestCriticCrossTaskTrafficBinding`, `TestCriticUnattributedTrafficIsRefused`, `TestCriticSupportingEvidenceFromAnotherTaskRefused` | PASS |
| A retest that reproduces the issue lifts an unjudged finding to verified | `db/finding_retests.go` | `TestRetestUpgradesUnjudgedToVerified`, `TestRetestFailedKeepsUnjudged` | PASS |
| The gate is judged in `shadow` by default, so a verdict exists without a refusal | `server/finding_gate.go` (`findingGateMode`) | `TestFindingGateMode`, `TestVerificationColumnsExistWithHonestDefaults` | PASS |
| The export set's size and hash come from the file on disk, not from the writer | `server/finding_exports.go` (`manifestOf`) | `TestManifestHashesTheFileOnDisk`, `TestTaskExportsManifestAndDownload` | PASS |

```
VIRUSAI_PG_DSN=postgres://virusai@127.0.0.1:55433/virusaiws?sslmode=disable VIRUSAI_PG_HOME=/workspace/pgsql16 \
  go test ./server -run 'TestCritic|TestVerificationColumnsExist' -count=1
ok  github.com/abdelrhmansilem/virusai/server  4.194s

VIRUSAI_PG_DSN=... VIRUSAI_PG_HOME=... go test ./db -run 'TestReporterNeedsReplay|TestRetestUpgradesUnjudged' -count=1
ok  github.com/abdelrhmansilem/virusai/db  0.892s
```

Both variables were set. The full record of the gate's own critic and validator passes is `specs/020-finding-integrity/verify/G-critic.md`; this file is the 019 view of the same evidence, and it does not claim more than that one.
