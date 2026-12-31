# 024 G-auth - the role header cannot be widened by a model

Gate question: at run start, can a model claim a role that gives it more than the
task it was started for?

Answer: no. The role is read from the task row by the server and put into the run
header; every family gate reads it from that header and takes no role argument, so
there is no place for a model to supply one.

## Where the role comes from

- `agent.RunInfoFor(taskID, ...)` fills `Role` from the installed `RoleResolver`,
  which the server wires to the task row (`agent/runinfo.go`). No other path sets
  the header for a run, and a task with no role comes back `RoleMissing`, not
  `Role` guessed.
- The family gates read it back out of the context: `RequireCandidateClassOwnership`
  (T012) and `RequireTierClassOwnership` (T013) both call
  `RunInfoFrom(ctx).Role`. Neither function accepts a role, so a tool argument
  named `role` has nothing to reach.

## Evidence

| Property | Test |
|---|---|
| A forged `role_claim` in the tool arguments does not change the role loaded from the task row | `server TestDelegateRoleFromDBNotModel` |
| A forged `task_id` / `parent_ref` does not re-parent a run | `server TestDelegateParentFromContextNotModel` |
| A task with no role keeps legacy tool behavior but is flagged `role_missing` | `server TestRoleMissingFailsClosedAndIsFlagged` |
| A non-family run may record a candidate but cannot assert `specialist_validated` for a class it does not own | `agent TestFamilyGatesUseTheRunHeaderNotToolInput` |
| A run with **no** role header cannot assert `specialist_validated` either - the gate does not fall back to permissive | `agent TestFamilyGatesUseTheRunHeaderNotToolInput` |
| The owning family still passes, so the refusals above are about the header and not about a broken gate | `agent TestFamilyGatesUseTheRunHeaderNotToolInput` |

## What this does not claim

- It does not claim a model cannot *pick* a role at delegation: delegation is gated
  by the `manage` capability of the DB role (`TestDelegateRoleFromDBNotModel`), and
  the child run then carries its own DB row's role.
- It says nothing about a human with database access editing a task's role. That is
  an operator action, not a model one.
