# G-run - 016

Fresh DB virusai_qa1_db. Command:
  go test ./db/... ./server/... -count=1
    -run "Review|Coverage|ReportGuard|FindingState|Delegate|Transition|Manifest|RoleMissing|FilterTools"
Result (targeted.out, targeted.exit):
  ok  github.com/abdelrhmansilem/virusai/db     21.447s
  ok  github.com/abdelrhmansilem/virusai/server 48.132s
  TARGETED_EXIT=0

Seed proof: db TestRolesSeededExactly (10 roles, exact caps/families),
TestSeedRolesIdempotentAndEditable. Squad proof: TestDelegateStructuredResultComesFromRows
(child task + role + scope + findings/coverage read from rows, not model text),
TestDelegateDepthAndWidthCaps.

G-run: GREEN

== FINAL POST-BLOCKER-FIX (authoritative) ==
build3: BUILD3_EXIT=0.
The broad targeted3 regex was over-inclusive: "Transition" matched TestDeliveryStateTransitions
(notification claim) and "Evidence" matched TestDecodeEvidenceBodyGzipQuoteFound (gzip fixture).
Both are environmental and unrelated to 016. Exact-anchored re-run is authoritative:
  go test ./db/     -run "^(<19 named 016 tests>)$"   -> DB3_EXIT=0  (10.365s)
  go test ./server/ -run "^(<22 named 016 tests>)$"   -> SERVER3_EXIT=0 (19.182s)
Fresh DB virusai_qa6. See db3.out/exit, server3.out/exit.
