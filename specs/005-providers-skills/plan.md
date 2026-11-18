# Technical plan - phase 005: providers, curated skills and MCP servers

---
owner: planner
created: 2026-11-18
updated: 2026-11-18
status: draft
---

Read with `spec.md` (source of truth). Every statement about existing code below was read on disk at
HEAD `a817ce6` on 2026-11-18, not remembered. This is a closure + verification plan, not a
greenfield build: most of phase 005 already exists in the engine. A task that re-builds an existing
capability is a failed task, so tasks below are evidence/gap tasks unless a decision explicitly
opens a build.

No severity, no CVSS, no confirmed-finding language. The live instance on 8790/8791/8792 is never
read, restarted or written. The planner ran no build, test or scanner.

## 1. Objective and scope lock

Close the spec's FR-001..008 and SC-001..003 by (a) recording existing implementations with
file:line evidence, (b) building only the three genuine gaps, and (c) proving each acceptance
scenario on a second isolated engine. Execution order is by risk: harness, then the two
security-sensitive requirements (FR-002, FR-007), then product gaps (FR-004/5/6), then success
criteria, then UI handoff, then closure.

| Area | Chief / builder | Gemini (read-only here) |
|---|---|---|
| Go engine, `keys/`, `llmpool/`, `llmrec/`, `mcphttp/`, `guard/`, `intercept/`, `server/`, `db/`, `config/`, `scripts/`, Spec Kit records | owns implementation | - |
| `web/**`, `desktop/**`, `run-desktop.bat`, `specs/004-memory-projects/tasks.md` | - | owns; builder writes handoff notes only |

`D:\skills` (BugBountySkills, SecuritySkills, Skills, Skills-Repos, agency, Tools) is an import
source, not a runtime dependency. It is noted, not scanned. `skills/` (ten curated directories) is
the runtime root.

## 2. Coverage matrix - one row per surface x attack class, ordered by expected value

`covered-existing` = on-disk code/test proves the cell; `planned` = a task owns it; `needs-decision`
= the plan permits two outcomes and the builder must record the one taken; `out-of-scope` = explicit
non-goal. Every cell has an owner.

| # | Surface x class | Owner | Status | Evidence / value |
|---|---|---|---|---|
| 1 | Provider key -> at-rest disclosure / echo (FR-002) | builder T-02 | planned (dedicated verification) | Highest value: `db/secrets.go` seals `llm_profiles.api_key`; must prove no GET/log/test leaks it. |
| 2 | AI tool call -> scope-source bypass (FR-007) | builder T-03 | planned (dedicated verification) | `intercept/target_gate.go:66` reuses `ScopeAllowsHost`; must prove all tool paths actually traverse it. |
| 3 | Secret machinery write-only round-trip | existing (`db/secrets.go:81,168,264`; `server/secrets_api_test.go:15-83`) | covered-existing | Reuse, do not rewrite: `sealSecret`, `sealedJSON`, `InitSecrets`, `maskMCPEnv`. |
| 4 | Scope loader fail-closed | existing (`db/task_scope.go:296,336`; `server/manager.go:600`; `guard/guard.go:141`) | covered-existing | Same `ScopeAllowsHost` on proxy egress and AI target gate - control path for T-03. |
| 5 | Provider config / test / records (FR-001, SC-001) | existing (`agent/provider.go:209,276,347,600`; `server/server.go:1398-1483`) | covered-existing + verify T-04 | Anthropic + OpenAI-compatible + Ollama all present; evidence task only. |
| 6 | Skill enable/disable default (FR-004, SC-002) | builder T-05 | needs-decision | Gap: `db/db.go:387-389` seeds only `api-recon`, not the ten curated. |
| 7 | Skill import copy / path escape (FR-005) | builder T-06 | needs-decision | `fsUploadSkill` copies a zip into `skillDir`; no `D:\skills` path import exists. |
| 8 | MCP per-tool enable enforcement (FR-006) | builder T-07 | needs-decision | `agent_visibility.mcp_tool_name` (`db/schema.sql:918`) is stored but never read by `wireAgentAugment`. |
| 9 | MCP HTTP/SSE + health + degradation (FR-006, FR-008, SC-003) | existing (`mcphttp/client.go:107,136`; `server/mcpdiscover.go:24,77`; `db/config.go:977`) | covered-existing + verify T-08 | Dead server discovery is a goroutine; startup is not blocked. |
| 10 | Broken-skill / dead-provider degrade (FR-008) | existing (`server/server.go:247`; `server/server_mgmt.go:1327`; `server/assembly.go:47-58`) | covered-existing + verify T-08 | Bad frontmatter logs and continues; startup survives. |
| 11 | UI pages show state, never key (FR-003) | Gemini (dependency T-10) | out-of-scope for builder | Pages exist; Gemini must re-read them before any change. |
| 12 | Live 8790/8791/8792, `web/**`, `desktop/**`, evidence dirs | - | out-of-scope | Never part of this phase. |

