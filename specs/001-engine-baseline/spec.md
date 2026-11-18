# Feature Specification: Engine baseline — a fork that owns itself

**Feature Branch**: `001-engine-baseline`

**Created**: 2026-11-17

**Status**: Implemented (retro-specification: written after the code, verified by the gates below)

**Input**: "A private fork of ARTEX that installs and runs on Windows with no Docker, no WSL and no
external database, and that no longer carries the upstream name."

## Why this phase exists

Everything after it depends on a process the app can start and stop on its own. The upstream product
assumes an operator who can run PostgreSQL, configure a DSN and open a terminal; that assumption is
incompatible with a desktop installable. This phase removes the assumption and the upstream identity
in the same move, so later phases build on a stable base.

## User Scenarios & Testing

### User Story 1 - Install and run with nothing preinstalled (Priority: P1)

An operator copies VirusAI to a Windows machine that has no database, no container runtime and no
WSL. They double-click the launcher. The window shows a progress splash, then the sign-in page.

**Why this priority**: without it there is no product, only a development environment.

**Independent Test**: delete the data directory, start the app, measure the time until the UI is
usable. No manual step of any kind is allowed between launch and the first page.

**Acceptance Scenarios**:

1. **Given** a machine with no PostgreSQL, **When** the app starts on an empty data directory,
   **Then** it initialises a cluster, starts it, creates its schema and serves `/api/health` 200.
2. **Given** a cluster already initialised, **When** the app restarts after a crash, **Then** it
   adopts the running cluster instead of initialising a second one, and starts in seconds.
3. **Given** the app is running, **When** the operator quits from the window, **Then** the engine and
   the database stop with it and no orphan process survives.

### User Story 2 - A separate identity from upstream (Priority: P1)

A developer reads the tree and sees one product: `github.com/abdelrhmansilem/virusai`, `cmd/virusai`,
`VIRUSAI_*` environment variables, `virusai_token`, no upstream name in the source.

**Why this priority**: the fork is private and one-way. A half-renamed tree makes every later change
ambiguous and invites an accidental merge.

**Independent Test**: grep the source tree for the upstream identifier, excluding vendored
dependencies and built assets. Only licence and notice references may remain.

**Acceptance Scenarios**:

1. **Given** the repository, **When** searching for the upstream name in Go and desktop sources,
   **Then** only `NOTICE` and the licence header of the derivative work mention it.
2. **Given** the upstream remote, **When** attempting a push, **Then** it is refused; the remote is
   fetch-only.

### User Story 3 - Both products run side by side (Priority: P2)

The original installation keeps working while VirusAI runs, on the same machine, with separate data
and separate ports.

**Independent Test**: start both, confirm four listening ports and two independent data directories.

**Acceptance Scenarios**:

1. **Given** upstream is listening on 8787/8788, **When** VirusAI starts, **Then** it binds 8790/8791
   and 8792 for its database and neither process is disturbed.

### Edge Cases

- A stale connection string in the desktop settings points at a database that no longer exists: the
  app must surface the error and offer to forget it, not hang in the splash.
- A previous run was killed with the window closed: the next start must adopt or clean the leftover
  cluster, never fail with "directory exists but is not empty".
- The engine binary is replaced while a process still holds it: the launcher must fail loudly rather
  than run a stale build.

## Requirements

### Functional Requirements

- **FR-001**: The engine MUST supervise a PostgreSQL cluster: initialise on first run, start it,
  detect an already-running cluster and adopt it, and stop it on exit.
- **FR-002**: The cluster password MUST be generated locally and never committed; the initialisation
  password file MUST NOT be written inside the cluster directory.
- **FR-003**: The engine MUST write its runtime state under a single data directory and its signing
  keys outside the browsable directory.
- **FR-004**: The desktop shell MUST own the engine's lifetime: spawn, health-check, restart after a
  crash, terminate on quit.
- **FR-005**: The shell MUST mirror engine output to a file under the user data directory, because a
  packaged app has no console and the first-run setup token is only printed there.
- **FR-006**: A failed page load MUST degrade to a readable message, never an unhandled rejection or
  a blank window.
- **FR-007**: First-run setup MUST accept a one-time token and a password of at least the documented
  length, store only a hash, and issue a session token on success.
- **FR-008**: The desktop build MUST package the engine binary, the PostgreSQL binaries and the
  skills directory as extra resources, so `npm run dist` produces an installable artifact.
- **FR-009**: The system MUST ship the AGPL-3.0 licence and a notice naming the upstream project, the
  bundled PostgreSQL licence and the brand reservation.

### Key Entities

- **Cluster**: a data directory, a port, a generated password, a lifecycle state
  (`absent → initialising → running → adopted → stopped`).
- **Engine process**: supervised child with a health contract on `/api/health`.
- **Settings**: per-user file holding ports, workspace root, optional external DSN, proxy preference.

## Success Criteria

- **SC-001**: A clean start reaches a usable UI in under 90 seconds with no manual step.
- **SC-002**: A warm start reaches a usable UI in under 10 seconds.
- **SC-003**: Zero upstream identifiers remain in source, excluding licence and notice text.
- **SC-004**: Both VirusAI and the original installation run simultaneously without port or data
  collisions.
- **SC-005**: Quitting the app leaves no engine and no database process behind.

## Assumptions

- The operator's machine may have no outbound network at first launch; the installer carries the
  database binaries.
- Windows is the reference platform; the engine stays portable, the shell is not.
- The original installation is out of scope: it is never modified, migrated or read.
