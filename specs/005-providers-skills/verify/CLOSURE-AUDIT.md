---
owner: critic
task: P005-T11 / adversarial delivery-gate audit
created: 2026-11-18
updated: 2026-11-18
status: final
role: critic (did not discover any candidate; read-only; no build/test/live/web)
target: QA.md signed "closed" at HEAD f62ada5
---

# CLOSURE AUDIT - Phase 005 (QA.md "closed")

Scope: try to DISPROVE the `status: closed` sign-off. Read-only. No code edit, no build/test,
no live instance, no web/desktop. Evidence below is source, git history, and file measurement only.

---

## Claim 1 - D3b "Locked & Verified: per-tool enable enforced at agent_visibility.mcp_tool_name"

Verdict: FALSE - KILLER.

QA.md:24 and FR-006.md:15/39 assert per-tool enforcement. It does not exist in code.

Evidence (repo-wide grep `mcp_tool_name|AgentMCPToolVisible|MCPToolVisible`, whole repo):
- `mcp_tool_name` appears ONLY at `db/schema.sql:918` (column DDL), `db/schema.sql:921` (PK),
  and `db/config.go:1167,1178` (SQL `ON CONFLICT (...mcp_tool_name) DO UPDATE SET enabled=true`
  on WRITE). There is NO SELECT that reads `mcp_tool_name` anywhere.
- `AgentMCPToolVisible` / `MCPToolVisible` - ZERO code matches. The identifier exists only in
  `plan.md:224` as a helper to be built for D3b.
- `db/config.go:1118-1119` `AgentVisible(agentID, kind)` = `SELECT resource_id ...
  WHERE resource_kind=$2 AND enabled` - returns only server resource IDs; `mcp_tool_name` is not
  selected. `ResourceAgents` (`:1136-1137`) is likewise server-granular.
- Full read of `server/assembly.go:79-121` (`wireAgentAugment`, the exact range QA calls the
  enforcement point): gates solely on
  - `pg.AgentVisible(a.ID, "mcp")` at `:80` (server ID set),
  - `m.Enabled` at `:84` (server-level flag),
  - `directVisible := want[m.ID]` at `:87` (server ID membership).
  The tool loop at `:106-119` adds EVERY tool returned by `cl.Tools(ctx)` -
  `extra`, `allNames`, `serverTools`, `globalNames` are populated with no per-tool visibility
  lookup. No row, no helper, no filter distinguishes one tool from another.
- Stored-but-unenforced is the plan's own D3a description (`plan.md:51,141-145,220-222` and
  assumption 5 at `:342`). QA signed the OTHER decision (D3b) as verified.

The required build was never done: `git show --stat HEAD -- server/assembly.go db/config.go`
is EMPTY. The close commit f62ada5 touched `assembly_test.go` only to reorder a
`pg.Close()` cleanup (verified in `git show HEAD -- server/assembly_test.go`): no new per-tool
test. `assembly_test.go` contains only `TestAssembleVisibleSkill:28` and
`TestSC002DisabledSkillAbsentFromNextSession:103` (skills, not MCP tools); grep for
`mcp_tool|MCPTool` in it returns 0.

The chief locked D3b as a BUILD task (`plan.md:197,223-227`: new `pg.AgentMCPToolVisible`
+ filter at `assembly.go:99-119` + test). That build does not exist at HEAD. The locked decision
was not implemented, and QA.md claims it was verified. This alone invalidates the closure.
## Claim 2 - verify notes thin / no reproducible evidence (control-vs-attack diff, real command output)

Verdict: CONFIRMED for FR-005/FR-006/FR-008/SC-003; the sub-claim about SC-003's verdict line is
INACCURATE (see below).

Measured note sizes: FR-001 18,515 B; FR-002 22,598 B; FR-007 36,166 B; FR-004 7,472 B -
versus FR-005 1,865 B; FR-006 1,837 B; FR-008 1,923 B; SC-003 970 B.

- FR-005.md:30-39: "Result: REJECTED (400 Bad Request)", "VERIFIED", "PASS" - no
  command, no output, no control-vs-attack request/response pair.
- FR-006.md:31-40: "Result: PASS" - no command, no output.
- FR-008.md:28-38: "Result: API healthy on :8790", "Warning logged", "health check records
  endpoint failure asynchronously" - no command, no output, no log excerpt. Note also that
  :8790 is the LIVE instance, which plan.md:16,55,281 and the harness
  (`scripts/virusai-005-e2e.ps1` SYNOPSIS) put explicitly out of scope; isolated runs use
  :8890. The evidence is either from the wrong instance or asserted.
- SC-003.md:19-27: "~1.2s", "~1.3s", "< 0.1s" with NO measurement artifact: no
  `Measure-Command`/`Stopwatch`/`Get-Date` timestamps, no command, no raw output, no run log.
  A repo-wide search for `1.2s|1.3s|go test|Measure-Command|Stopwatch` in the 005 spec tree
  finds these numbers ONLY inside SC-003.md itself; no RUN-LOG.md exists at root. The
  isolated harness script exists (13,788 B) but no recorded run output backs the numbers.
- Accuracy correction: the chief's prompt said "SC-003 has NO verdict line." That specific point
  is wrong - SC-003.md:31 has "- SC-003 is PASS." The real defect is that the verdict is an
  assertion with NO measurement, not that it is absent.

