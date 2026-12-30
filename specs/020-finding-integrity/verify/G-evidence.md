# 020 verify — G-evidence

The claim under test: what a finding says it proved is checked against the bytes
that were actually captured, before the finding is written.

```
$ go test ./evidence -run 'TestEnforceRefusesBeforeWrite|TestShadowRecordsOnly|TestValidQuoteWrites|TestNotAssessedPolicy' -count=1
ok      github.com/abdelrhmansilem/virusai/evidence     2.027s
```

- Enforce mode: a finding the gate cannot verify is refused, and no row is
  written (`TestEnforceRefusesBeforeWrite` counts the rows afterwards).
- Shadow mode: the finding is written and the verdict is stored with it, with a
  note saying enforce would have refused it (`TestShadowRecordsOnly`).
- A quote that is not in the bound response body is not verified; POE below L3 is
  not verified; no proof traffic bound is not verified. These are the rules
  `assessVerificationFromBindings` already applied, now run before the write.