## 3. Per-requirement reality check: EXISTS / MISSING / BUILD

### FR-001 - Anthropic + OpenAI-compatible provider config - ALREADY EXISTS
- `agent/provider.go:34-97` `agent.Config` carries Format/BaseURL/APIKey/Model/Proxy/rate/context/
  thinking/reasoning/stream/output-cap/session-header/UA/retry.
- `agent/provider.go:209-270` `FromEnv` resolves `anthropic|openai|openai-responses|ollama`;
  `agent/provider.go:276-318` `ConfigFrom` normalizes UI strings (Anthropic `/v1/messages`,
  OpenAI `/chat/completions`, Ollama `/v1`); `agent/provider.go:347-395` `NewProvider` builds the
  Norma provider; `agent/provider.go:600-653` `TestConnection` does a real 30s-bounded completion.
- `server/server.go:795-797` registers `GET/POST /api/llm` and `POST /api/llm/test`;
  `server/server.go:981-989` registers profiles/retry-policy/pool/models routes.
- MISSING: nothing functional. BUILD: none. T-04 records evidence only.

### FR-002 - keys encrypted at rest, write-only through API, never logged/returned - ALREADY EXISTS, dedicated proof required
Exact machinery reused (do NOT reimplement):
- `db/secrets.go:28-33` `secretPrefix="enc:v1:"`, `sealedJSONKey="__virusai_enc"`,
  `secretKeyEnv="VIRUSAI_SECRET_KEY"`, `secretKeyFile="secret.key"`.
- `db/secrets.go:81-83` `colLLMKey` `llm_profiles.api_key`, `colLLMProxy` `llm_profiles.proxy`,
  `colMCPEnv` `mcp_servers.env` (JSON envelope); `db/secrets.go:100-104` `secretColumns`.
- `db/secrets.go:144-166` AES-256-GCM `encrypt`/`decrypt` with per-value nonce and AAD
  `<table>.<column>`; `db/secrets.go:168-225` `sealedJSON`/`seal`/`open` for JSONB columns;
  `db/secrets.go:229-247` `sealSecret`/`openSecret`; `db/secrets.go:264-294` `InitSecrets` (key
  check + idempotent backfill); `db/secrets.go:296-346` `loadSecretKey` refuses to generate a new
  key over encrypted data.
- `config/config.go:57-68` `KeyDir()` holds `jwt.key` and `secret.key` (env `VIRUSAI_JWT_KEY_DIR`
  or binary base dir); `config/config.go:29-33` `config.json` holds ONLY `database` + `skill_dir`.
  No provider key is written there. `server/manager.go:449-452` calls `InitSecrets(config.KeyDir())`
  before any stored secret is read. `server/server.go:380-417` `saveLLMConfig` persists the key via
  `pg.SaveProfile` -> `colLLMKey`, not to disk config.
- Write-only API: `server/server.go:1397-1415` `getLLM` returns `configured`, `provider`, `model`,
  `base_url`, masked `proxy`, `proxy_set`, `key_set` - no key value. `server/server.go:1417-1480`
  `setLLM` keeps the existing key on blank input (`1451-1455`), accepts a masked proxy echo
  (`1435-1439`), logs only provider/model (`1478`). `server/server.go:1483+` `testLLM` resolves a
  stored key only for its own profile endpoint (`llm_key_endpoint_test.go:63-82,124-164`).
- Existing proof: `server/secrets_api_test.go:15-83` `TestSecretsNeverReturnedInClear` covers
  `/api/llm/profiles`, `/api/llm`, `/api/mcp`, notify channels, task credentials; masked echoes
  never replace stored secrets.
- MISSING: a single consolidated FR-002 verification note + explicit "key absent from engine log /
  spec / report / screenshot / commit" check (spec Edge Cases). BUILD: none. T-02 owns it.

### FR-003 - UI shows provider/base URL/model/key-set, never key - ALREADY EXISTS (UI), read-only
- Pages on disk: `web/src/app/(main)/system/llm/page.tsx`, `.../system/mcp/page.tsx`,
  `.../system/skills/page.tsx`, `web/src/app/(main)/function/llm-records/page.tsx`.
- Gemini-owned. Builder does NOT edit them. T-10 is a handoff note requiring Gemini to re-read
  them against the API shapes above.


