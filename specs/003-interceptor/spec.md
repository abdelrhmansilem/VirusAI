# Feature Specification: Interceptor — capture, intervene, replay, refuse

**Feature Branch**: `003-interceptor`

**Created**: 2026-11-17

**Status**: Implemented + verified — fail-closed scope gate built; 12/12 gate tests PASS and live e2e verified (no-task/empty-scope → 403, in-scope → 200 real response, out-of-scope → 403); G-scope GREEN

**Input**: "A Burp-like proxy inside the app, and a hard scope boundary at both the proxy and the AI
layer. Nothing out of scope leaves the machine."

## Why this phase exists

The workspace already puts an instrumented browser in front of the operator and the engine records
what it sees: 50 exchanges from one page load were observed in `/api/traffic`. What is missing is
control. Capture alone is a passive log. An operator needs to stop a request, change it, forward it
and replay it; and the product must refuse traffic outside the declared scope instead of merely
logging it.

**Evidence at time of writing**: `traffic.traffic.go:251` sets `SetShouldInterceptRule` only to decide
MITM versus transparent tunnel. There is no scope check in the proxy. The AI-side gate exists in
`intercept/` (`TARGET_DENIED`, per-conversation opt-in, approval requests) and `guard/`. The two
halves of the requirement are therefore uneven: the AI is gated, the proxy is not.

## User Scenarios & Testing

### User Story 1 - An out-of-scope request is refused (Priority: P1)

The operator declares allowed hosts for the current task. The browser pane, a terminal `curl` and an
AI tool call all attempt to reach a host that is not on the list. All three are refused before a
packet leaves the machine, and each refusal names the scope rule that caused it.

**Why this priority**: this is the trust boundary of the whole product. Without it, a scoped test
can silently become an unauthorised one.

**Independent Test**: with one host in scope, attempt a request to a different host from the browser
pane and from a terminal through the proxy; assert both receive a refusal, and that no exchange row
with a 2xx/3xx status is recorded for the out-of-scope host.

**Acceptance Scenarios**:

1. **Given** scope contains only `app.example.com`, **When** the proxy receives a request to
   `other.example.com`, **Then** it returns a refusal and does not dial the target.
2. **Given** the same scope, **When** the AI attempts a tool call against `other.example.com`,
   **Then** the target gate denies it before execution.
3. **Given** no scope has been declared, **When** any request reaches the proxy, **Then** it is
   refused — an empty scope means nothing is allowed, not everything.
4. **Given** a refusal, **When** the operator opens the traffic view, **Then** the attempted host,
   rule, reason and timestamp are visible.

### User Story 2 - Pause, inspect, change, forward (Priority: P1)

An operator pauses the proxy, a request arrives and waits, they edit a parameter, forward it, and see
the modified response in the browser.

**Independent Test**: intercept a GET to an in-scope endpoint, change a query parameter, forward,
and confirm the request body in the traffic history carries the changed value.

**Acceptance Scenarios**:

1. **Given** intercept is on, **When** a request arrives, **Then** it is held and appears in the queue
   with method, host, path, headers and body.
2. **Given** a held request, **When** the operator edits and forwards it, **Then** the target receives
   the edited version and the exchange records both original and sent forms.
3. **Given** a held request, **When** the operator drops it, **Then** the browser receives a clear
   error and the target sees nothing.

### User Story 3 - Replay and compare (Priority: P2)

An operator selects a recorded exchange, changes one header, replays it and compares the two
responses side by side.

**Acceptance Scenarios**:

1. **Given** a recorded exchange, **When** it is replayed unchanged, **Then** a new exchange is
   recorded and the two can be compared.
2. **Given** a replay aimed outside scope, **When** the operator sends it, **Then** the scope gate
   refuses it exactly as it would refuse a fresh request.

### Edge Cases

- A scope rule that matches a suffix (`evil-app.example.com` vs `app.example.com`) must not match by
  accident; use host boundaries, not substring matching.
- A redirect from an in-scope host to an out-of-scope host must be stopped at the redirect.
- DNS rebinding and a hostname that resolves to loopback must not bypass the host rule.
- A refusal must be recorded as a refusal, not silently discarded, so the operator sees attempts.
- The engine's own API, health endpoint and LLM host must be exempt explicitly and narrowly.

## Requirements

### Functional Requirements

- **FR-001**: The proxy MUST refuse any request whose destination is not in the active scope before
  dialling it.
- **FR-002**: An empty or absent scope MUST deny all traffic; there is no implicit allow-all.
- **FR-003**: Scope MUST support exact host, wildcard subdomain and port-qualified rules, matched on
  the parsed host rather than a raw string.
- **FR-004**: A redirect to an out-of-scope destination MUST be refused.
- **FR-005**: Every refusal MUST be recorded with the host, the matched rule, a reason and a timestamp.
- **FR-006**: The AI target gate MUST use the same scope source as the proxy so the two cannot drift.
- **FR-007**: The proxy MUST support pause, inspect, edit, forward and drop from inside the app.
- **FR-008**: A recorded exchange MUST be replayable with edits, and replays MUST pass the same gate.
- **FR-009**: The engine, its health endpoint and the configured LLM host MUST be narrowly exempt.
- **FR-010**: The proxy CA certificate MUST be exportable from the UI so the workspace browser
  trusts it without a terminal step.

### Key Entities

- **Scope rule**: kind, pattern, enabled, priority, note — shared by proxy and AI gate.
- **Held request**: id, raw request, editable parts, queue state, operator decision.
- **Exchange**: the recorded request/response pair plus the gate decision.

## Success Criteria

- **SC-001**: Zero packets leave the machine for an out-of-scope host, tested from browser, terminal
  and AI tool call.
- **SC-002**: An empty scope denies 100% of traffic.
- **SC-003**: A held request can be edited and forwarded in under one minute from interception.
- **SC-004**: Replay produces a comparable second exchange with the edited value visible.
- **SC-005**: A suffix-lookalike host is refused; a wildcard subdomain is allowed.

## Assumptions

- Scope is declared per task, reusing the existing `/api/tasks/{id}/scope` storage.
- The mitmproxy addon chain is the right interception point; a new addon can implement the gate
  without changing the recording path.
- The engine's own loopback traffic is exempt by address and port, not by a wildcard host.
