# VirusAI

A private offensive-security workspace for Windows. One desktop application with a terminal, an
instrumented browser and a file editor in the same window, backed by an engine that owns its own
database and its own recording proxy.

> **Status: early development.** Phases 001 (engine baseline) and 002 (workspace) are working.
> The proxy records traffic and enforces a fail-closed scope gate. See [the phase map](specs/README.md)
> for what is built, what is next and what is only specified.

## What works today

- **One app, no prerequisites.** The engine supervises a private PostgreSQL 16 cluster. No Docker,
  no WSL install, no external database, no admin rights. WSL is only needed if you choose the WSL
  terminal profile.
- **Three panes in one workspace.** Files/editor, terminal and an embedded browser, with draggable
  dividers and detachable panes.
- **Two shells on one page.** PowerShell and WSL tabs live side by side, each with its own process.
- **Instrumented browser.** The embedded browser routes through the recording proxy; captured
  exchanges are searchable in `/api/traffic` and in the Traffic view.
- **Hard identity separation.** VirusAI uses 8790 (engine), 8791 (proxy) and 8792 (database) isolated from other local services.

## Run it

From a clone of this repository:

```bat
go build -tags embedui -o virusai.exe .\cmd\virusai
run-desktop.bat
```

The first launch initialises the database and can take about 45 seconds. Later launches adopt the
running cluster and are back in a few seconds. The engine prints a one-time setup token to
`%APPDATA%\VirusAI\engine.log` and copies it to the clipboard; open `/setup`, paste it, set a
password of at least 12 characters, then sign in with username `VirusAI`.

Runtime state lives under `%APPDATA%\VirusAI\`:

| Path | Contents |
|---|---|
| `data/pg` | the private PostgreSQL cluster |
| `data/traffic` | recorded exchanges and the proxy CA certificate |
| `settings.json` | ports, workspace root, optional external DSN |
| `engine.log` | engine output, including the first-run setup token |

`VIRUSAI_DEV_UI=http://127.0.0.1:3000` switches the window to a local dev server. The launcher only
sets it when you pass `--dev-ui`; a packaged build uses the UI embedded in the engine binary.

## Ports

| Port | Service |
|---|---|
| 8790 | engine HTTP API and embedded UI |
| 8791 | recording proxy |
| 8792 | embedded PostgreSQL |

## Responsible use

This is an offensive-security tool. Only point it at systems you own or have written authorisation
to test. The recording proxy enforces a fail-closed scope gate: with no active task, an empty scope, or a host outside the declared scope rows, every proxied request is refused with a 403 before it reaches the target. Declare scope for the engagement before browsing through the embedded browser.
*you* are the gate — declare the target in your notes and keep a record of what you touched.

## Layout

| Path | Role |
|---|---|
| `cmd/virusai` | engine entry point and flags |
| `pgkit/` | embedded PostgreSQL supervisor |
| `server/`, `agent/`, `intercept/`, `traffic/`, `db/`, `guard/` | the engine |
| `pty/` | pseudo-console backend for the terminal panes |
| `desktop/` | Electron shell, TypeScript |
| `web/` | React UI served by the engine |
| `docs/`, `specs/`, `.specify/` | product documentation and Spec Kit records |

The build phases are specified in [`specs/`](specs/README.md). Product principles are in
[`.specify/memory/constitution.md`](.specify/memory/constitution.md).

## Licence and provenance

VirusAI is proudly built and developed on top of the [ARTEX](https://github.com/BaaRai/ARTEX) offensive security architecture, licensed under GNU AGPL-3.0, introducing major enhancements in self-contained Desktop distribution, dynamic port routing, LLM orchestration, EDR evasion capabilities, and streamlined zero-friction UX.

> *"VirusAI مبني ومطور على محرك ARTEX الأمني، مع إضافة تحسينات هائلة في الـ Desktop والـ LLM Orchestration وتجاوز الـ EDR وتسهيل الاستخدام للمستخدم النهائي."*

The upstream copyright is not transferred; see [NOTICE](NOTICE) for the full attribution, the PostgreSQL licence and the brand reservation. The VirusAI name and visual identity are the author's and are not licensed for reuse by a fork.

`LICENSE` contains the GNU Affero General Public License v3.0.
