# VirusAI Constitution

A private offensive-security workspace: one Windows desktop application that owns its database,
its proxy and its AI, with no external service in the critical path.

## Core Principles

### I. The install is the product (NON-NEGOTIABLE)

A user installs VirusAI and runs it. No Docker, no WSL, no PostgreSQL server, no admin rights,
no cloud account, no first-run wizard that ends in a terminal.

- The engine supervises its own PostgreSQL cluster and adopts an existing one after a crash.
- Every runtime dependency ships inside the installer or is downloaded by a documented script.
- A cold start on a clean machine MUST reach a usable UI in under 90 seconds, warm start under 10.
- Any feature that cannot meet this rule is re-scoped, not excused.

### II. Scope is a gate, not a warning

The operator declares what is in scope; the product refuses everything else, at every layer.

- The recording proxy MUST NOT forward a request whose destination is outside the declared scope.
- The AI layer MUST NOT be able to schedule work against an out-of-scope asset, directly or through
  a tool it calls.
- There is no "ignore scope" toggle in the UI. A temporary widening is an explicit, logged act that
  names its reason and expires.
- This is the principle a bug bounty triager or a client auditor checks first. It never degrades
  for convenience.

### III. Evidence before assertion

A finding exists when there is a reproducible artifact, not when the model is confident.

- Minimum evidence: the control request, the attack request, and a diff that isolates the difference.
- Blind classes require an out-of-band confirmation, not an inference.
- Severity requires a named principal, a named resource and a stated consequence. No paragraph
  without all three.
- "No confirmed findings, coverage was X" is a valid delivery and is preferred over a weak finding.

### IV. Decoupled from upstream, additive over it

VirusAI is a derivative fork and stays one-way.

- Upstream merges are not a goal: module path, binary name, env vars, cookies and storage keys are
  ours (`github.com/virusboda/virusai`, `VIRUSAI_*`, `virusai_token`).
- No upstream feature is removed. Features are replaced only when the replacement covers the old
  behaviour and the old path is deleted in the same change.
- The brand is ours; the copyright is not. AGPL-3.0 obligations and the upstream notices in
  `NOTICE` are honoured on every distributed build.
- Transitional compatibility (accepting a legacy cookie or username) is allowed only with a comment
  that states the condition for deleting it.

### V. The desktop shell is the product surface

The embedded web UI is a view. Anything the product claims to do must be reachable in the shell.

- Terminal, proxied browser and file editor live in one workspace with draggable splits and
  detachable tabs.
- The proxy is operable from inside the app: pause, intercept, edit, forward, replay.
- A capability that only exists behind a curl command or a dev server is not shipped.

### VI. Local secrets stay local

- Provider keys and proxy material are encrypted at rest and never written to a log, a spec, a
  report or a commit.
- No telemetry, no phone-home, no analytics endpoint.
- The engine binds loopback by default. Exposing it on an interface is an explicit, documented act.

## Technology Constraints

- **Engine**: Go, one binary, `-tags embedui` embeds the UI for distribution.
- **Database**: PostgreSQL 16 binaries bundled under `pgsql/`, supervised by `pgkit`; the traffic
  store is SQLite. No database server may be assumed to exist on the machine.
- **Desktop**: Electron, TypeScript, `contextIsolation` on, `nodeIntegration` off, `sandbox` on.
- **UI**: Vite + React SPA served by the engine. No dev server in a packaged build.
- **Ports**: engine 8790, proxy 8791, PostgreSQL 8792. The original ARTEX instance keeps 8787/8788
  and the two must be able to run side by side.
- **Palette**: Jet Black `#0B0B0C`, Smoke Grey `#8A8D93`, Cherry Red `#C8102E`.

## Quality Gates

A change is not "done" until the gate it belongs to is green and the result is written down.

- **G-build** — `go build` and `tsc` both exit 0.
- **G-run** — the app starts on a clean data directory and `/api/health` returns 200.
- **G-auth** — first-run setup completes and a correct password signs in.
- **G-scope** — an out-of-scope request is refused by the proxy and by the AI layer.
- **G-evidence** — a finding holds control-vs-attack plus a replay.
- **G-ship** — the packaged installer runs on a machine without the build tree.

Gates are recorded in the engagement plan with the command that proved them. A red gate stops the
line; the work stays `needs_validation` and never becomes a confirmed finding.

## Development Workflow

- Spec Kit is the system of record: `.specify/` for the constitution and templates, `specs/NNN-*`
  for one phase each. A phase is specified before it is built.
- Work is organised in phases that can each be demonstrated on their own. A phase that cannot be
  demoed is not a phase.
- Documentation is part of the work: a run log, decisions with reasons, and the knowledge file are
  updated before a phase is called complete.
- The finder never validates. If one agent produces a candidate, a different one disposes of it.
- Chat is not state. If it matters, it is in a file.

## Governance

- This constitution supersedes ad-hoc preference. A conflict is resolved here or the constitution
  is amended first.
- Amendments are recorded with the reason and the date, and the version below is bumped.
- Every shipped phase states which principles it exercises and which gates it passed.

**Version**: 1.0.0 | **Ratified**: 2026-11-17 | **Last Amended**: 2026-11-17