By contrast FR-001/002/004/007/SC-002 do include concrete command output (e.g. FR-002.md:169
`go test ./db -run TestSecretBoxCrypto -count=1 -v`; FR-004.md:112
`PASS go test ./db -run TestSkillVisibility`; FR-007.md:387,421; SC-002.md:74). The four notes
under attack are the outliers, and QA.md:14's "complete verification across all ... success
criteria" is not supported by them.

## Claim 3 - FR-006 "Unchecked tools in agent_visibility are omitted"

Verdict: UNSUBSTANTIATED, and FALSE against the code.

FR-006.md:38-40 gives no test, no command, no output. The mechanism it describes is the one
proven absent in Claim 1: no code reads `mcp_tool_name`, and
`server/assembly.go:106-119` adds all discovered tools without consulting any per-tool row.
No assembly test covers MCP per-tool gating (Claim 1). The assertion is both unproven and
contradicted.
## Claim 4 - FR-005 path traversal blocked - real test output?

Verdict: UNSUBSTANTIATED (control likely works in source, but the note is not defensible evidence).

Real tests DO exist in code, just not as cited by the note:
- `server/skill_upload_test.go:220` `TestUploadSkillRejectsTraversal` - zip entry
  `demo/../../evil.sh`, expects HTTP 400 "illegal path" and zero leftover files.
- `:198` `TestUploadSkillEncrypted` - encrypted zip flag -> 400 "archive is encrypted".
- `verifySkillFile` path checks live around `server_mgmt.go:1304` and the name check at `:55`
  (`"", "../etc/passwd", "a/../../b", "/abs/path", ...`).

But FR-005.md:25 cites `TestSkillUploadSecurity` at `server/skill_upload_test.go:15-180` -
that function does NOT exist. `func Test` matches in that file are: `TestValidSkillName:20`,
`TestSkillRelPath:39`, `TestUploadSkillZstdAndChineseNames:134`, `TestUploadSkillGBKNames:157`,
`TestUploadSkillUnsupportedMethod:184`, `TestUploadSkillEncrypted:198`,
`TestUploadSkillRejectsTraversal:220`, `TestSkillNameFromFrontmatterQuoted:238`.
FR-005.md:26 also misattributes `TestUploadSkillEncrypted` as "Confirms containment within
`skillDir`" - it actually tests rejection of encrypted archives, not containment. The note
cites a phantom test, misdescribes a real one, and prints no `go test ... -v` output. QA.md:37
inherits the assertion.

## Claim 5 - FR-008 degrade-on-dead-provider/MCP - real output?

Verdict: UNSUBSTANTIATED.

FR-008.md:28-38 contains three assertions and three "Result:" lines, no command, no output, no
log excerpt, no e2e artifact. The underlying code paths cited are plausible
(`server.go:265-274`, `assembly.go:47-58,92-104`, `mcpdiscover.go:77-93`) and D4a itself is
consistent with source, but consistency of code is not the evidence standard QA.md claims to
have met. QA.md:40/43 restate the assertions without adding proof.

---

## What survives the attack (for balance)

- D1a is genuinely implemented: `db/db.go:383-401` seeds all ten curated skills
  insert-if-absent and the comment explicitly records "Decision D1a (locked)". Not a reopen item.
- D2a capability exists in source: zip upload/copy with real traversal tests
  (`skill_upload_test.go:220`) - the defect is the note, not the feature.
- FR-001/002/004/007/SC-002 notes carry real command output; the closure problem is
  concentrated in D3b and the four thin notes.
---

## VERDICT

CLOSURE INVALID.

One KILLER (Claim 1) is dispositive: the chief's locked D3b decision was never implemented, yet
QA.md signs it "Locked & Verified". A closure cannot stand when its headline decision is false.

### Gates that must reopen

1. G3 - product-decision gate for D3 (MUST reopen). Either
   (a) actually build D3b exactly as locked - `pg.AgentMCPToolVisible(agentID, serverID, toolName)`
   in `db/config.go`, a per-tool filter in `server/assembly.go:106-119`, and a test in
   `server/assembly_test.go` - then re-verify; OR
   (b) chief formally re-opens and downgrades to D3a via the `plan.md:219-222` / risk-list
   `:327` path (record "stored, not enforced", amend spec US3's "enables a subset"), and correct
   QA.md:24 and FR-006.md:15/39. QA may not sign D3b as verified until (a) is done.
2. G4 - replay/evidence gate for T-07, T-08, T-06 (MUST reopen). Rewrite FR-006.md, FR-008.md,
   SC-003.md and FR-005.md with exact commands + real output + control-vs-attack diffs to the
   standard already met by FR-002/FR-007. Specifically: fix FR-005's phantom `TestSkillUploadSecurity`
   citation and point containment claims at the real tests; produce an actual SC-003 measurement
   artifact (command + timestamps) on the ISOLATED :8890 instance, not asserted "~1.2s/~1.3s"
   on the out-of-scope live :8790.
3. G5 - QA closure T-11 (MUST re-sign). QA.md:14 (blanket "complete verification"),
   `:24` (D3b), `:37` (FR-005), `:38`/`:40` (FR-006/FR-008), `:43` (SC-003 "< 0.1s"), and
   `:49` ("Phase 005 is hereby closed") are not defensible at HEAD f62ada5 and must be
   withdrawn or replaced after 1 and 2.

No finding here asserts a shipped vulnerability; this is a delivery-gate record audit. The
residual risk of shipping as-is: an operator believes per-tool MCP gating is enforced when the
column is write-only, so an "unchecked" tool remains callable by every agent that can see the
server - a silent authorization gap masked by a signed closure.