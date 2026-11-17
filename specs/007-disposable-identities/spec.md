# Feature Specification: Disposable identities — register, receive, extract, prove

**Feature Branch**: `007-disposable-identities`

**Created**: 2026-11-17

**Status**: Implemented — engine COMPLETE at `6af8c52` (REST APIs in `server/identities.go`, 7 agent CoreTools, direct-egress client + host allowlist + guards; all 7 slices gated PASS per `engine-progress.md`). UI panel is Gemini's `web/` work, uncommitted

**Input**: "Let an autonomous run mint its own test identity, wait for the verification mail, and keep
the code as evidence — so a two-account IDOR or a password-reset audit stops depending on the
operator's personal inbox. Native Go, no Python, no MCP wrapper, and none of it through the
recording proxy."

## Why this phase exists

Every access-control finding worth money needs a second principal. Today the agent can only get one
by asking the operator for an email address (`ask_operator`) or by using a credential the program
handed out (`save_task_credential`, `task_credentials`). Both stall an autonomous run: the first
blocks on a human, the second only works when the target provides aliases.

The cost is concrete. A password-reset audit needs more than one address — one to request, one to
receive, one to confirm the token is bound to the requesting account. A BOLA test needs two verified
accounts on the same tenant. A registration-flow review needs a fresh address per iteration because
most targets refuse a duplicate. With one address, a run does the first case and stops.

`otpkit` (MIT, `SecFathy/otpkit`) solves the provider half in Python. Research note with citations:
`D:\skills\agency\engagements\virusai\work\otpkit-research.md`. VirusAI takes the problem, not the
code: **two provider adapters re-implemented from provider behaviour in Go**, compiled into
`virusai.exe`, with no runtime dependency on that repo or on Python at all.

**Evidence at time of writing**: the engine already has every primitive this phase needs and none of
the feature. `db/secrets.go:78` lists the sealed columns (AES-256-GCM, AAD `<table>.<column>`);
`provider.go:523` proves the precedent for a deliberate unproxied transport
(`transport.Proxy = nil // empty = direct; no fallback to the HTTP_PROXY/HTTPS_PROXY env vars`);
`intercept/target_extract.go:20` shows that a tool not named in `noTargetTools` is scope-gated by
default, so a new network-touching tool is *refused* until someone classifies it. There is no
`identities` table, no provider adapter, and no way for the agent to obtain a second address.

## User Scenarios & Testing

### User Story 1 - An autonomous run registers and verifies itself (Priority: P1)

The agent starts a task against an in-scope target, creates a disposable identity, submits the
registration form, calls `identity_wait`, receives the code, completes verification and records the
account. No human is involved and no message body enters the conversation unless the agent asks for
it.

**Why this priority**: this is the whole feature. Without it the phase is a settings page.

**Independent Test**: start a task, call `identity_create`, have a mock provider deliver one message
containing a code, call `identity_wait`, assert the returned code matches and that
`identity_messages` holds exactly one delivered row.

**Acceptance Scenarios**:

1. **Given** an active task with a declared scope, **When** the agent calls `identity_create`,
   **Then** an identity row exists with a provider, an address and a creation timestamp, and the
   address is returned to the agent.
2. **Given** a created identity and a message that arrives *after* creation, **When** the agent calls
   `identity_wait`, **Then** the call returns within its timeout with the message's extracted code.
3. **Given** a message that already arrived *before* `identity_wait` was called, **When** the agent
   calls `identity_wait`, **Then** that message is returned immediately — an undelivered message is
   never invisible.
4. **Given** a body with no match, **When** the wait reaches its timeout, **Then** it returns a
   timeout status naming the elapsed time and the number of polls, and creates no message row.
5. **Given** a completed registration, **When** the agent records the account, **Then** the identity
   is linkable to that credential and both survive a session restart.

### User Story 2 - A password-reset audit uses more than one identity in one task (Priority: P1)

The operator audits reset-token binding: identity A requests a reset, identity B receives nothing,
identity A receives the link. The evidence is the two inboxes and the link, not a screenshot.

**Why this priority**: it is the highest-yield use of the capability and it is the case that proves
identities must be plural, labelled, and independently readable.

**Independent Test**: create two identities in one task, deliver a link to the first only, assert
`identity_messages` for the second is empty and that the first's extracted link is ranked first
among the URLs in its body.

**Acceptance Scenarios**:

1. **Given** two identities on one provider, **When** both are polled, **Then** each returns only its
   own messages — no cross-inbox leakage, ever.
2. **Given** a message containing several URLs, **When** it is extracted, **Then** the confirmation
   link is ranked above unsubscribe, preferences and tracking links, and the ranking is inspectable.
3. **Given** a page of mail with two digit runs, **When** extraction runs, **Then** the code adjacent
   to verification wording outranks an order number, and the result carries a confidence.
4. **Given** an identity at its provider expiry, **When** it is polled, **Then** it reports expired
   rather than silently timing out.

### User Story 3 - The operator sees and drives identities from the workspace (Priority: P2)

The Identities panel lists the task's identities with provider, address, age, expiry and message
count; shows each inbox read-only; and lets the operator create or release an identity by hand.

