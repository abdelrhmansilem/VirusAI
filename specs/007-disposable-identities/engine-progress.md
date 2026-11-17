# Engine progress ledger - Phase 007 (COMPLETE)

Branch: virusai. Other agents work in web/, server/auth.go, server/server.go, COORDINATION.md untouched.

Rulings:
- R1: 7 secret columns (tasks.md + plan.md code block), not 5 (stale Files table).
- R2: Provider interface = plan.md shape (Available/Create/List/Fetch/Release, Session/Public); tasks.md names added as aliases (PrivacyPrivate, ErrProviderDown, ErrIdentityExpired). List takes *Account so the seq cursor can be persisted.
- R3: active-task predicate = running (or empty derived state); schema has no active status.
- R4: go fmt ./db reformatted 127 files under Go 1.27; reverted all. Use gofmt -w on touched files only.
- R5: nearest-keyword-wins scoring replaces flat +/-80 radius: a verification keyword 80 chars away was boosting years/prices. Negative keywords apply only when closer than a positive one.
- R6: identity_providers is keyed by name, not id -> secretColumn.idCol() returns name for colIdentityKey. Needed for InitSecrets backfill.
- R7: tryClaim peeks before claiming for match=code|link so a non-matching message is not consumed.
- R8: two identical bodies in one poll share a body_sha256 and the second is auto-delivered by design; mock producers must vary bodies to test two-message delivery.

Slices DONE:
- 1 T001-T003: migration 0006, 7 secrets columns, db/identities.go+test. Gate go test ./db -run TestIdentities PASS.
- 2 T004-T005: provider.go, client.go + TestDirectTransport (proxy env, dial guard, redirects). Direct transport Proxy:nil.
- 3 T006-T008: guerrilla.go, maildrop.go, html.go + TestProviders (mock httptest, RenderText, taxonomy).
- 4 T009: extract.go + TestExtraction (order vs code, year/price, dedupe, split tags, no candidates, link ranking).
- 5 T010: poller.go + TestPoller (clamp, arrived-before-wait, two messages, timeout, cancel, provider error).
- 6 T011: server/identities.go + routes + TestIdentitiesAPI (mint/list/messages/detail/wait/bind/release/providers; finding status untouched).
- 7 T012-T013: agent/tools_identity.go (7 tools), WorkerTools registration, noTargetTools registration, TestIdentityTools; go build -tags embedui ./cmd/virusai PASS; go build ./... PASS.

Three invariants preserved:
- Direct transport: Proxy:nil and environment proxies ignored (TestDirectTransport/IgnoresProxyEnv).
- Host allowlist: compiled-in map, DialContext guard, redirect guard (TestDirectTransport/*).
- Scope gate: all 7 identity_* tools listed in intercept noTargetTools; no tool parameter is dialled.

Final regression: all four package gates PASS (db, identities, server, agent).