### FR-004 - skill loading honours explicit enable/disable, defaults to ten curated - PARTIAL
- Exists: `config/config.go:138-155` `SkillDir()` precedence `VIRUSAI_SKILL_DIR > config.skill_dir >
  BaseDir()/skills`; `cmd/virusai/main.go:129` resolves it; `server/server.go:243` calls
  `wireAgentAugment`; `server/assembly.go:42-59` loads skills via `skill.LoadDir(skillDir)` and keeps
  only names in `pg.AgentSkillNames(a.ID)` (directory-name match at `assembly.go:51`).
- Exists: `db/schema.sql:925-932` `agent_skill_visibility`; `db/config.go:1031-1111`
  `AgentSkillNames` / `SetAgentSkillVisibility` / `ToggleSkillVisibility` /
  `DeleteSkillVisibility` (toggle writes `enabled=false`, never DELETE, so off survives restart);
  routes `server/server.go:978-979`, `GET /api/visibility/skill/{name}`, `POST .../toggle`.
- Ten curated skills exist on disk: `skills/{api-recon,api-security,bbot-recon,codeaudit,
  edr-bypass-re,patch-diff,php2shell,playwright-cli,rea,scopesentry}/SKILL.md`.
- MISSING vs spec: `db/db.go:380-389` `builtinSkillVisibility` seeds ONLY `api-recon` ->
  `{auto,pentest,worker}`; the other nine ship invisible by default (`db/db.go:383-386`). Spec
  FR-004 says "defaulting to the ten curated skills". BUILD only if D1a is chosen (T-05).

### FR-005 - skill import copies directory into app skill root - PARTIAL
- Exists: `server/server.go:963` `POST /api/skills/upload` -> `server/server_mgmt.go:1523+`
  `fsUploadSkill`: creates a temp dir under `s.skillDir` (`1533`), unpacks/validates, and installs
  into `filepath.Join(s.skillDir, name)`; `server/server_mgmt.go:1304` `verifySkillFile` validates
  name/MCP references; `server/skill_upload_test.go:198` `TestUploadSkillEncrypted`. Full skill
  CRUD/file routes are `server/server.go:961-973`.
- MISSING: no endpoint that imports a directory from a caller-supplied `D:\skills` path (spec Edge
  Case: importing must copy, never create a live dependency). Zip upload already satisfies
  "copy into app skill root"; a path-based importer would need an explicit source-path guard.
  BUILD only if D2b is chosen (T-06).

### FR-006 - MCP servers over HTTP and SSE through `mcphttp` - PARTIAL (per-tool enable not enforced)
- Exists: `mcphttp/client.go:107-131` `New` (Streamable HTTP), `136-192` `NewSSE` (legacy GET
  `/sse` + POST `/message`), `299-315` `Tools`, `323-366` `wrap` (CoreTool with AskUser permission),
  `372-395` `Call` (backend batch path), `399-431` `Close`.
- Exists: `server/mcpdiscover.go:24-45` `connectMCP` dispatches `stdio|http|sse`; `:49-71`
  `discoverAndCacheMCP` caches tool names/descriptions; `:77-93` `discoverEmptyMCPsOnStartup`.
- Exists: `db/config.go:864-879` `MCPServer`, `:881-912` `ListMCP` (opens sealed env via
  `openSecret(colMCPEnv, ...)`), `:915-973` tool cache, `:977-984` `UpdateMCPHealth`,
  `:986-1011` `SaveMCP` (seals env via `sealSecret(colMCPEnv, ...)`); routes
  `server/server.go:949-953`; masking `server/server_mgmt.go:894,913`; CRUD tests
  `server/mgmt_test.go:83-104`, health test `server/mcp_health_test.go:13`.
- MISSING: `db/schema.sql:914-922` `agent_visibility` carries `mcp_tool_name` and
  `db/config.go:1167,1178` upserts it, but `server/assembly.go:79-121` gates only on server id
  (`AgentVisible(a.ID,"mcp")` at `:80`) and `m.Enabled` (`:84`) - `mcp_tool_name` is never read at
  tool assembly. Spec US3 "enables a subset [of tools]" is therefore only server-level today.
  BUILD only if D3b is chosen (T-07).

### FR-007 - every AI tool call passes the SAME scope source as the proxy gate - ALREADY EXISTS, dedicated proof required
Exact machinery reused (one source, two call sites):
- Source: `db/task_scope.go:296-328` `ScopeRowsAllowHost` (host-bearing rows only; dot-boundary
  suffix, IP/CIDR; company/icp/keyword never allow) and `db/task_scope.go:336-355`
  `(*AssetStore).ScopeAllowsHost` (direct declared rows first, then source tasks, fail closed).
