# Feature Specification: Projects, sessions, notes and durable memory

**Feature Branch**: `004-memory-projects`

**Created**: 2026-11-17

**Status**: 004A implemented + verified at `ce77af5` — projects, sessions, memory and recall landed with gates PASS. UI slice (notes / IDE in `web/`) is in flight under Gemini and uncommitted at HEAD `6af8c52`; 004B per-project roots deferred

**Input**: "Projects and sessions, notes with embedded images, and a memory that survives a restart so
I do not start from zero every time."

## Why this phase exists

An engagement is longer than a chat. The operator needs the work organised by project and session,
needs to keep observations with screenshots next to the target, and needs the AI to remember what was
already tried. Today the engine has exploration sessions (`GET /api/exploration/main-sessions`,
`POST /api/exploration/main-session/new` in `server/server.go:810-811`) but no notes, no project
object and no durable operator-visible memory.

## User Scenarios & Testing

### User Story 1 - One project, many sessions (Priority: P1)

An operator creates a project per engagement, then opens a session per working block. Notes, traffic
and findings remain attached to the project and are visible when they return the next day.

**Independent Test**: create a project, two sessions, write a note in one, switch to the other and
back, restart the app, confirm the note is still there under the right project.

**Acceptance Scenarios**:

1. **Given** no projects, **When** the operator creates one and names it, **Then** it appears in a
   project list and can be made current.
2. **Given** a current project, **When** a new session starts, **Then** it is linked to that project and
   records its start time and the active scope at that moment.
3. **Given** a previous session, **When** it is reopened, **Then** its notes and captured context are
   restored without affecting another session.

### User Story 2 - Notes with images (Priority: P1)

An operator writes markdown notes and pastes or embeds a screenshot. The image survives the restart
and is shown inline in the preview. The desktop shell already registered a custom `virusai-file`
scheme for this purpose (`desktop/src/main/index.ts:38-40`).

**Acceptance Scenarios**:

1. **Given** a note, **When** the operator pastes an image, **Then** it is stored under the project's
   data directory and referenced by a relative path.
2. **Given** a note with an embedded image, **When** the preview opens, **Then** the image renders
   inline in the desktop app.
3. **Given** a note whose image file was deleted, **When** the preview opens, **Then** it shows a
   missing-image marker, not a broken layout or a crash.

### User Story 3 - Memory across runs (Priority: P2)

At the start of a new session, the AI can recall confirmed facts from earlier sessions in the same
project, with their provenance, and cannot recall facts from another project.

**Acceptance Scenarios**:

1. **Given** a confirmed fact in project A, **When** a new session in A begins, **Then** the fact is
   available to the agent with its source and session id.
2. **Given** a project B, **When** the agent is asked about the fact, **Then** it is not available.
3. **Given** a fact recorded as a hypothesis, **When** recall happens, **Then** it is labelled as
   unconfirmed and is never presented as a finding.

### Edge Cases

- Renaming a project must not break relative image paths.
- Deleting a project must require an explicit confirmation naming its session count.
- An image larger than the configured limit must be refused with a reason.
- Memory writes from two concurrent sessions must not overwrite one another.

## Requirements

- **FR-001**: A project MUST own sessions, notes and their attachments.
- **FR-002**: Exactly one project MUST be current at a time; a new session binds to it.
- **FR-003**: Notes MUST be markdown, stored as text, with attachments referenced by relative path.
- **FR-004**: The desktop shell MUST render embedded images through its privileged file scheme.
- **FR-005**: The AI MUST be able to recall only facts belonging to the current project.
- **FR-006**: Recalled facts MUST carry provenance and a confirmed/unconfirmed state.
- **FR-007**: Project deletion MUST be an explicit confirmed action, never a side effect.
- **FR-008**: The existing exploration-session endpoints MUST keep working; this phase extends them.

## Success Criteria

- **SC-001**: A note and its image survive a full app restart and render inline.
- **SC-002**: Cross-project recall returns zero facts in a two-project test.
- **SC-003**: Session switching does not mix notes or traffic between sessions.

## Assumptions

- The existing exploration sessions are the seed for the project/session model; they are extended,
  not replaced.
- Attachments live under the app's data directory, not in the workspace root the user is testing.
- Confirmed facts follow the evidence rule of the constitution: no severity without impact.