**Why this priority**: P2. The agent path is the product; the panel makes it auditable and gives the
operator a fallback when the agent is stuck. UI is Gemini's; this spec fixes the contract only.

**Independent Test**: call the documented endpoints and assert the panel's data is derivable from
them alone — provider, address, state, counts, and one message list per identity.

**Acceptance Scenarios**:

1. **Given** identities exist, **When** the panel loads, **Then** each row shows provider, address,
   state, message count and expiry, and no message body.
2. **Given** a message row, **When** the operator opens it, **Then** the body is fetched by a second
   request and the raw message is downloadable for the evidence folder.
3. **Given** the operator releases an identity, **When** the panel refreshes, **Then** it shows
   released and no further polling occurs for it.

### User Story 4 - A provider fails and the run continues (Priority: P2)

One provider is down or rate-limits. The agent creates the next identity on the other provider
without changing its plan, and the panel shows which provider served which identity.

**Why this priority**: these are free, unauthenticated, undocumented endpoints. Failure is the normal
case, not the exception.

**Independent Test**: make the primary adapter return 503 for every request, create an identity, and
assert it lands on the fallback adapter and that the failure is recorded.

**Acceptance Scenarios**:

1. **Given** the primary provider refuses, **When** `identity_create` runs, **Then** the fallback is
   tried and the response names the provider actually used.
2. **Given** both providers refuse, **When** `identity_create` runs, **Then** it returns a single
   error naming both and creates no identity row.
3. **Given** a provider answers 429 with `Retry-After`, **When** polling continues, **Then** the wait
   honours the header instead of hammering.

### User Story 5 - Evidence is provenance, and the finder still does not validate (Priority: P1)

A message that carried a code is attached to a finding as supporting evidence with provider,
address, subject, timestamp and the raw headers preserved. It cannot change the finding's status.

**Why this priority**: the constitution's Principle III and the "finder never validates" rule are
product invariants; a feature that quietly becomes an evidence bypass is worse than no feature.

**Independent Test**: link a message to a `pending` finding; assert the binding exists, the status is
unchanged, and a `false_positive` finding accepts evidence without flipping state.

**Acceptance Scenarios**:

1. **Given** a delivered message, **When** it is linked to a finding, **Then** the binding records
   role, position and a note, and the raw body remains retrievable with its hash.
2. **Given** any identity or evidence call, **When** it completes, **Then** `findings.status` is
   unchanged — no identity path can confirm or close a finding.
3. **Given** an identity created under task A, **When** task B lists identities, **Then** task A's
   identity is absent.

### Edge Cases

- **No active task.** Creating an identity outside a task MUST be refused. The capability is a
  scoped-testing tool; an empty task is the same as an empty scope.
- **Mail that predates the wait.** A message delivered before the poller starts must still be
  returned — the `otpkit` snapshot bug (`wait_for_email` seeds `seen_ids` from the first fetch and
  can therefore never return mail that arrived first) is the failure this phase must not reproduce.
- **Two messages between two polls.** Both must be returned, in arrival order. Neither may be
  silently consumed by a wait that returned the other.
- **Duplicate detection.** Providers recycle ids after expiry; dedupe on
  `(identity_id, provider_msg_id)` and on the body hash, and treat a re-seen id as the same message.
- **A code split across an HTML tag.** `<b>48</b>21` must yield `4821`; extraction runs on rendered
  text, not raw HTML.
- **A code that is also a year, a price, an order id or a phone fragment.** Scoring must prefer the
  candidate adjacent to verification wording and mark low-confidence results as low-confidence.
- **Same code twice in body and HTML parts.** One candidate, not two.
- **A verification link on a different registrable domain than the sender.** Ranked lower and
  flagged, never silently trusted.
- **Provider expiry mid-poll.** Report `expired`; do not keep polling a dead inbox until timeout.
- **Provider changes its HTML/JSON shape.** A parse failure is an error naming the provider, never an
  empty inbox — "no messages" and "could not read" must not be the same answer.
- **Task deleted or stopped while a wait is in flight.** The wait returns promptly; no orphan
  goroutine, no row written to a dead task.
- **An identity created, never used.** It expires and is collectable; no unbounded table growth.
- **A username that is a payload.** The one field that crosses the unrecorded boundary must be
  charset- and length-bounded, so the provider channel cannot carry arbitrary data out.
- **Provider credentials supplied.** Present, sealed, write-only. Absent, the adapter reports
  `unavailable` and the free providers still work.

## Requirements

### Functional Requirements

- **FR-001**: The capability MUST be a Go package compiled into `virusai.exe`, with no Python, Node,
  MCP-server or other subprocess in its path.
- **FR-002**: Every provider HTTP call MUST use a purpose-built client whose transport sets
  `Proxy: nil` explicitly, so it neither reads `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY` nor reaches the
  recording proxy on 8791, and no provider exchange may appear in `/api/traffic`.
- **FR-003**: The provider client MUST be able to dial only a compiled-in allowlist of provider hosts.
  No configuration value, tool parameter, environment variable or database row may introduce a new
  host into it.
- **FR-004**: Creating an identity MUST require an active task, and every identity MUST be owned by
  that task; there is no taskless identity.
