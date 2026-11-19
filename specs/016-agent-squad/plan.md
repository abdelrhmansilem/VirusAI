# Implementation Plan: 016 Agent Squad

**Spec**: `spec.md` | **Status**: draft | **Owner**: chief (plan), builder (execution)

## 1. Slices

| Slice | Delivers | Why first |
|---|---|---|
| S1 roles | `roles` table, seeds, tool manifest resolution | everything else references a role |
| S2 delegation | `delegate` tool, child task with role, structured result | the manager needs a squad before separation matters |
| S3 finding lifecycle | event rows, state machine, separation check | the gate that makes a finding worth reading |
| S4 review tools | `critique_finding`, `validate_finding`, reporter gate | the work itself |
| S5 coverage | `(asset, class, state, reason)` rows and a manager view | honest negative results |

## 2. Data

`db/migrations/0009_agent_squad.sql`:

```sql
CREATE TABLE roles (
  name TEXT PRIMARY KEY,
  prompt_key TEXT NOT NULL,
  capabilities TEXT[] NOT NULL,
  tool_families TEXT[] NOT NULL,
  active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS role TEXT REFERENCES roles(name);
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS delegated_by BIGINT REFERENCES tasks(id);
ALTER TABLE findings ADD COLUMN IF NOT EXISTS found_by TEXT;
CREATE TABLE finding_events (
  id BIGSERIAL PRIMARY KEY,
  finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
  from_state TEXT, to_state TEXT NOT NULL,
  actor TEXT NOT NULL, role TEXT, reason TEXT,
  evidence JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE finding_reviews (
  id BIGSERIAL PRIMARY KEY,
  finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
  stage TEXT NOT NULL CHECK (stage IN ('critique', 'validation')),
  verdict TEXT NOT NULL, reviewer TEXT NOT NULL, role TEXT NOT NULL,
  gates JSONB NOT NULL DEFAULT '[]'::jsonb,
  kill_conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
  evidence JSONB NOT NULL DEFAULT '[]'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE coverage (
  task_id BIGINT NOT NULL, asset TEXT NOT NULL, class TEXT NOT NULL,
  state TEXT NOT NULL, reason TEXT, updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (task_id, asset, class)
);
```

The current state of a finding is the latest `finding_events.to_state`; the `findings` row keeps a denormalised column for cheap listing, updated in the same transaction.

## 3. Roles and manifest resolution

Seeds replace the per-agent switch in `agent/toolcatalog.go` with data:

| Role | Capabilities | Tool families |
|---|---|---|
| manager | manage, report | orchestration, fs-read, proxy-read |
| recon | find | fs, term, proxy, browser |
| webapp | find | fs, term, proxy, browser |
| api | find | fs, term, proxy-read |
| mobile | find | fs, term, proxy |
| cloud | find | fs, term, proxy-read |
| critic | validate | fs-read, proxy-read, browser-read |
| validator | validate | fs-read, proxy, browser-read |
| reporter | report | fs-read, ide |
| qa | validate, report | fs-read |

Resolution: at run start the server loads the task role, reads `capabilities` and `tool_families`, and builds the manifest. A task with no role keeps today behaviour for legacy rows and is marked `role_missing` in the run header so it is visible, not silent.

## 4. Delegation

`delegate(role, goal, scope, done_when)` in the orchestration tool set:

1. Validate the role exists and is active; validate `scope` is a subset of the parent task scope (host and asset comparison), refuse otherwise.

2. Insert the child task with `role`, `delegated_by`, the copied scope and the goal.

3. Start it on the existing spawn path so the run loop and the trace tools keep working.

4. On completion return `{task_id, role, candidates[], evidence[], coverage_summary, open_questions[]}` built from rows, never from the model text.

Cap on depth (default 3) and on children per task (default 8) to stop delegation storms; both are settings with tests.

## 5. Finding lifecycle

