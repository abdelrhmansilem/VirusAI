# Feature Specification: Workspace — terminal, browser and files in one surface

**Feature Branch**: `002-ide-workspace`

**Created**: 2026-11-17

**Status**: In progress

**Input**: "One window with a real terminal (PowerShell and WSL on the same page), a browser that
goes through my proxy, and my files next to them — the way a desktop tool works, not a browser tab."

## Why this phase exists

An operator switches between a shell, a browser and an editor dozens of times per session. Every
switch costs context: the proxy is forgotten, the wrong terminal is used, a payload is retyped. The
workspace removes the switch. It is also the reason the product cannot be a web page — the terminal
needs a pseudo-console, the browser needs a real network stack and the files need disk access.

## User Scenarios & Testing

### User Story 1 - Two shells, one page (Priority: P1)

An operator keeps a PowerShell pane for Windows tooling and a WSL pane for the Linux toolchain, side
by side, in the same window, both alive at once.

**Why this priority**: the toolchain is split across the two environments. A single-shell workspace
forces the operator back to an external terminal, which defeats the phase.

**Independent Test**: open both profiles, run a command that only works in one of them in each pane,
confirm independent output, independent working directory and independent lifetime.

**Acceptance Scenarios**:

1. **Given** an empty workspace, **When** the operator opens a PowerShell pane and a WSL pane,
   **Then** both accept input and neither blocks the other.
2. **Given** both panes are running, **When** one pane's process exits, **Then** that pane reports
   the exit code and the other keeps running.
3. **Given** a long-running command, **When** the operator resizes the pane, **Then** the terminal
   reflows without killing the process.

### User Story 2 - A browser that is already instrumented (Priority: P1)

An operator opens a target in the workspace browser and the traffic is already in the proxy, with no
certificate warning and no manual proxy configuration.

**Why this priority**: the proxy is only useful if using it is easier than not using it.

**Independent Test**: navigate to an in-scope host in the browser pane, then confirm the request
appears in the proxy history, including the response body.

**Acceptance Scenarios**:

1. **Given** the workspace browser is enabled, **When** the operator loads an in-scope page,
   **Then** the exchange appears in the proxy history with request and response bodies.
2. **Given** a host outside the declared scope, **When** the operator navigates to it,
   **Then** the request is refused and the refusal is visible, not silently dropped.
3. **Given** the proxy is paused, **When** a page issues three requests, **Then** they queue and the
   operator can inspect, edit and forward each one.

### User Story 3 - Files without leaving the app (Priority: P2)

An operator browses the workspace directory, opens a file, edits and saves it, and creates a payload
file the terminal can immediately use.

**Independent Test**: create a file in the tree, write to it, run it from the terminal pane, read the
output.

**Acceptance Scenarios**:

1. **Given** a workspace root, **When** the operator opens the file tree, **Then** directories and
   files are listed with size and modification time, and the root cannot be escaped by a relative
   path.
2. **Given** a text file, **When** it is opened, **Then** it is editable and saving writes it back to
   disk with its original name.
3. **Given** a binary or oversized file, **When** it is opened, **Then** the editor refuses with a
   reason instead of corrupting it.

### User Story 4 - Layout that survives (Priority: P2)

An operator drags the split between panes, detaches a pane into its own window, and reopens the app
to the same layout.

**Independent Test**: arrange three panes, quit, relaunch, compare the layout and the open tabs.

**Acceptance Scenarios**:

1. **Given** three panes, **When** the operator drags a divider, **Then** the neighbouring panes
   resize together and no pane collapses below its minimum.
2. **Given** a pane, **When** it is detached, **Then** it becomes a window that keeps its session and
   can be re-attached.
3. **Given** a saved layout, **When** the app restarts, **Then** the panes and their tabs are restored
   without re-running the previous commands.

### Edge Cases

- A shell profile that does not exist on this machine (e.g. no WSL installed) must fail with an
  actionable message, not an empty pane.
- A terminal that dies while the app is closing must not delay the quit.
- The browser pane must not be able to read the operator's cookies from the main window: separate
  session partition.
- A path outside the workspace root must be refused even when the OS would allow it.

## Requirements

### Functional Requirements

- **FR-001**: The workspace MUST host at least three pane types: terminal, browser, files/editor.
- **FR-002**: Terminal panes MUST support at least two profiles on the same page: Windows PowerShell
  and a WSL distribution, selected per pane.
- **FR-003**: Terminal panes MUST implement a real pseudo-console over a websocket: keystrokes in,
  output and exit status out, resize honoured.