- Proxy gate call site: `server/manager.go:494-502` installs `SetScopeLoaderWithTask`;
  `server/manager.go:580-608` `scopeLoaderWithTask` resolves the task hint and calls
  `as.ScopeAllowsHost(taskID, host)` at `:600`; no `ActiveTask()` fallback (`:582-591`).
- AI gate call site: `guard/guard.go:124-129` `gateScope` reads `intercept.TargetScopeFromContext`;
  `guard/guard.go:141-211` `applyIntercept` calls `CheckTargets` at `:176`; target gate interface
  `guard/guard.go:114-117`. `intercept/target_gate.go:101-111` `CheckTargets` ->
  `:62-73` `dbTargetStore.ActivePins` -> `s.d.Assets().ScopeAllowsHost(scope.TaskID, host)` at
  `intercept/target_gate.go:66` - the identical function. Hosts outside the task's declared scope
  are dropped before pin lookup (`target_gate.go:67-69`); `db/task_scope.go:236-257`
  `DeleteTaskScope` also revokes `target_pins`, so removing scope cannot leave a stale AI grant.
- Context plumbing: `intercept/intercept.go:93-99` `TargetScope{TaskID,ConversationID,Enabled,
  WaitBound,Interceptor}`, `:103-111` `WithTargetScope`/`TargetScopeFromContext`;
  `server/manager.go:1008` stamps `TaskID` for task agents; `agent/webfetch.go:26` and
  `egress/egress.go:380` read the same context.
- Narrow LLM exemption: `server/manager.go:399-422` `hostPortFromURL` + `:507-523` exact
  host:port exemption set (proxy loopback + configured LLM hosts), snapshotted at wiring time -
  no wildcard, matching spec Assumptions.
- MISSING: proof that EVERY AI tool path (worker Bash, WebFetch, skill meta-tool, MCP wrapped tools)
  actually invokes the `PreToolUse` hook with a populated scope, and that `mcphttp.Call` (`:372`,
  backend sync jobs only) is not an agent-tool bypass. BUILD: none unless T-03 finds a concrete path
  that skips the hook. T-03 owns the control/attack matrix.

### FR-008 - unavailable provider/skill/MCP degrades locally - ALREADY EXISTS
- Provider: `agent/provider.go:575-595` `logTestConnection`/`clipBody` logs clipped bodies;
  `agent/provider.go:526-537` `quotaAwareHTTPClient` rejects bad proxy schemes before dialing;
  `server/server.go:265-274` startup logs "no LLM provider configured - engine idle" and continues.
- Skill: `server/assembly.go:47-58` `skill.LoadDir` failure -> `reg=nil`, no crash;
  `server/server.go:247` `warnBrokenSkills`; `server/server_mgmt.go:1327-1338` logs malformed
  frontmatter and continues.
- MCP: `server/assembly.go:92-104` connect/tools-list failure -> `UpdateMCPHealth(false,...)` and
  `continue`; `server/mcpdiscover.go:77-93` startup discovery runs in a goroutine with a per-server
  90s timeout - startup itself is never blocked. T-08 proves SC-003.

### SC-001 / SC-002 / SC-003
- SC-001 (test message + `/api/llm` no leak): code exists (`agent/provider.go:600`,
  `server/server.go:1398,1483`, `llm_key_endpoint_test.go`); isolated proof T-04.
- SC-002 (disable skill removes it next session): code exists
  (`agent_skill_visibility` + `assembly.go:42-59` + `assembly_test.go:24-91`); isolated proof T-09.
- SC-003 (dead MCP under 5s startup): code exists (`mcpdiscover.go:77` goroutine); the 90s ctx at
  `:87` bounds background discovery, not startup. T-08 measures startup wall clock and records D4.

## Chief sign-off (2026-11-18) - decisions LOCKED, do not re-open

- D1 = D1a: seed all ten curated skills (insert-if-absent, never resurrect a toggle-off). FR-004 says "defaulting to the ten curated skills"; honour it. D1b REJECTED.
- D2 = D2a: fsUploadSkill zip-upload IS the supported FR-005 import (copy into s.skillDir, no live D:\skills dependency). No new path-based importer. D2b REJECTED.
- D3 = D3b: enforce per-tool MCP visibility. agent_visibility.mcp_tool_name already exists (schema.sql:918) but is unused; filter in server/assembly.go via new pg.AgentMCPToolVisible helper + test. US3 "enables a subset" met literally. D3a REJECTED.
- D4 = D4a: startup MCP discovery stays a goroutine; T-08 measures with a dead endpoint. D4b only if startup blocks >5s.

