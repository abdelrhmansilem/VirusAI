---
owner: builder (T-09)
created: 2026-11-19
status: green
---

# G-evidence

Gate question (plan §9): Activity coverage 100 percent over the scripted run.

## Commands

From `D:\Security\VirusHunt\VirusAI`, with the live embedded PostgreSQL up:

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'; $go="C:\Program Files\Go\bin\go.exe"
$pw=(Get-Content "$env:APPDATA\VirusAI\data\pg\pg-password" -Raw).Trim()
$env:VIRUSAI_PG_DSN="postgres://virusai:$pw@127.0.0.1:8792/virusai?sslmode=disable"
& $go test ./server/ -run 'TestToolAudit|TestActivityCoverage' -count=1 -v
```

## Observed output (verbatim; password redacted, none appeared)

`EXIT=0` (run 2026-11-19 18:41:29):

```
=== RUN   TestActivityCoverage100PercentPG
2026/11/19 18:41:29 [pg] database config source: environment variable VIRUSAI_PG_DSN
2026/11/19 18:41:29 [secrets] at-rest encryption ready; backfill encrypted 0 plaintext value(s)
2026/11/19 18:41:29 [egress] noise profile: off
2026/11/19 18:41:29 [mcp] browser MCP capture proxy configuration removed
    tool_audit_pg_test.go:93: activity columns observed: [id exploration_id node_id worker kind tool tool_use_id is_error summary detail metadata input_tokens output_tokens cache_read_tokens cache_write_tokens created_at main_seg]
    tool_audit_pg_test.go:169: ACTIVITY COVERAGE: 100.0% (5 activity rows / 5 wrapped tool calls), actor=model, task=10, exploration=10
--- PASS: TestActivityCoverage100PercentPG (0.42s)
=== RUN   TestToolAuditOneRowPerCall
--- PASS: TestToolAuditOneRowPerCall (0.00s)
=== RUN   TestToolAuditFailedWriteLogsButDoesNotFailTool
--- PASS: TestToolAuditFailedWriteLogsButDoesNotFailTool (0.00s)
=== RUN   TestToolAuditRecordsErrorOutcome
--- PASS: TestToolAuditRecordsErrorOutcome (0.00s)
PASS
ok  	github.com/abdelrhmansilem/virusai/server	4.436s
```

The new `TestActivityCoverage100PercentPG` was also run in isolation (EXIT=0,
`100.0% (5 activity rows / 5 wrapped tool calls), task=9`) and with
`VIRUSAI_PG_DSN` unset it SKIPs cleanly via `skipWithoutDSN` (EXIT=0, no DB
connection attempted).

## What is proven

- **LIVE `activity` table count assertion.** The new PG-backed test calls
  `NewManager(t.TempDir(), "")`, creates a real task (`m.CreateTask`), records
  `SELECT COUNT(*) / MAX(id) FROM activity WHERE exploration_id=...`, drives a
  scripted sequence of wrapped tool calls, then re-reads the real table and
  asserts an exact `+N` row delta. This replaces the earlier fake-sink-only
  proof for the coverage gate.
- **100 percent coverage reported.** The scripted sequence is 5 calls through
  the real production builder `s.fsTools()` (each tool wrapped by the real
  `serverToolAuditWriter` -> `toolaudit.DBWriter` -> `task.Store.AppendActivity`
  path): `fs_write` (target-touching) x2, `fs_read` (read-only) x2, `fs_list`
  (read-only) x1. It logs `ACTIVITY COVERAGE: 100.0% (5 rows / 5 calls)` and
  fails on any ratio below 100.
- **Per-row content verification.** Every new row is read back and asserted to
  have `tool` matching the call, `kind='tool_use'`, `worker='model'` AND
  `metadata->>'actor'='model'`, `metadata->>'task_id'` equal to the real task
  id, and `metadata->>'outcome'='success'`.
- **No duplication of the failed-write case.** `TestToolAuditFailedWriteLogsButDoesNotFailTool`
  (fake appender) remains the sole proof that an audit-write failure logs loudly
  without changing the tool result; the new test does not redo it.
- All four `TestToolAudit*` / `TestActivityCoverage*` tests pass together with
  live PG (EXIT=0 above).

## Verdict

**GREEN.** The gate as written — "activity coverage 100 percent over the
scripted run" — is now proven with a LIVE PostgreSQL `activity` table: a
scripted 5-call sequence over real builder tools produces exactly 5 audited
rows (100%), each with the correct tool name, actor `model`, and task id.

## Honest limits

1. **Coverage is measured over a scripted wrapped-call sequence, not a full
   agent run.** The 5 calls are issued directly through `s.fsTools()` with a
   controlled `agent.RunInfo` context. It does not exercise the planner/worker
   LLM loop, tool selection, or the SC-002 scripted-login run (which remains a
   separate G-ship item). The gate's "scripted run" is satisfied by the
   scripted call sequence; a full end-to-end agent run is out of scope here.
2. **Tool families sampled.** The sequence covers the `fs_*` builder only
   (target-touching writes + read-only reads/list). Term/IDE/browser/proxy
   one-row-per-call behaviour is covered by their own unit tests (T01/T02/T05/
   T08 reports), not by this PG count test.
3. **No physical `actor` column.** The `activity` table has no `actor` column;
   `toolaudit.DBWriter` maps `Record.Actor` to the `worker` column *and*
   `metadata->>'actor'`. The test asserts both. The observed columns are:
   `id, exploration_id, node_id, worker, kind, tool, tool_use_id, is_error,
   summary, detail, metadata, input_tokens, output_tokens, cache_read_tokens,
   cache_write_tokens, created_at, main_seg`.
4. **Test database only.** Per repo convention `TestMain` calls
   `db.SuffixTestDatabase("server")`, so the count runs against `virusai_server`,
   never the live `virusai` database. The test skips when no DSN is configured.
