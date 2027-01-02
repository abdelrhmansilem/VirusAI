---
owner: builder (T029, critic pass)
created: 2027-01-02
status: two defects found, both fixed
---

# Critic pass: the scope-fence claim (T029)

Adversarial read of the claim this phase rests on. For each part: what is claimed, what would falsify it,
what was checked, and what was found.

**The claim:** *nothing the engine does can escape the fence - the capability is off by default, the scope
check runs before any subprocess exists, and the policy answers for all five tools.*

## Claim 1 - "the scope check runs before anything is started"

**Would be falsified by:** a directory created, a process spawned or a file written before the check.

**Checked:** `spawn_scan` runs `scope.check` first and creates the run directory only after it returns;
the refusal tests assert no run directory and no process exist afterwards, and the preflight - the only
other thing that runs anything - is called last in the Go gate so a refusal costs no probe.

**Found:** holds. The order is the security property and the tests observe it rather than assert it.

## Claim 2 - "the policy answers for all five tools"

**Would be falsified by:** a tool that reaches the engine while the policy is `blocked`, or a `proxied`
policy that quietly behaves as `lab-only` and lets a direct connection through.

**Checked:** `authorizeStrixTool` refuses all five names under `blocked`, refuses `proxied` as not
implemented rather than serving it, and refuses an unknown tool name even when everything else would allow
it. The bridge's own `check` refuses the same two policies.

**Found:** holds at the gate. **But the gate has no caller**: the Go-side `authorizeStrixTool` is not called
by anything in the tree, because the tool handlers that would call it arrive with the runner. Today the
fence that actually guards a subprocess is the bridge's own `check`, and the Go gate is a rule waiting for a
caller. This is recorded, not hidden - `G-auth.md` says the same.

## Claim 3 - "lab-only means a local lab allowlist"

**Would be falsified by:** an allowlist entry that authorizes the whole internet, or a private address
treated as implicitly local.

**Checked:** the entry parser refuses wildcards, ports, URLs and malformed CIDRs; a private or reserved
address is refused unless it is listed; the empty list authorizes nothing.

**Found - defect 1 (fixed):** a prefix with length zero is accepted. `0.0.0.0/0` (and `::/0`) parses in both
parsers and authorizes every address, so a single line - a typo, or a list copied from somewhere - turns
`lab-only` into "anywhere" with no warning and no refusal. The policy's own promise is that the list is a
lab list; an entry that cannot describe a lab should be refused at parse time, the way a wildcard is.
Both sides are affected: the Go parser stores the prefix and `Allows` matches it, and the bridge's python
parser does the same.

**Residual risk, not a defect:** a CIDR that is wider than the operator meant (say a `/16` for a `/24` lab)
is accepted. The list is the operator's declaration of scope; the importer cannot know their intent. What
it can refuse is the one value that describes no lab at all.

## Claim 4 - "one concurrent scan by default, configurable"

**Would be falsified by:** two scans running at once with `max_concurrent` at its default of 1.

**Checked:** the migration's partial unique index allows one live row per task, and the bridge keeps an
in-memory ownership registry.

**Found - defect 2 (fixed):** nothing counts the live scans before a spawn. `spawn_scan` checks the run directory it
is about to create and nothing else, so two `scan_start` calls start two engines; and `max_concurrent` is
stored in configuration and never reaches the bridge - the registry row passes the run root, the policy, the
binary and the allowlist, and not the limit. The index is per task, so it does not help across tasks either.
FR-007 is therefore not implemented, and the task list does not name a task for it.

## Claim 5 - "a refusal starts nothing and leaves no trace to clean up"

**Would be falsified by:** a refused start that leaves a run directory, an audit row or an owned process.

**Checked:** the refusal tests snapshot the run root before and after, and a refused cancel writes nothing.

**Found:** holds.

## What this pass did not examine

The proxied policy's routing (it refuses, so there is nothing to examine yet), the runner's own handling of
the engine's exit and artifacts (T010-T014), and the UI's read paths (covered by `G-evidence.md`).

## What followed from it

Both defects were small and both were in the fence itself, so each went to its own change with tests rather
than into this document:

- **Defect 2 (concurrency)** was fixed first, because the runner is about to be built on it: the bridge
  counts the live scans from the run root - a directory whose `bridge-start.json` or `run.json` names a live
  pid, plus a directory young enough to be a start still writing - and refuses past the limit, which the
  registry row now carries. Counting the run root rather than the bridge's memory is what makes it true
  after a restart, and a first version that counted memory was rejected for exactly that reason.
- **Defect 1 (zero-length prefix)** is fixed in this change: both parsers refuse `0.0.0.0/0` and `::/0` the
  way they refuse a wildcard, naming the entry.

The validator pass in `validator-scope-fence.md` should now be run against the head that carries both fixes.
