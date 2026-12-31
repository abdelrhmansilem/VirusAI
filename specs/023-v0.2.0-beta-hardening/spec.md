# Feature Specification: v0.2.0-beta.1 Release Hardening

**Feature Branch**: `023-v0.2.0-beta-hardening`
**Created**: 2026-11-25
**Status**: Draft - planning only, no code written
**Input**: `Testing.md` - 20 issues found in the 0.1.0-beta.1 QA pass (Windows + Linux + landing page)

## Why this phase exists

0.1.0-beta.1 downloads, installs and starts on Windows and Linux, and 25 of the sidebar pages
render without console errors. It is not shippable: the two features the product is sold on, the
recording proxy and the Repeater, do not work for a normal user. The proxy refuses every request
with `403 no task attribution`, the Repeater sends from the browser and dies on CORS, the Windows
binaries are unsigned, and the portable build opens the workspace without the master password.

This phase closes the 20 issues in `Testing.md` and produces `0.2.0-beta.1`. It is a hardening
release: no new hunting features, no schema redesign, no change to the scope model.

## Scope

In scope:

- Proxy attribution that keeps the fail-closed scope gate intact (issue 1, 6).
- Repeater requests sent by the Go backend, not the browser (issue 2).
- Windows trust and local-secret handling: signing pipeline, portable auto-login, key location (3, 4, 8).
- Install/run reliability: terminal default profile, install progress, port conflict, portable
  packaging and wording (5, 9, 10, 15).
- Workspace hygiene and small correctness: internal files, Security Browser state, assets counter,
  database-source log line (7, 11, 19, 20).
- Landing-page truth and shareability (12, 13, 14, 16, 17, 18).
- Version bump, checksums, release notes and the release gates.

Out of scope:

- Procuring the code-signing certificate itself (external purchase/identity verification).
- macOS builds, Windows ARM64 builds.
- GitHub repository rename execution (the owner performs it; this phase updates every reference).
- New product features, new agent tools, new report formats.
- Any weakening of `traffic/scope_gate.go` fail-closed behaviour.

## Issue to requirement map

| # | Testing.md issue | Requirement |
|---|---|---|
| 1 | Proxy blocks everything with 403 | FR-001, FR-002 |
| 2 | Repeater Send fails on external targets (CORS) | FR-003 |
| 3 | `.exe` files unsigned | FR-004 |
| 4 | Portable auto-login without master password | FR-005 |
| 5 | Terminal defaults to PowerShell on Linux | FR-006 |
| 6 | Proxy page reports false "flowing freely" state | FR-007 |
| 7 | Workspace lists engine internals (`pg`, `traffic`, `bridge.json`) | FR-008 |
| 8 | Engine bundle writes keys beside the exe | FR-009 |
| 9 | Install takes 4-5 min with no detail | FR-010 |
| 10 | Installed + portable run conflict silently | FR-011 |
| 11 | Security Browser page not ready | FR-012 (resolved by the pane shipping) |
| 12 | Supported operating systems unclear | FR-013 |
| 13 | Shared link has no OG/Twitter card | FR-014 |
| 14 | Downloads hosted in `Web-Landing-page-VirusAi`; unlinked artifacts | FR-015 |
| 15 | "Portable / without system modification" claim inaccurate | FR-016 |
| 16 | Cold-start time stated as two different numbers | FR-017 |
| 17 | `/favicon.ico` returns 404 | FR-018 |
| 18 | OS tabs overflow on mobile | FR-019 |
| 19 | Assets counter ignores companies | FR-020 |
| 20 | Log names the wrong database source | FR-021 |
| - | Version and release evidence | FR-022, FR-023 |

## User Scenarios and Testing

### User Story 1 - Proxy and Repeater work for a real user (Priority: P1)

An operator adds a target to a task's scope, opens the built-in browser, browses the target, sees
the flow in Traffic, then replays a request in the Repeater and gets the real response.

**Why this priority**: These are the product. Everything else is secondary to a proxy that blocks
all traffic and a Repeater that cannot reach a target.

**Independent Test**: Fresh data dir, one task with `example.com` in scope, capture on. Browse
`https://example.com` through the browser pane and send one Repeater request to
`https://example.com`. Both succeed and both appear in Traffic.

**Acceptance Scenarios**:

1. **Given** capture is on and a task is selected in the proxy workbench, **When** the operator opens
   the browser, **Then** the browser session carries that task's attribution marker and an in-scope
   request is forwarded and recorded.
2. **Given** no task is selected, **When** a request is sent through the proxy, **Then** it is refused
   with `407 Proxy Authentication Required`; a client that answers with a marker naming no task is
   refused with the 403 that names the reason and points at the Proxy page where attribution is set.
   The 407 is the standard way to say "identify yourself", it is the only thing that makes Chromium
   send the marker at all (a proxy rule carrying credentials is rejected outright), and it is
   fail-closed: a client that ignores the challenge records nothing.
3. **Given** a task whose scope does not contain the host, **When** the request is made, **Then** it is
   refused with `host not in task scope` (no regression of G-scope).