Builder records the chosen outcome name in each verify note. These are not re-opened at the gate.
## 4. Decision points (builder must record the outcome in the named verify note)

- D1 - FR-004 default (T-05), in `verify/FR-004.md`.
  - D1a (preferred, matches spec text): extend `db/db.go:387-389` `builtinSkillVisibility` to
    seed all ten curated names; keep insert-if-absent so an explicit toggle-off is never resurrected
    (`db/db.go:391-399`). Add a DB test in `db/skill_visibility_test.go` asserting ten seeded names
    and that toggle-off survives a re-seed.
  - D1b (keep current product behaviour): leave only `api-recon` seeded and record that the
    other nine are opt-in per agent; then FR-004's "defaulting to the ten curated" is NOT met
    and the spec must be amended by chief before this phase closes. D1b requires chief sign-off.
- D2 - FR-005 import (T-06), in `verify/FR-005.md`.
  - D2a (preferred): declare `fsUploadSkill` (zip upload into `s.skillDir`) to be the supported
    import; prove the copy is into the app root and that no `D:\skills` path is retained (grep the
    installed skill for absolute source paths). No new endpoint.
  - D2b: add `POST /api/skills/import` next to `server/server.go:963`, with a strict allowlist of
    source roots (never an arbitrary caller path), a directory copy into `s.skillDir`, and
    `verifySkillFile` validation. Larger; only if chief requires path-based import.
- D3 - FR-006 per-tool enable (T-07), in `verify/FR-006.md`.
  - D3a (preferred): use existing server-level `mcp_servers.enabled` plus per-agent visibility
    at `agent_visibility` row granularity (`mcp_tool_name=''` = whole server), document that
    per-tool `mcp_tool_name` rows are stored but not enforced, and file it as a deferred note -
    spec US3's "enables a subset" is then satisfied only at server level.
  - D3b: enforce `mcp_tool_name` in `server/assembly.go:99-119`: filter each discovered tool by
    a new `pg.AgentMCPToolVisible(agentID, serverID, toolName)` in `db/config.go` (reuse
    `agent_visibility`), so `enabled=false` per tool removes it from `extra`/`allNames`. Add a test
    in `server/assembly_test.go`. No new migration - the column already exists at
    `db/schema.sql:918`.
- D4 - startup timeout (T-08), in `verify/SC-003.md`.
  - D4a (preferred): keep `discoverEmptyMCPsOnStartup` as a goroutine (startup delay about 0);
    record the measured startup time with one dead MCP endpoint.
  - D4b: if measurement shows blocking, lower the discovery context at
    `server/mcpdiscover.go:87` from 90s to under 5s and re-measure.
- Every decision is reversible; an unrecorded or ambiguous decision is a failed gate.

## 5. Control-vs-attack test plan

Every row is a diff: control and attack differ in exactly one variable. All live checks use the
isolated instance; sinks are local `httptest`/TCP listeners.

| Req | Control | Attack | Expected diff / artifact |
|---|---|---|---|
| FR-002 | Save OpenAI-compatible profile with sentinel `sk-c5-...`; `GET /api/llm` and `GET /api/llm/profiles`. | Echo the masked proxy/key back on write; scan engine log and all `verify/*.md` for the sentinel. | Control returns `key_set:true` and no sentinel; attack leaves stored key unchanged and sentinel absent from log/spec/report/commit. `verify/FR-002.md`. |
| FR-002 | `InitSecrets` with the file key -> `ListMCP`/`ListProfiles` decrypt. | Point `VIRUSAI_SECRET_KEY` at a different 32-byte key. | Control reads values; attack fails at startup key check (`db/secrets.go:275-284`), no plaintext returned. Same note. |
| FR-007 | Active task with declared scope `example.com`; worker/WebFetch target `app.example.com`. | Same setup, target `evil-example.com` (suffix lookalike) and a task with empty scope. | Control ALLOW (proxy + AI gate); attack 403/deny at `intercept/target_gate.go:66` and at `server/manager.go:600`. `verify/FR-007.md`. |
| FR-007 | Populated `intercept.TargetScope` with task ID. | Missing/stale TaskID in context; no `Enabled`. | Control judged against task scope; attack fails closed (gate off/no scope -> no call). Same note. |
| FR-001/SC-001 | OpenAI-compatible local stub provider configured via `POST /api/llm`, `POST /api/llm/test`. | Stub returns 401 with an echo body. | Control `ok:true` + reply, `configured:true`, `key_set:true`; attack error names connection/auth failure and contains no key/headers. `verify/FR-001.md`, `verify/SC-001.md`. |
| FR-004/SC-002 | Skill enabled -> new session packs the `Skill` meta-tool (`assembly_test.go:74-83`). | Toggle it off -> start a new session. | Control tool present; attack tool absent in the NEXT session, not just hidden in UI. `verify/FR-004.md`, `verify/SC-002.md`. |
| FR-005 | Zip/upload (or D2b importer) installs into `s.skillDir`. | Upload with `../` in an entry name / frontmatter name mismatch. | Control copied and listed by `GET /api/skills`; attack rejected by `verifySkillFile`/path-cleaning, nothing written outside root. `verify/FR-005.md`. |
| FR-006 | Enabled HTTP stub MCP with two tools; add it via `POST /api/mcp`, refresh. | Point the same row at a closed port. | Control tool list cached + shown by `GET /api/mcp/{id}/tools`; attack marked unavailable via `UpdateMCPHealth`, rest of app healthy. `verify/FR-006.md`. |
| SC-003 | Start isolated engine with zero MCP servers; record time to `/api/health` 200. | Add one endpoint that accepts TCP but never answers; start again. | Startup times differ by under 5s; discovery failure appears only in log. `verify/SC-003.md`. |

