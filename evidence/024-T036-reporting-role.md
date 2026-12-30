# 024 T036 - the reporting role runs after approved

FR-013: "Reporting runs strictly after approved; reporting role drafts from
stored facts only." Two halves, and the first one needed code: nothing stopped
the reporting role from writing a report onto a finding the operator had not
approved yet.

## The gap

`update_finding_report` asked for a citation and for a validated state, and both
of those are satisfied the moment a validator records a tier. `validated` is not
`approved`. A validated finding is one a specialist believes is real; an approved
one is one the operator has decided to stand behind. A report written in between
is a document nobody asked for, and the reporting role is exactly the role that
must not be able to produce one on its own authority.

So the guard sits on the caller's role, not on the tool. The same tool is how a
finder and a validator keep their own notes on the way up, and taking it away
from them to constrain the reporter would be the wrong trade. The check runs
after the citation check and immediately before
`SetFindingReportVersionByNodeID`, so nothing about the report is written when it
refuses.

## The rule

`reportingOnlyRole(ctx, pg, role)` is true when a role carries
`report` and does not carry `validate`. The capabilities come from the same
`family_roles` row the tool manifest reads, so a role that gains `validate`
stops being reporting-only without a code change. Today that is `reporter`,
and also `manager` and `unassigned`, which carry `report` without `validate`;
they are covered by the same rule on purpose, since the reasoning does not
depend on the role's name.

| Caller | Finding state | Outcome |
|---|---|---|
| `reporter` | validated, no tier | refused: `report refused: the reporting role runs after the operator approves the finding, and 7 is "no tier" (FR-013)` |
| `reporter` | `approved` | written |
| `validator`, `qa`, `general` (carry `validate`) | `validated` | written, unchanged from before |
| `recon`, `webapp`, ... (no `report`) | any | unchanged; they never reached this tool |

The refusal names the state the finding is actually in, because "not approved"
does not tell a reporter whether the finding is one tier away or has no tier at
all. A finding with no tier reads as `"no tier"` rather than an empty string.

## The other half: stored facts only

The `reporter` seed role carries `fs-read` and `ide` and no network family, so
its manifest gives it no tool that reaches a target or fetches anything new. That
half was already true in the seed catalog; this PR adds no tool to the role, and
the test below exercises the report tool through a reporter-role run, which is
also the path that proves the manifest and the guard agree.

## Tests

`server/reporting_role_test.go`:

| Test | What it pins |
|---|---|
| `TestReporterCannotReportBeforeApproval` | a reporter run on a validated finding with no tier is refused by name, and no report is saved |
| `TestReporterReportsAfterApproval` | the same reporter writes once the finding is `approved` |
| `TestNonReportingRolesStillWriteReports` | a `validator` run on a validated finding still writes, so the guard did not become a general block |

`server/report_guard_test.go` switches the task role to `qa` before its cited
report step, so it keeps testing the citation rule rather than the new role rule:
that finding is validated, and a reporter would now be refused there for the
wrong reason.

## Run

`go test ./db ./server` with `VIRUSAI_PG_DSN` and `VIRUSAI_PG_HOME` set against a
fresh database, on top of `main` at `ca1ff90`:

```
ok  github.com/abdelrhmansilem/virusai/db      37.350s
ok  github.com/abdelrhmansilem/virusai/server  63.069s
```

Nothing skipped. `go build ./...` and `gofmt -l .` clean.
