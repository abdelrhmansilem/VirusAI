# v0.2.0-beta implementation handoff

Updated: 2026-11-26 (local working tree; no release artifact was built).

## Non-negotiable delivery boundary

- Do **not** run Electron Builder, `npm run dist*`, NSIS, archive packaging, or
  build an `.exe` unless the user explicitly authorizes it.
- A `dist:nsis` command was stopped immediately after the user withdrew build
  authorization; do not treat any artifact as valid evidence.
- Signing certificate, Microsoft Defender test device, clean Windows VM, and
  public repository release remain owner/operations gates, not completed work.

## Implemented in this working tree

### Proxy attribution and scope enforcement

- `GET /api/tasks/active/id` returns only the current task id for display.
  Enforcement deliberately never uses it as a fallback.
- `GET|PUT /api/proxy/attribution` persists an explicitly selected task id.
- `GET /api/proxy/stats` reports recorded count, blocked count and a safe last
  reason; it contains no URL, headers, body, or credentials.
- `POST /api/proxy/repeater` parses raw HTTP server-side and requires a task id.
  It checks the task's proxy scope before any target request, uses the existing
  target gate + pinned dialer, does not follow redirects, limits request/response
  bodies to 2 MiB/10 MiB, and times out at 30 seconds.
- Proxy 403 responses negotiate JSON vs HTML and include a reason plus a safe
  remediation. Refusals are counted but are never written to traffic evidence.
- Electron browser proxy configuration now carries
  `http://virusai-pace:<task-id>@127.0.0.1:<port>` and rejects an enabled proxy
  without a task id. Startup no longer restores the old un-attributed global
  proxy state.
- The web Proxy Workbench now persists a task selection, shows captured/blocked
  counts, and submits Repeater requests to the backend rather than performing an
  uncontrolled browser `fetch` subject to CORS.

Key files: `server/proxy_workbench.go`, `server/router.go`,
`server/tools_proxy/rawhttp.go`, `traffic/scope_gate.go`, `traffic/traffic.go`,
`desktop/src/main/browser.ts`, `web/src/components/ide/proxy-workbench.tsx`.

### Other v0.2 code already changed

- Global asset counts include companies without inflating the asset total.
- Health includes the engine OS (`runtime.GOOS`) for terminal selection work.
- Browser pane is visibly marked as planned for v0.3 while remaining disabled.
- Desktop supervisor moves key material under the user data directory and now
  redacts setup/desktop session tokens before writing its persistent log.
- NSIS configuration skeleton is present, but is unvalidated until artifact
  builds are explicitly allowed.

## Evidence run locally

| Command | Result | Notes |
|---|---|---|
| `go test ./traffic -run '^TestScopeGateDenialIsActionableForJSONAndHTML$' -count=1 -v` | pass | JSON/HTML 403 + counters |
| `go test ./server/tools_proxy -count=1 -v` | pass | raw parser bounds + no-follow redirect |
| `go test ./server -run '^(TestProxyRepeaterScopeMatrixAndNoRedirect\|TestProxyAttributionPersistsSelectedTaskAndActiveIDIsDisplayOnly)$' -count=1 -v` | pass | task matrix + persisted attribution |
| `npm run build` in `web/` | pass before latest proxy UI edit | rerun required after all remaining UI work |
| `npm run build` in `desktop/` | pass before token-redaction/browser attribution edit | rerun required after all remaining desktop work |

The old broad `go test ./server ./db` still has pre-existing environmental and
fixture failures (Windows Python alias, invalid gzip fixture, empty skill
descriptions, and Windows separator expectation). Do not mark it green until
those independent failures are resolved or explicitly waived with evidence.

## Remaining implementation work

1. Complete Chromium marker spike/automated proxy test (`T003`/`T013`) without
   weakening the disabled v0.3 browser ship gate.
2. Finish the operator UI polish and browser-task synchronization (`T014`,
   `T015`, `T023`) and rerun the web build.
3. Complete KeyDir migration/environment override, opt-in auto-login/keychain
   UI, default workspace/reserved-directory enforcement, and extraction tests
   (`T030`–`T033`).
4. Finish OS-driven terminal profile consumption from engine health, installer
   stages/portable flag/archive configuration, version/changelog/landing/meta
   work (`T040`–`T073`) without producing artifacts.
5. Run the full quality gates and record actual commands/output here. Do not
   turn unchecked SpecKit boxes into `[X]` merely because code exists.

## External owner gates (not code tasks)

- Obtain and configure the code-signing certificate (`T051`).
- Run Defender testing on a dedicated Windows device (`T074`).
- Run installer/upgrade/portable validation on a clean Windows VM (`T052`).
- Publish/rename the landing repository and attach only user-approved artifacts
  (`T053`, `T072`).