A test that hand-injects a header or scope to make the gate pass is explicitly insufficient for
FR-007; acceptance must come from production wiring plus the isolated run.

## 6. Isolated-instance verification recipe (004A/008 pattern)

No build or test was run by the planner. Builders run every live check on a SECOND engine; the
live 8790/8791/8792 instance and its DSN are never read or written.

```powershell
$env:GOMODCACHE='D:\Temp\gopath\pkg\mod'; $env:GOCACHE='D:\Temp\gocache'
$go = "C:\Program Files\Go\bin\go.exe"
& $go build -o D:\Temp\opencode\virusai-005\virusai.exe ./cmd/virusai
# clear inherited DSN and isolate the key directory (FR-002 control)
Remove-Item Env:VIRUSAI_PG_DSN -ErrorAction SilentlyContinue
Remove-Item Env:VIRUSAI_SECRET_KEY -ErrorAction SilentlyContinue
$env:VIRUSAI_JWT_KEY_DIR='D:\Temp\opencode\virusai-005\keys'
$env:VIRUSAI_SKILL_DIR='D:\Temp\opencode\virusai-005\skills'   # optional: copy curated skills in
Start-Process D:\Temp\opencode\virusai-005\virusai.exe -ArgumentList @(
  '-addr','127.0.0.1:8890','-proxy','127.0.0.1:8891','-pg-port','8892',
  '-data','D:\Temp\opencode\virusai-005\data',
  '-pg-home','D:\Security\VirusHunt\VirusAI\pgsql'
)
# POST /api/auth/init {password, setup_token}; setup token printed to stderr at startup.
```

Mirror `D:\Temp\opencode\virusai-p4a\e2e.ps1` and the recorded 004A/008 runs in the engagement
`RUN-LOG.md`. Cleanup is NOT `Stop-Process` alone: after stopping the engine run
`pg_ctl -D D:\Temp\opencode\virusai-005\data\pg stop -m immediate`, assert ports 8890/8891/8892
are released, and delete the temp dir. Isolation proof to record: only `-data`/`-pg-port` were
used, never a live DSN; a read-only probe of `127.0.0.1:8792` shows it was never stopped or written.

Stop conditions (mandatory on every task): stop at the first environmental failure (no binary,
no PG cluster, proxy/TLS interception, missing port) and hand back one copy-pastable command - do
not switch tools hunting a bypass. Never point a test at an external host; all sinks are local
`httptest`/TCP listeners with `NO_PROXY` cleared (the loopback "health 200 through proxy" gotcha in
`HANDOVER.md`: a loopback hit can bypass the gate). Kill only the isolated postmaster; if an orphan
survives, record its PID and clean with `pg_ctl -m immediate`. No scanning, brute force or retries
past the stated diff.

## 7. Task graph