- **FR-005**: The provider adapter MUST be an interface with at least two implementations
  (session-bound and public-mailbox) and a documented fallback order.
- **FR-006**: Message delivery MUST be tracked in the database with a per-message delivered marker, so
  a message that arrived before a wait, or between two polls, is still returned exactly once.
- **FR-007**: OTP extraction MUST score candidates by context rather than return the first 4–8 digit
  run, MUST dedupe across body and HTML part, and MUST report a confidence.
- **FR-008**: Link ranking MUST prefer same-sender-domain, keyword-bearing, token-carrying URLs and
  MUST demote unsubscribe, preferences and tracking URLs; the ranked list MUST be inspectable.
- **FR-009**: Polling MUST be bounded by a caller timeout **and** a hard maximum, and MUST use a token
  bucket with jitter and honour `Retry-After` on 429/503. It MUST NOT retry a state-changing request.
- **FR-010**: A canceled task MUST cancel its in-flight waits.
- **FR-011**: Received messages, extracted codes and ranked links MUST be storable as evidence linked
  to a task and optionally to a finding, recording provider, address, timestamp, subject, body hash
  and raw headers.
- **FR-012**: No identity, message or evidence endpoint or tool may write `findings.status`. Evidence
  is supporting material; validation remains a separate act by a separate agent.
- **FR-013**: Provider API keys, where the operator supplies them, MUST be stored through the
  existing at-rest secret machinery (`db/secrets.go`), MUST be write-only through the API, and MUST
  never appear in a log, an API response, a tool result, an error message or a spec.
- **FR-014**: The agent surface MUST expose create, wait, list, read-one-message, link-evidence and
  release as tools, so an autonomous run needs no human step.
- **FR-015**: The tool names MUST be classified in the target gate's no-target set only because
  FR-003 makes them incapable of reaching an arbitrary host; the one free-text field that reaches a
  provider MUST be validated against a strict pattern.
- **FR-016**: The UI contract MUST be a documented REST surface — the panel is derivable from the API
  alone, with message bodies fetched per-message rather than in list responses.
- **FR-017**: Every provider failure MUST distinguish "no messages", "provider refused", "rate
  limited", "expired" and "unparseable response". A parse failure MUST NOT be reported as an empty
  inbox.
- **FR-018**: The implementation MUST be independent of `SecFathy/otpkit` — no copied source, no
  vendored file, no runtime call — and MUST keep working if that repository is deleted. `otpkit`'s
  MIT licence and the reason our code is clean-room MUST be recorded in this phase's documents.

### Key Entities

- **Identity** — provider, address, label, purpose, state (`active`/`expired`/`released`), created,
  expires, owning task; provider session material sealed at rest.
- **Identity message** — owning identity, provider message id, arrival time, sender, subject,
  extracted code, ranked links, confidence, body hash, raw file reference, delivered marker.
- **Identity provider** — provider name, enabled, availability, key-set state (never the key).
- **Identity evidence binding** — finding, message, role (`registration`/`code`/`reset_link`/
  `supporting`), position, note.

## Success Criteria

- **SC-001**: A mock provider drives create → deliver → wait → extract end to end with zero real
  provider calls, and the run records the code as evidence on a finding.
- **SC-002**: A test that points `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY` at a listener and runs the
  provider client produces **zero** connections on that listener.
- **SC-003**: No provider exchange appears in `/api/traffic` after a full identity lifecycle.
- **SC-004**: `identity_create` with no active task is refused 100% of the time.
- **SC-005**: Extraction returns the verification code as first candidate on a corpus of at least 20
  realistic bodies that include order numbers, years, prices and phone numbers.
- **SC-006**: A message delivered before the wait begins is returned by that wait, on every run.
- **SC-007**: Two messages arriving within one poll interval are both returned, in order, exactly
  once each.
- **SC-008**: An identity is created and its code returned in under 120 s on the mock provider, and
  the second identity in the same task does not disturb the first.
- **SC-009**: No API response, log line or tool result contains a provider key; a stored key reads
  back as `enc:v1:` in the row.
- **SC-010**: Deleting `SecFathy/otpkit` changes nothing — there is no reference to it in code, build
  or runtime.

## Assumptions

- Guerrilla Mail and Maildrop remain reachable and unauthenticated. Both were verified live on
  2026-11-17; either may die without notice, which is why the adapter interface and the honest
  `unavailable` state exist.
- Maildrop is a **public** mailbox and Guerrilla Mail is session-bound but provider-readable. The UI
  states this per provider; the product does not claim privacy either provider does not implement.
- Email covers the driving use cases (registration, email verification, reset-token binding). Phone
  verification is deferred: free SMS numbers are public and already registered elsewhere, and paid
  providers are a separate cost model.
- Polling is cheap enough to do in-process for one task; no background daemon, no queue, no scheduler
  table.
- The operator holds authorisation for the target under test and is responsible for the provider's
  own terms. The product surfaces that boundary; it does not enforce it on the operator's behalf.
- `db/migrations/0005_projects_memory.sql` is owned by phase 004A, so this phase's migration is
  `0006`.
