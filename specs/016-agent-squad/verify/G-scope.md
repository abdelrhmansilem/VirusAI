# G-scope - 016 (delegated scope is a subset)

Evidence (targeted.out, TARGETED_EXIT=0):
- server TestDelegateScopeWideningRefusedNarrowerRuns - wider host refused,
  narrower host inside parent domain runs.
- server TestDelegateNonHostScopeWideningRefused - the exact hole found in review:
  company row absent from parent refused with "widening is not allowed" and NO child
  created; keyword matching a parent host row refused; unknown kind refused;
  an equal parent-declared keyword row still runs.
- Both paths reuse db.ScopeAllowsHost (the single host gate, PLAN invariant 2).
- parent id from run context only, never a model argument.

G-scope: GREEN