| # | Task | Owner | Input | Output (path) | Done when | Blocked by |
|---|---|---|---|---|---|---|
| T-01 | Isolated harness + stop conditions | builder | `cmd/virusai/main.go`, `config/config.go:45-68`, 004A/008 recipe | `scripts/virusai-005-e2e.ps1` | Builds isolated binary on 8890/8891/8892 with its own key dir; has init/auth, health probe, `pg_ctl -m immediate` cleanup and port-release assert | - |
| T-02 | FR-002 keys write-only proof | builder | `db/secrets.go`, `config/config.go:29-33,57-68`, `server/server.go:1398-1483,380-417`, `server/secrets_api_test.go`, `server/llm_key_endpoint_test.go` | `specs/005-providers-skills/verify/FR-002.md` | Control/attack row from Sec 5 passes; sentinel absent from every GET, engine log and all verify notes; reused symbols named by line | T-01 |
| T-03 | FR-007 scope-source proof (dedicated) | builder | `guard/guard.go:114-211`, `intercept/intercept.go:93-111`, `intercept/target_gate.go:62-111`, `db/task_scope.go:296-355`, `server/manager.go:494-608`, `agent/webfetch.go:26` | `verify/FR-007.md` (+ only if a bypass is found: `server/assembly.go`, `server/assembly_test.go`) | Control ALLOW / lookalike + empty-scope DENY on both gate call sites; missing-stale scope fails closed; no hand-injected header; any fix names the exact skipped hook | T-01 |
| T-04 | FR-001 provider + SC-001 isolated test | builder | `agent/provider.go:209-318,600-653`, `server/server.go:795-797,1398-1483`, local stub provider | `verify/FR-001.md`, `verify/SC-001.md` | Anthropic + OpenAI-compatible configured via API; test message answered; `/api/llm` reports configured/key_set with no key; 401 error echoes no key or headers | T-01, T-02 |
| T-05 | FR-004 skill default decision + code if D1a | builder | `db/db.go:380-412`, `db/schema.sql:925-932`, `db/config.go:1031-1111`, `server/assembly.go:42-59`, `server/assembly_test.go`, `skills/` | `verify/FR-004.md` (+ `db/db.go`, `db/skill_visibility_test.go` only if D1a) | D1a or D1b chosen by name; if D1a ten curated seeded insert-if-absent and toggle-off survives re-seed; D1b has chief sign-off | T-01 |
| T-06 | FR-005 import copy decision + proof | builder | `server/server.go:961-973`, `server/server_mgmt.go:1304,1523+`, `server/skill_upload_test.go`, `config/config.go:138-155` | `verify/FR-005.md` (+ `server/server.go`, new handler only if D2b) | D2a or D2b chosen by name; installed skill is a copy under `skillDir`; no `D:\skills` absolute path retained; traversal/name-mismatch rejected | T-01 |
| T-07 | FR-006 MCP HTTP/SSE + per-tool decision | builder | `mcphttp/client.go:107-192,299-395`, `server/mcpdiscover.go:24-93`, `db/config.go:864-1011`, `db/schema.sql:901-922`, `server/assembly.go:79-121`, `server/server.go:949-953` | `verify/FR-006.md` (+ `server/assembly.go`, `db/config.go`, `server/assembly_test.go` only if D3b) | D3a or D3b chosen by name; HTTP and SSE tool lists shown; dead endpoint marked unavailable; tool call logged with args/result | T-01 |
| T-08 | FR-008 / SC-003 degradation + startup timing | builder | `server/server.go:247,265-274`, `server/server_mgmt.go:1327-1338`, `server/assembly.go:47-58,92-104`, `server/mcpdiscover.go:77-93` | `verify/FR-008.md`, `verify/SC-003.md` | Bad frontmatter and dead provider/MCP logged and skipped; dead MCP adds under 5s to startup; D4a or D4b recorded | T-01, T-07 |
| T-09 | SC-002 next-session skill removal | builder | `db/config.go:1074-1111`, `server/assembly.go:42-59`, `server/assembly_test.go:24-91` | `verify/SC-002.md` | Toggle off -> new session has no `Skill` meta-tool for that skill; control session has it; UI list not used as proof | T-05 |
| T-10 | UI dependency handoff (no UI edits) | planner then Gemini | `web/src/app/(main)/system/{llm,mcp,skills}/page.tsx`, `web/src/app/(main)/function/llm-records/page.tsx`, API shapes in Sec 3 | `specs/005-providers-skills/UI-HANDOFF.md` | Note states pages already exist, lists API fields each must consume, and says Gemini re-reads them before any change; builder touched no `web/**` | - |
| T-11 | Closure / QA gate | chief + builder | all `verify/*.md`, `tasks.md`, `spec.md` | `verify/QA.md` | Every FR/SC has a note; each decision named; control/attack diffs present; zero confirmed-finding/rating language; live 8790/8791/8792 unchanged; no work outside scope | T-02..T-10 |

Execution order by risk: T-01, T-02, T-03, T-04, T-05, T-06, T-07, T-08, T-09, T-10, T-11.
T-10 may be prepared in parallel but T-11 is not signed until every verification note exists.

## 8. Budget

