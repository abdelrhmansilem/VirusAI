# 024 T014 - the family roster view

**Change**: `GET /api/families` (`server/families_api.go`, registered in `server/router.go`),
the page `web/src/app/(main)/function/families/page.tsx`, its API module
`web/src/lib/api/families.ts`, the types in `web/src/lib/types.ts`, a sidebar entry, and a mock
stub so the page can be exercised with no backend.

## What it shows

Nine families, each with its class count and, on demand, its class list. Header counts read from
the response: 9 families, 89 classes, manifest v1. A shared class, if the manifest ever declares
one, is marked in the class list and listed separately with its reason. The taxonomy source line
comes from the manifest, so the page says where the classification came from.

The page reads; it cannot edit. The manifest is embedded in the binary and versioned, and the
roster reports what the ownership gate enforces, so the view cannot show a family the gate would
not recognise.

## Acceptance: lists 9 families with class counts

Backend, against the real manifest:

```
$ go test ./server -run TestFamilies -v
--- PASS: TestFamiliesRoster (0.00s)
--- PASS: TestFamiliesRouteIsMounted (0.00s)
```

`TestFamiliesRoster` asserts 9 families, each `role` equal to `family-<family>`, each
`class_count` equal to the length of its class list, the family counts summing to `total_classes`
(89), a non-empty `source`, and `shared` serialising as `[]` rather than `null`.
`TestFamiliesRouteIsMounted` calls `/api/families` through the real router.

Frontend, with `web/node_modules` installed from the lockfile:

| Command | Exit | Result |
|---|---|---|
| `npx tsc --noEmit` | 0 | no type errors |
| `npx biome check` (changed files) | 0 | no errors |
| `npm run check` (whole project) | 0 | no errors, warnings only, as on `main` |
| `npm run build` | 0 | route `/function/families` prerendered |

`VIRUSAI_PG_HOME` and `VIRUSAI_PG_DSN` were not set for the Go run above; these two tests use
`httptest` and no database, so they are real passes rather than skips.

## The screenshot, and what it is

`families-roster.png` was taken with `NEXT_PUBLIC_MOCK=1 npx next dev`, so the roster on screen is
the mock stub in `web/src/lib/mock/handler.ts`, not the engine. It is evidence that the page
renders nine families with their counts and expands a class list, and nothing more: the data path
is the Go endpoint, which is covered by the two tests above. With no backend the page shows the
error card instead of an empty roster.

Two things the screenshot caught that the tests could not: CSS `capitalize` turned `llm-security`
into "Llm Security" and `api` into "Api", so the page now maps family names to display labels;
and a page with no sidebar entry is a page nobody finds, so "Agent Families" is in the Functions
group next to Agent Graph.