4. **Given** the Repeater tab, **When** the operator sends a request to an external HTTPS target,
   **Then** the response status, headers and body render, with no CORS or `TypeError: Failed to fetch`.

---

### User Story 2 - Local secrets and workspace are safe on a shared machine (Priority: P1)

A second person uses the same Windows machine. They cannot open the workspace without the master
password, and they cannot read engine keys out of the download folder.

**Why this priority**: Both are security defects in a tool that stores findings and credentials.

**Independent Test**: Install, set a master password, close the app, reopen it as another OS user
(or after clearing the session). A password prompt appears. Extract the Engine Bundle into
`Downloads`, start it once, and confirm no `secret.key` / `jwt.key` / `data/` is created beside the exe.

**Acceptance Scenarios**:

1. **Given** a password exists and "keep me signed in" is off, **When** the app starts, **Then** the
   login form is shown and no desktop session token is consumed.
2. **Given** the Engine Bundle is extracted in any writable folder, **When** it starts, **Then** keys
   are created under the per-user key directory with user-only permissions.
3. **Given** a task with no project workspace, **When** the IDE file tree loads, **Then** it shows the
   workspace root, not `pg/`, `traffic/`, `bridge.json` or `pg_ctl.log`.

---

### User Story 3 - Install and first run are understandable (Priority: P2)

A new user downloads the Windows build, installs it, and can tell that it is working.

**Why this priority**: A 4-5 minute silent install and a second instance that opens nothing read as
a broken product.

**Independent Test**: On a clean Windows VM, run the installer and capture the progress text at each
stage; then start the portable build while the installed one runs.

**Acceptance Scenarios**:

1. **Given** the installer is running, **When** it unpacks PostgreSQL and the engine, **Then** the
   progress area names the current stage and the page states size and expected duration.
2. **Given** the installed app is running on 8790/8791, **When** the standalone build starts, **Then**
   a dialog names the conflict and offers "open the running instance" or "use different ports".
3. **Given** Linux, **When** the Terminal opens its first tab, **Then** the profile is `bash`/`$SHELL`,
   not `powershell`.

---

### User Story 4 - The landing page tells the truth and is shareable (Priority: P2)

A visitor shares the link on WhatsApp or LinkedIn, sees a card with title and image, reads one
cold-start number, and downloads from a product-named repository with a checksum link.

**Why this priority**: Trust is the conversion gate for an unsigned beta of a pentest tool.

**Independent Test**: `curl` the landing page for `og:*`/`twitter:*` and `/favicon.ico`; render at
360 px width; click every download link and the checksums link.

**Acceptance Scenarios**:

1. **Given** the landing page URL, **When** fetched, **Then** `og:title`, `og:description`,
   `og:image` (1200x630), `twitter:card=summary_large_image` and `/favicon.ico` (200) are present.
2. **Given** a 360 px viewport, **When** the OS tabs render, **Then** they wrap or show a scroll affordance.
3. **Given** the download section, **When** read, **Then** supported systems are Windows x64 and Linux
   x64/ARM64, macOS is labelled "request only", and the checksum file is linked.
4. **Given** the Portable card, **When** read, **Then** the wording matches the shipped behaviour and
   states where data and keys are stored.

---

### User Story 5 - Small correctness items are closed (Priority: P3)

The assets page counts companies, and the log names the database that is actually running.

**Independent Test**: Add one company and zero assets; read the counter. Start with `-pg auto` and
read the `[pg] database config source` line.

**Acceptance Scenarios**:

1. **Given** one company and no assets, **Then** the page reads `1 company - 0 assets` (or the counter
   includes companies).
2. **Given** the embedded cluster was started by the engine, **Then** the log says `embedded cluster`,
   not `environment variable VIRUSAI_PG_DSN`.

## Requirements

### Functional Requirements

- **FR-001**: The proxy MUST accept traffic attributed to a real task. Attribution MUST be explicit:
  the browser session and any copyable proxy URL carry the existing pace-marker userinfo
  (`virusai-pace:<taskID>`) produced by `egress.MarkProxyURL`.
- **FR-002**: The scope loader MUST remain fail-closed. No global active-task fallback, no wildcard,
  no "ignore scope" toggle. An un-attributed request MUST still be refused.
- **FR-003**: The Repeater MUST send through a Go endpoint (proposed `POST /api/proxy/repeater`) that
  parses the raw request with `server/tools_proxy`, applies the same scope gate and task attribution,
  and returns status, headers, body and duration. The browser MUST NOT issue the target request.
- **FR-004**: The Windows installer and standalone artifacts MUST be Authenticode-signed when signing
  material is configured, and the release gate MUST verify the signature. When no certificate exists,
  the release MUST be explicitly labelled unsigned and the Defender/AV result recorded.
- **FR-005**: Auto-login MUST be opt-in. A cold start with no "keep me signed in" choice MUST show the
  login form; the desktop session token MUST be consumed only for an opted-in device.
- **FR-006**: The first Terminal tab MUST default to a profile valid for the host OS, supplied by the
  engine, with the profile name visible and a readable error when a profile fails to start.
