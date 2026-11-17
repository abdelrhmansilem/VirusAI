# Feature Specification: Distribution and first-run experience

**Feature Branch**: `006-distribution`

**Created**: 2026-11-17

**Status**: Portable distribution built + clean-install smoke test passed (146.6 MB portable, run from isolated data dir → `/api/health` 200; G-ship GREEN). This is NOT a completed "Signed installer": code signing, auto-update and application icon remain open follow-ups

**Input**: "A productizable installable — like VS Code or Burp — with my branding, AGPL obligations
met, and a first run that needs no terminal."

## Why this phase exists

Phases 001 and 002 make the app work from the build tree. Shipping it requires an installer that
carries the engine, the database binaries and the skills; a first-run flow that does not assume the
operator read a README; and a licence story that is honest about the AGPL derivative.

## User Scenarios & Testing

### User Story 1 - Install on a clean machine (Priority: P1)

An operator runs the installer on a Windows machine with none of the build tree present. The app
starts, initialises its database, shows the setup page, accepts the setup token and a password, and
reaches the workspace.

**Acceptance Scenarios**:

1. **Given** an install with no `D:\Security\VirusHunt`, **When** the app starts, **Then** it finds the
   bundled engine, `pgsql/` and `skills/` under its own resources.
2. **Given** an empty user-data directory, **When** setup completes, **Then** the operator reaches
   `/ide` without a terminal.
3. **Given** the app is quit, **When** it is relaunched, **Then** it adopts its data and signs in with
   the password set on first run.

### User Story 2 - One brand, no upstream identity (Priority: P1)

Everything the operator sees says VirusAI: window title, icons, splash, sign-in, setup, reports. The
upstream name appears only where the AGPL requires attribution.

**Acceptance Scenarios**:

1. **Given** a packaged build, **When** every screen is visited, **Then** only the VirusAI brand is
   visible.
2. **Given** the distribution bundle, **When** its licence files are inspected, **Then** the AGPL
   text, the upstream attribution in `NOTICE`, the PostgreSQL licence note and the brand reservation
   are all present.

### User Story 3 - Safe diagnostics (Priority: P2)

When the engine fails, the operator can get a useful error without a console. Diagnostics never
include provider keys, session tokens or target URLs with secrets.

**Acceptance Scenarios**:

1. **Given** a failed engine start, **When** the error panel opens, **Then** it shows the last engine
   log lines and the exact failing step.
2. **Given** a diagnostic bundle is exported, **When** its contents are inspected, **Then** no key,
   token or cookie value is present.

### Edge Cases

- Windows Defender may quarantine an unsigned portable build; the distribution path must be documented
  and signing must be a stated follow-up, not an assumed feature.
- An existing user-data directory from a development build must either be usable or produce a clear
  migration message — never a silent login loop.
- A debug port or dev-tools flag must never be present in a shipped build.

## Requirements

- **FR-001**: `npm run dist` MUST produce a portable build and `npm run dist:nsis` an installer, both
  carrying the engine, PostgreSQL binaries and curated skills.
- **FR-002**: The app MUST resolve all runtime resources relative to its own installation, not the
  build tree or the current directory.
- **FR-003**: The shipped UI MUST be embedded in the engine binary; no dev server may be required.
- **FR-004**: First-run setup MUST be completable from the app alone.
- **FR-005**: The shipped build MUST NOT enable remote debugging or a CDP port.
- **FR-006**: All user-visible strings MUST use the VirusAI brand; upstream references are confined to
  `NOTICE` and the licence.
- **FR-007**: Diagnostic exports MUST be redacted before they leave the app.

## Success Criteria

- **SC-001**: The installer runs on a machine with no build tree and reaches the workspace.
- **SC-002**: No upstream name appears in the UI.
- **SC-003**: No key, token or cookie appears in an exported diagnostic bundle.

## Assumptions

- Windows is the first supported platform; other platforms are not promised.
- Code signing is a follow-up dependency, not a feature this phase can conjure.
- The AGPL source-offer obligation is satisfied by the repository plus `NOTICE`, not by hiding it.
