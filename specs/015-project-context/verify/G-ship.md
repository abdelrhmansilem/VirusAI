# 015 verify — G-ship

Date: 2026-11-28 @ ebf32f3.

Green:
- G-build (build + db/traffic/server targeted suites, full ./server without DSN)
- G-scope (escape matrix across all four surfaces, one refusal message)
- G-run (project scoping + guards on an isolated cluster)
- SC-002/SC-003/SC-004/SC-005 evidence captured

Open (explicit gaps, not blockers for the engine):
- SC-001's UI-side numeric diff script (needs the T-06 UI work landed; the
  server half is proven).
- `workspaceRootFor` project branches were exercised through the resolver
  tests; a packaged-desktop demo run is owned by the release gate (023).

Verdict: code-complete; QA.md records the same open items.