- **FR-007**: The Proxy page MUST show measured state: recorded count, blocked count and the last block
  reason, read from the traffic store, refreshed live.
- **FR-008**: The IDE file tree MUST NOT expose engine internals. The default workspace root MUST be a
  dedicated workspace directory; reserved engine entries MUST be hidden even when a project root is set
  to the engine data directory.
- **FR-009**: Engine keys MUST live in a per-user key directory (`%APPDATA%\VirusAI\keys`,
  `$XDG_DATA_HOME/virusai/keys`, env override `VIRUSAI_JWT_KEY_DIR`). Existing keys MUST be migrated,
  not regenerated. Nothing secret may be written beside the executable.
- **FR-010**: The installer MUST show named stages with an indication of progress, and the download page
  MUST state install size and expected duration.
- **FR-011**: A second instance MUST NOT fail silently. The desktop MUST detect an engine already
  listening, show a dialog, and offer to open the running instance or start on free ports.
- **FR-012**: No page may present an unbuilt capability as shipped. The placeholder this requirement
  was written for (the 0.1.0 "Security Browser" page) no longer exists: `/function/browser` now renders
  the real browser pane, which ships in this beta. The requirement therefore stands as a rule for any
  future page, and is satisfied for this one by the pane existing rather than by badging a working
  feature as unfinished.
- **FR-013**: The landing page MUST state supported systems exactly: Windows x64, Linux x64/ARM64;
  macOS request-only; no Windows ARM64.
- **FR-014**: The landing page MUST include OG and Twitter meta tags and a 1200x630 image.
- **FR-015**: Download links and release metadata MUST point at a product-named repository; the
  checksums file MUST be linked; every artifact in a release MUST be referenced or removed.
- **FR-016**: The portable/standalone wording MUST match shipped behaviour and state where data, keys
  and temporary files are written.
- **FR-017**: One cold-start figure MUST be used everywhere, and it MUST be the measured figure.
- **FR-018**: `/favicon.ico` MUST return 200.
- **FR-019**: OS tabs MUST wrap or expose a scroll affordance below 480 px.
- **FR-020**: The assets counter MUST include companies or be relabelled to match what it counts.
- **FR-021**: The database-source log line MUST name the effective source, including `embedded cluster`
  when the engine starts its own PostgreSQL.
- **FR-022**: Version `0.2.0-beta.1` MUST be applied consistently to the desktop package, web package,
  engine build flags, changelog, docs and landing download links.
- **FR-023**: The release MUST carry evidence for every gate in the constitution: G-build, G-run,
  G-auth, G-scope, G-ship, plus the issue checklist in this directory.

### Key Entities

- **Proxy attribution**: the task ID carried in the proxy marker userinfo; selected in the workbench,
  injected into the browser session, never inferred by the gate.
- **Repeater request**: method, absolute URL, headers, body; executed server-side; result carries status,
  headers, body, duration and the task it was attributed to.
- **Key directory**: per-user directory holding `jwt.key` and `secret.key`, with migration from the
  legacy exe-adjacent location.
- **Release artifact**: installer, standalone archive, engine bundle, checksums file, signature state.

## Success Criteria

### Measurable Outcomes

- **SC-001**: All 20 issues in `Testing.md` are closed with evidence, or explicitly carried to the next
  beta with an owner and a reason.
- **SC-002**: The four scope-gate cases still behave correctly: in-scope attributed 200, out-of-scope 403,
  un-attributed 403, second task with disjoint scope 403.
- **SC-003**: Three in-scope requests through the browser produce three records in Traffic.
- **SC-004**: A Repeater request to an external HTTPS target returns a real response in a packaged build.
- **SC-005**: A fresh Engine Bundle extraction leaves zero key material beside the executable.
- **SC-006**: Cold start reaches a usable UI in under 90 seconds (constitution), and one figure is used
  on every surface.
- **SC-007**: Starting the standalone build while the installed build runs produces a visible dialog,
  never a silent no-window exit.
- **SC-008**: The landing page passes the share/favicon/mobile checks in US4.
- **SC-009**: Signed artifacts report `Valid`; unsigned artifacts are labelled and have a recorded
  Defender/AV result.
- **SC-010**: G-build, G-run, G-auth, G-scope and G-ship are green and recorded.

## Assumptions

- The existing per-task scope model stays; this phase changes how browser traffic obtains attribution,
  not what the gate allows.
- `egress.MarkProxyURL` is the single attribution mechanism; no second scheme is introduced.
- The landing page remains the static site in `WebLandingPage/` and is deployed as-is.
- The certificate is purchased by the owner; the engineering work is the pipeline and verification.
- Windows is the primary distribution target; Linux packages are validated on Ubuntu x64.

## Dependencies and external actions

- Code-signing certificate (owner, external) - blocks FR-004 and SC-009 only.
- GitHub repository rename to a product name (owner) - FR-015 config can land before the rename.
- Defender-enabled Windows machine for the AV/SmartScreen result (SC-009).
- No macOS or ARM64 hardware is required for this phase.