| Resource | Limit |
|---|---|
| Builder agent invocations | 11 (one per task); T-02 and T-03 get a second pair of eyes before QA, not the discoverer |
| Chief gate passes | G1 plan, then one gate per security-sensitive FR (FR-002, FR-007), one product-decision gate (D1/D2/D3), QA closure |
| Wall clock | about 1 working day: harness under 1h, FR-002/FR-007 under half a day each, product gaps under half a day, SC proofs under half a day |
| Rate-limited / external requests | 0 - all sinks are local `httptest`/TCP listeners; stub provider is localhost; no scanner |
| Live instance changes | 0 - no restart, no config write, no migration on 8790/8791/8792 |
| Builds/tests | Only on the isolated binary and via `go test ./db ./server ./agent ./mcphttp ./guard ./intercept`; no embedded-UI rebuild needed |

## 9. Risk list

| Risk | Mitigation / stop |
|---|---|
| Phase spec is stale: most FRs already implemented; a builder could implement twice. | Sec 3 ground truth with file:line; T-04/T-08 are evidence-only. A task that adds duplicate code fails its gate. |
| D1b (leave one skill default) silently contradicts FR-004. | D1b requires named chief sign-off in `verify/FR-004.md`; otherwise D1a is the default. |
| D3a leaves spec US3's "enable a subset of tools" only at server level. | Record the gap explicitly in `verify/FR-006.md`; do not claim per-tool enforcement. Choose D3b if the spec must be met literally. |
| FR-007 proof could be faked by hand-setting `TargetScope`/header. | Sec 5 requires production wiring + isolated run; T-03 fails if a test injects scope directly. |
| Secrets could appear in a `verify/*.md` or harness log. | Use sentinel values only; T-02 scans all notes/logs for the sentinel and refuses to record a real key. |
| MCP per-request timeout 120s default (`mcphttp/client.go:112-116`) vs SC-003 5s. | Startup discovery is a goroutine (`mcpdiscover.go:77`), so startup is not delayed; T-08 measures. If blocked, D4b lowers the context. |
| `mcphttp.Call` (`:372`) bypasses AskUser permission and could be mistaken for an agent tool. | T-03 confirms it is used only by backend sync (`sync_scopesentry.go`) and records that it is not an agent tool path. |
| Windows loopback bypass (`no_proxy`) makes a proxied test look like a gate decision. | Clear `NO_PROXY`; use non-loopback hosts where the gate decision is authoritative, per `HANDOVER.md`. |
| `Stop-Process` leaves an orphan postmaster; back-to-back test linking can be slow. | `pg_ctl -m immediate` cleanup; run package test binaries separately. Do not kill any process outside the isolated data dir. |
| Gemini owns the UI; a builder fixing a page breaks ownership. | T-10 is a handoff note only. Any UI change is a Gemini dependency, never a builder task. |

## 10. Assumptions - each becomes a verification step, not a belief

1. `intercept/target_gate.go:66` and `server/manager.go:600` call the same `ScopeAllowsHost` -> T-03 builds the control/attack diff; if they diverge, T-03 opens a fix task instead of assuming.
2. All agent tool calls traverse `guard.applyIntercept` with a populated `TargetScope` -> T-03 checks worker, WebFetch, skill and MCP paths; `mcphttp.Call` is confirmed backend-only.
3. `config.json` never carries a provider key (`config/config.go:29-33`) -> T-02 greps config and the isolated data dir for the sentinel.
4. `fsUploadSkill` copies into `s.skillDir` and retains no source path -> T-06 inspects installed files.
5. `agent_visibility.mcp_tool_name` is unused at runtime -> T-07 confirms by reading `assembly.go:79-121` and records D3a/D3b.
6. Ten curated skills exist under `skills/` -> T-05 lists them; the default seed is only `api-recon` (`db/db.go:387-389`).
7. Startup MCP discovery cannot block startup -> T-08 measures with a dead endpoint; D4b if false.
8. No existing task depends on this phase's unfinished behaviour (`specs/README.md:29-30`) -> T-11 re-confirms before QA.

## 11. Definition of done for phase 005

Every FR-001..008 and SC-001..003 has an evidence note in `verify/`; FR-002 and FR-007 have
dedicated control-vs-attack diffs; D1/D2/D3/D4 are each named by outcome; no capability was
rebuilt that Sec 3 marks `covered-existing`; the live 8790/8791/8792 instance is unchanged; all
builder output is under `specs/005-providers-skills/`, `scripts/`, or the named Go source files;
no agent touched `web/**`, `desktop/**`, `specs/004/tasks.md`, or any engagement evidence dir; and
no work item asserts a validated finding or rating value.