```
draft -> candidate -> critiqued -> validated -> reported
                         \-> rejected
candidate -> rejected            (validator may reject directly, with reason)
```

Rules:

- `candidate` requires at least one evidence artifact (exchange id, file path, or tool call id).

- `critiqued` requires a `finding_reviews` row with `stage = critique` and at least one kill condition.

- `validated` requires `stage = validation`, a replay artifact and two named gates with results.

- `reported` requires `validated` and a report body that references the review id.

- No transition is allowed from an agent whose id equals `found_by`; the attempt writes a `violation` event.

Implementation: one `Transitions` map in `db/finding_state.go`, one `CanTransition(finding, actor, role, target) (bool, reason)`. Both HTTP and tool paths call it; there is no back door in SQL and no direct column write outside the function.

## 6. Review tools

- `critique_finding(finding_id, kill_conditions[], verdict, notes, evidence[])` - role must have `validate`; writes `stage = critique`.

- `validate_finding(finding_id, gates[], replay_artifact, verdict, notes)` - role must have `validate`; refuses without a replay artifact; writes `stage = validation`.

- `attach_evidence(finding_id, kind, ref)` - any role that can see the finding.

- `record_coverage(asset, class, state, reason)` - roles with `find` or `validate`.

- `update_finding_report` gains a guard: refuses while the finding is not `validated`.

## 7. Coverage

The planner seeds one row per in-scope asset per planned class with state `untested`. A tester sets `tested`, `not_applicable` or `blocked` with a reason. The manager view is a sum per class and per asset. A blocked row is not a pass; the report lists blocked classes in a gaps section.

## 8. Security analysis

- **Self-validation** is the failure mode this phase exists for. Enforced at the transition function, tested both via the tool and via the HTTP endpoint, because a UI path that skips the check is the same bug.

- **Scope is not inherited implicitly**: a child task gets an explicit copied scope, validated as a subset; a child cannot widen. A test attempts a widening delegation and expects refusal.

- **Role escalation**: the tool manifest is rebuilt from the role at run start; an agent cannot call a tool it was not granted even if the model knows the name. The manifest test asserts absence.

- **Prompt injection cannot promote a finding**: only the transition function writes state, and it ignores model text.

- **Audit**: violation events are visible to the operator and never deleted by a tool.

## 9. Tests and gates

| Gate | Evidence |
|---|---|
| G-build | `go build ./...`, web `tsc --noEmit` |
| G-run | clean data dir, roles seeded, a scripted squad run produces three child tasks |
| G-auth | manifest test: a role cannot call a family it was not granted; self-validation refused on both the tool and the HTTP path |
| G-scope | a child delegation with a wider scope is refused; a child with a narrower scope runs |
| G-evidence | every `reported` finding has a validation row and an artifact; query returns zero rows otherwise |
| G-ship | one local end-to-end run: plan, recon, one class test, critique, validation, report |

Unit: `db/finding_state_test.go` (full transition matrix, 6x6), `db/roles_test.go`, `server/delegate_test.go`, `agent/toolcatalog_role_test.go`, `server/coverage_test.go`.

The transition matrix test is the centrepiece: every (state, actor, role, target) combination is enumerated with an expected result. No hand-picked cases.

## 10. Risks

| Risk | Mitigation |
| Legacy findings have no state | migration assigns `reported` to findings that already have a report body and `candidate` to the rest, logged with counts; nothing is deleted or hidden |
| Roles become a configuration burden | ten seeds ship; the operator edits, never writes from scratch |
| Self-validation check breaks a legitimate retest flow | a retest creates a new finding version with its own `found_by`, so the same agent can retest a different row |
| Delegation storms | depth and width caps with tests |
| Coverage becomes busywork | the planner seeds the matrix; a tester edits rows, never creates them |

## 11. Rollout order

S1 roles -> S2 delegation -> S3 lifecycle -> S4 review tools -> S5 coverage. Phase 005 addendum starts after S1, because skills bind to roles.