- **FR-004**: Terminal panes MUST survive a UI re-render and MUST be individually closable.
- **FR-005**: Browser panes MUST render through a separate Electron session partition routed at the
  recording proxy by default.
- **FR-006**: The browser pane MUST surface the proxy's own refusal for out-of-scope destinations.
- **FR-007**: The files pane MUST list, read, write, create and delete inside the workspace root
  only, rejecting traversal.
- **FR-008**: The editor MUST refuse binary and oversized files with a stated reason.
- **FR-009**: Panes MUST be resizable by dragging and detachable into a window that preserves state.
- **FR-010**: The layout MUST persist across restarts: pane arrangement and open tabs, not their
  command history.
- **FR-011**: A pane that fails to start MUST report why in place, without taking the window down.

### Key Entities

- **Pane**: type, profile or URL or path, size, detach state.
- **Terminal session**: profile, process, working directory, exit status.
- **Browser tab**: partition, current URL, proxy state.
- **Workspace root**: the single directory all file operations are relative to.

## Success Criteria

- **SC-001**: PowerShell and WSL panes run simultaneously with independent output.
- **SC-002**: A page loaded in the browser pane appears in the proxy history within one second.
- **SC-003**: A file created in the editor is runnable from the terminal pane without a manual refresh.
- **SC-004**: A three-pane layout is restored after restart with the same proportions.
- **SC-005**: No path outside the workspace root is readable or writable through the API.

## Assumptions

- The operator has WSL installed when they choose the WSL profile; the app states the requirement
  instead of installing it.
- The engine serves the UI; the shell does not host its own copy.
- The recording proxy is the same component the interceptor phase (003) will drive; this phase only
  consumes it.

## Known defect - browser shows ERR_FAILED on every page (2026-11-19)

**Status update (2026-11-19, later)**: fix implemented — FR-012..FR-016 land in `desktop/src/main/certpin.ts` (+ `browser.ts`, `browser-pane.tsx`); evidence and the one recorded deviation (Electron 45 has no `Certificate.fingerprint256`; DER byte equality used instead) are in `verify-2026-11-19-certpin.md`. G-build green on desktop tsc / web tsc / `go build`. SC-006 still needs the live GUI run and is **not** claimed.

**Observed**: the desktop browser pane returns `ERR_FAILED (-2)` for `https://google.com`, before any proxy response is stored.

**Diagnosis**: Chromium error `-2` is `net::ERR_FAILED`, and the app itself returns `-2` from the certificate verify proc in `desktop/src/main/index.ts:513`. The path is: `WebContentsView` session proxy set to `127.0.0.1:8791`, every certificate checked against the mitmproxy CA. The CA on disk is valid (`CN=mitmproxy`, 2026-11-14 to 2029-11-15), self-verifies with `X509Certificate.verify()`, and a synthetic leaf chains to it under openssl. The chain is not the problem; the check is. Two concrete faults:

1. `mitmCaKey` caches a `null` result permanently. If the first call happens before the engine writes the CA file, every later call reads `null` and rejects.

2. The leaf is reconstructed from `request.certificate.data` and parsed as a single `X509Certificate`. When the buffer is not exactly one DER leaf, parsing fails and the proc rejects a legitimate chain.

**Required fix**:

- **FR-012**: The verify proc MUST compare `request.certificate.issuerCert.fingerprint256` with the fingerprint of the CA at a path resolved once per session, and MUST accept when `verificationResult === "OK"` and the fingerprint matches. It MUST NOT parse a PEM bundle built from `data`.

- **FR-013**: A failed CA read MUST NOT be cached. The proc MUST retry on the next call and MUST log one line with the resolved path and the error.

- **FR-014**: Every rejection MUST log a reason code (`no-ca`, `issuer-mismatch`, `verify-failed`, `parse-error`) so a failure is diagnosable from the engine log alone.

- **FR-015**: The browser pane MUST show the reason code, not a bare `ERR_FAILED`.

- **FR-016**: The web-mode browser (iframe over `/api/browser/proxy-view`) MUST be labelled `Preview` in the UI and MUST NOT be presented as the same capability. It cannot carry POST bodies, WebSockets or origin semantics, so a test that needs them is a desktop-only test.

**Success criterion**:

- **SC-006**: With the engine running and capture on, `https://example.com` loads in the desktop pane, appears in proxy history, and the log shows no rejection reason. A deliberate mismatch (wrong CA) is rejected with `issuer-mismatch`.
