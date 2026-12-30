# 024 T010 - the family manifest

**Change**: `agent/families/manifest.json` (new, version 1) and `agent/families/families.go`
(new) with `families_test.go`. Plus the AgntX-Hunter entry in `NOTICE`, which O-03 approved.

## What the manifest holds

Nine families, 89 classes, one owner per class:

| Family | Role | Classes |
|---|---|---|
| injection | family-injection | 14 |
| client-side | family-client-side | 14 |
| access-auth | family-access-auth | 19 |
| request-forgery | family-request-forgery | 3 |
| file-path | family-file-path | 5 |
| business-logic | family-business-logic | 5 |
| infra | family-infra | 16 |
| api | family-api | 7 |
| llm-security | family-llm-security | 6 |

The taxonomy is AgntX-Hunter's (MIT), recorded as data, not code. The source URL is in the
manifest's `source` field and the project, licence and what was taken are in `NOTICE`.

## Schema and rules

`version` must be 1. `families` must hold exactly nine entries; each entry carries `role`,
`family` and a non-empty `classes` list; `role` must equal `family-<family>`; family names and
class names must be lowercase kebab-case; no class may be listed twice inside one family. A
class two families both list is accepted only when `shared` declares it with both roles and a
non-empty reason, and a `shared` entry that names a class nobody lists, fewer than two
families, or a role that does not exist is refused. The parser refuses unknown fields, so a
typo in the manifest fails instead of being ignored.

The built-in manifest declares no shared class: the taxonomy is disjoint as it stands. The
mechanism exists because SC-001 allows a documented shared class, and a test covers it.

## Acceptance: schema validates, class sets disjoint except documented shared

```
$ go test ./agent/families/ -v
=== RUN   TestManifestLoads
=== RUN   TestManifestClassSetsAreDisjointOrDeclaredShared
=== RUN   TestManifestOwnership
=== RUN   TestParseAcceptsADeclaredSharedClass
=== RUN   TestParseRefusesBrokenManifests
--- PASS: TestParseRefusesBrokenManifests (0.00s)
ok  	github.com/abdelrhmansilem/virusai/agent/families	0.003s
```

`VIRUSAI_PG_DSN` was not set for that run. This package has no database test, so every result
above is a real pass, not a skip.

The failure paths are covered by table tests: not JSON, an unknown field, the wrong version,
eight and ten families, a role that does not match its family, a duplicate role, a family with
no classes, a class name that is not kebab-case, a class listed twice in one family, an
undeclared shared class, a shared class with no reason, a shared class naming an unknown role,
a shared class only one family lists, and a shared class nobody lists.

`go build ./...` and `go vet ./agent/families/` exit 0.

## What this PR does not do

It does not wire the manifest into candidate creation. That is T012 (refuse and record a
class-ownership mismatch) and T013 (an unowned class cannot reach specialist_validated). This PR
provides the one place those two ask, `Owns` and `FamilyFor`, so neither invents its own copy of
the class table.
