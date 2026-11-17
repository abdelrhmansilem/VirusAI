# Technical plan — phase 007: disposable identities

**Feature Branch**: `007-disposable-identities` | **Status**: Not started
**Owner**: chief (engine) | UI for this surface: Gemini, later | Migration: `0006`

Read with `spec.md`. Every claim about existing code below was read on disk, not remembered.

## Scope of this slice

Build the engine half of spec 007:

1. `identities` — a disposable mailbox owned by a task, with provider, address, state and expiry.
2. `identity_messages` — messages fetched from a provider, with extraction results and a **delivered
   cursor** that makes a wait idempotent and order-safe.
3. `identity_evidence_bindings` — the evidence link from a message to a finding.
4. Two provider adapters behind one interface, and a poller bounded by timeout and attempt count.
5. Seven agent tools and a REST surface the Identities panel is derivable from.

`otpkit` is MIT and is **not** used: no code, no vendored file, no subprocess, no attribution. The
providers and their request shapes are theirs; the implementation, heuristics and schema are ours.
Research note: `D:\skills\agency\engagements\virusai\work\otpkit-research.md`.

## The three boundaries this phase has to keep

| Boundary | Rule | How it is proven |
|---|---|---|
| **Egress** | Provider traffic never touches 8791 and never appears in `/api/traffic` | The client is built here with `Proxy: nil`; a test points `HTTP_PROXY`/`ALL_PROXY` at a listener and asserts zero connections |
| **Host** | The client can dial only `api.guerrillamail.com` and `api.maildrop.cc` | URLs come from constants; a `DialContext` guard re-checks the host; a redirect off-allowlist is refused |
| **Scope** | No identity exists outside a task, and no provider field can carry an arbitrary URL | `task_id NOT NULL`; the only free-text field that reaches a provider is `username`, validated `^[a-z0-9][a-z0-9._-]{2,23}$` |

The third row is what lets FR-015 add the tools to `noTargetTools` **honestly**. `intercept/target_extract.go:20`
scans every tool not named there, so an unlisted tool that carries a URL in its input is gated — which
would make `identity_*` unusable and, worse, would let a future maintainer add a `provider_url`
parameter and quietly turn an unrecorded channel into an exfiltration path. The invariant is: **no
parameter of these tools is ever dialled.**

## Package layout

```
identities/
  provider.go   Provider interface, Privacy, Get(name), host allowlist, error taxonomy
  client.go     directTransport(): *http.Client with Proxy:nil, dial guard, same-host redirects only
  guerrilla.go  session-bound adapter (api.guerrillamail.com)
  maildrop.go   public-mailbox adapter (api.maildrop.cc)
  html.go       rendered-text extraction over golang.org/x/net/html (already a direct dep)
  extract.go    OTP candidate scoring + link ranking
  poller.go     bounded wait loop over egress.Governor, delivered-cursor claim
db/
  identities.go        IdentityStore: identities, messages, providers, bindings
  migrations/0006_identities.sql
server/
  identities.go        REST handlers (contract below)
agent/
  tools_identity.go    seven CoreTools
```

No new third-party dependency. `golang.org/x/net/html` is already required (`go.mod`, `golang.org/x/net
v0.62.0`); everything else is stdlib. If `x/net/html` were absent, the alternative is a hand-rolled
tag stripper — worse, and unnecessary.

## Data model (migration `db/migrations/0006_identities.sql`)

`0005_projects_memory.sql` exists on disk and belongs to 004A, so this phase takes **0006**. It does
**not** reference `projects`: an identity belongs to a task, and coupling to 004A's unfinished schema
would block this slice for no product gain.

```sql
CREATE TABLE IF NOT EXISTS identities (
    id            BIGSERIAL PRIMARY KEY,
    task_id       BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    provider      TEXT NOT NULL,
    address       TEXT NOT NULL,
    label         TEXT NOT NULL DEFAULT '',
    purpose       TEXT NOT NULL DEFAULT '',
    -- Provider-side session material (Guerrilla's sid_token). Sealed at rest by
    -- db/secrets.go; never returned by an API or a tool.
    session_ref   TEXT NOT NULL DEFAULT '',
    state         TEXT NOT NULL DEFAULT 'active'
                  CHECK (state IN ('active','expired','released')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ,
    UNIQUE (task_id, address)
);
CREATE INDEX IF NOT EXISTS idx_identities_task ON identities(task_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_identities_sweep ON identities(state, expires_at)
    WHERE state = 'active';

CREATE TABLE IF NOT EXISTS identity_messages (
    id               BIGSERIAL PRIMARY KEY,
    identity_id      BIGINT NOT NULL REFERENCES identities(id) ON DELETE CASCADE,
    provider_msg_id  TEXT NOT NULL,
    received_at      TIMESTAMPTZ NOT NULL,
    fetched_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    from_addr        TEXT NOT NULL DEFAULT '',
    subject          TEXT NOT NULL DEFAULT '',
    -- Sealed: the body carries reset links and codes, the same class as
    -- task_credentials.password. Only provider_msg_id and metadata stay clear so
    -- dedupe and ordering remain SQL-visible.
    body_text        TEXT NOT NULL DEFAULT '',
    body_html        TEXT NOT NULL DEFAULT '',
    otp              TEXT NOT NULL DEFAULT '',
    link             TEXT NOT NULL DEFAULT '',
    otp_confidence   TEXT NOT NULL DEFAULT 'none'
                     CHECK (otp_confidence IN ('none','low','medium','high')),
    score_json       JSONB NOT NULL DEFAULT '{}'::jsonb,  -- ranked candidates + reasons
    body_sha256      TEXT NOT NULL DEFAULT '',
    body_bytes       BIGINT NOT NULL DEFAULT 0,
    raw_head         TEXT NOT NULL DEFAULT '',
    -- The delivered cursor: NULL means "no wait has consumed this yet".
    delivered_at     TIMESTAMPTZ,
    delivered_to     TEXT NOT NULL DEFAULT '',
    UNIQUE (identity_id, provider_msg_id)
);
CREATE INDEX IF NOT EXISTS idx_identity_messages_pending
    ON identity_messages(identity_id, received_at, id) WHERE delivered_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_identity_messages_sha ON identity_messages(identity_id, body_sha256);

CREATE TABLE IF NOT EXISTS identity_providers (
    name       TEXT PRIMARY KEY,
    enabled    BOOLEAN NOT NULL DEFAULT true,
    -- Sealed. Write-only through the API; the row reads back as key_set only.
    api_key    TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS identity_evidence_bindings (
    id         BIGSERIAL PRIMARY KEY,
    finding_id BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    message_id BIGINT NOT NULL REFERENCES identity_messages(id) ON DELETE CASCADE,
    role       TEXT NOT NULL DEFAULT 'supporting'
               CHECK (role IN ('registration','code','reset_link','supporting')),
    note       TEXT NOT NULL DEFAULT '',
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (finding_id, message_id)
);
CREATE INDEX IF NOT EXISTS idx_identity_bindings_order
    ON identity_evidence_bindings(finding_id, position, id);

DROP TRIGGER IF EXISTS trg_identity_providers_upd ON identity_providers;
CREATE TRIGGER trg_identity_providers_upd BEFORE UPDATE ON identity_providers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

`db/secrets.go` additions (mechanical, seven columns):

```go
colIdentitySession = secretColumn{"identities", "session_ref", false, ""}
colIdentityKey     = secretColumn{"identity_providers", "api_key", false, ""}
    colIdentitySubject = secretColumn{"identity_messages", "subject", false, ""}
    colIdentityText    = secretColumn{"identity_messages", "body_text", false, ""}
colIdentityHTML    = secretColumn{"identity_messages", "body_html", false, ""}
colIdentityOTP     = secretColumn{"identity_messages", "otp", false, ""}
    colIdentityRawHead = secretColumn{"identity_messages", "raw_head", false, ""}
```

Each is appended to `secretColumns` so `InitSecrets` verifies and re-seals them on the same path as
`task_credentials.password`. Consequence to accept knowingly: those columns are not SQL-searchable;
dedupe uses `provider_msg_id` and `body_sha256`, which stay clear.

## Provider adapter interface

```go
type Privacy int // Session, Public

type Account struct {
    Address   string
    Session   string    // sealed at rest; adapter-owned meaning. For Guerrilla this
                      // is a JSON blob {sid_token, seq}; Cursor is decoded from it
                      // and re-encoded on every List.
    Cursor    string    // provider-side cursor (Guerrilla seq); empty on first poll
    Created   time.Time
    ExpiresAt time.Time // zero = no provider-side expiry
}

type MessageRef struct { ID string; ReceivedAt time.Time }

type Message struct {
    ProviderID  string
    ReceivedAt  time.Time
    From        string
    Subject     string
    Text        string // plain part if the provider has one
    HTML        string
    RawHeaders  string
}

type Provider interface {
    Name() string
    Privacy() Privacy
    // Available reports whether the adapter can be used now; false with a
    // reason when a required key is missing. Never returns the key.
    Available(ctx context.Context, key string) (bool, string)
    Create(ctx context.Context, username string, key string) (Account, error)
    List(ctx context.Context, acct Account, key string) ([]MessageRef, error)
    Fetch(ctx context.Context, acct Account, ref MessageRef, key string) (Message, error)
    Release(ctx context.Context, acct Account, key string) error
}
```

Two implementations:

**`guerrilla`** — `api.guerrillamail.com/ajax.php`. `Create` calls `f=get_email_address&lang=en` (and
`f=set_email_user` when a username is given), keeps `sid_token` as `Session`, sets
`ExpiresAt = Created+1h`. `List` calls `f=check_email&seq=<cursor>` with the `SUBSCR` cookie; the
adapter keeps its `seq` cursor inside `Account.Cursor` (persisted sealed in `session_ref` as `{sid_token, seq}`) so it fetches **only new ids** — the
improvement over the N+1-per-poll shape in the reference implementation. `Fetch` calls
`f=fetch_email&email_id=`. Privacy: `Session`.

**`maildrop`** — `api.maildrop.cc/graphql`. `Create` needs no call: the address is
`<username>@maildrop.cc` and the mailbox is created on first delivery. Because that means creation
cannot fail and cannot detect a provider that stopped accepting local parts, `Create` performs one
`inbox` query to prove reachability and records the result (spec edge case: a parse failure must not
look like an empty inbox). The GraphQL document is built with **field validation, not string
concatenation**: `username` is matched against the same strict pattern and rejected before the query
exists. Privacy: `Public`, stated in every response that names the provider.

Fallback order: `guerrilla` then `maildrop`, overridable per call by `provider`. A failed `Create`
records the reason and tries the next; both failing is one error naming both (FR-017).

## Direct egress — where the client lives and how it is proven

```go
// identities/client.go
func newEndpointClient(allow func(host string) error) *http.Client {
    tr := &http.Transport{
        // Explicit nil, deliberately: the recording proxy is 8791 and the agent
        // platform exports HTTP_PROXY/HTTPS_PROXY/ALL_PROXY into subprocesses.
        // Precedents in this repo: intercept.PinnedDialer (intercept/target_dial.go:38), used at
        Proxy: nil,
        DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
            host, _, err := net.SplitHostPort(addr)
            if err != nil { return nil, err }
            if err := allow(host); err != nil { return nil, err }
            var d net.Dialer
            return d.DialContext(ctx, network, addr)
        },
        ForceAttemptHTTP2:     true,
        MaxIdleConnsPerHost:   2,
        IdleConnTimeout:       30 * time.Second,
        TLSHandshakeTimeout:   10 * time.Second,
        ResponseHeaderTimeout: 15 * time.Second,
    }
    return &http.Client{
        Transport: tr,
        Timeout:   30 * time.Second,
        CheckRedirect: func(req *http.Request, via []*http.Request) error {
            if len(via) >= 3 { return errors.New("identities: too many redirects") }
            return allow(req.URL.Hostname()) // a redirect off-allowlist is refused
        },
    }
}
```

`allow` is the package's compiled-in map. There is no constructor argument, configuration key,
environment variable or DB row that widens it. Tests inject a base URL by constructing the adapter
with an explicit `base string` field (`newGuerrilla(base)`), which is why production wiring passes
constants and tests pass `srv.URL` — no test-only back door exists in the shipped config surface.

Governance is reused, not reinvented:

```go
g := egress.New(egress.Profile{Name: "identities", RPS: 0.5, Burst: 2, MaxPerHost: 1,
    MaxGlobal: 2, Jitter: 0.3, MaxRetries: 3, BaseDelay: 3 * time.Second, MaxDelay: 30 * time.Second})
hc.Transport = g.Transport("identities", hc.Transport)
```

That buys the token bucket, jitter and `Retry-After` handling in `egress.transport.send`. Note the
limitation it comes with: that retry path only covers bodiless GET/HEAD/OPTIONS, so Maildrop's POST
is never retried by it. The poller therefore classifies `ErrRateLimited`/`ErrProviderRefused` and
applies its own bounded retry (3 attempts, `Retry-After` or 3s·2ⁿ capped at 30s) around any adapter
call. A state-changing call — `Create`, `Release` — is never retried.

Because the governor is a **separate instance** (`egress.New`, not `egress.Current()`), provider
traffic adds nothing to the target noise counters and does not inherit `VIRUSAI_NOISE_PROFILE`.

### Proof, not assertion

`identities/client_test.go`:

1. Start a `net.Listen("tcp", "127.0.0.1:0")` sink that counts accepted connections.
2. `t.Setenv("HTTP_PROXY", sink)`, `HTTPS_PROXY`, `ALL_PROXY`, lowercase variants.
3. Point the adapter at an `httptest` server; run create + list + fetch.
4. Assert sink count is `0` and the request arrived at the test server.

A second test asserts `dial` for `evil.example` returns the allowlist error, and a third that a
redirect from the test server to `evil.example` fails. SC-002 and SC-003 are these tests plus a
runtime check on `/api/traffic` during the G2 run.

## Polling design

```go
type WaitOptions struct {
    Timeout  time.Duration // default 90s
    Interval time.Duration // default 5s
    Want     string        // "any" | "code" | "link"
}
```

- **Clamp first**: `Timeout` to `[10s, 180s]`, `Interval` to `[4s, 30s]`. 180s is the hard ceiling;
  a caller cannot wait forever and there is no "0 = unlimited".
- **Attempt cap**: 45 polls regardless of arithmetic, so a clock change cannot extend a wait.
- **Order of work per iteration**: `ClaimUndelivered` → if a row is claimed, return it; else
  `List` → `Fetch` for ids not already stored → insert → claim → return. This is the structural fix
  for the reference implementation's bug: a message that arrived *before* the wait is an undelivered
  row and is returned on the first claim, and two messages that arrived between polls are two
  undelivered rows, returned in `received_at, id` order.
- **Claim is atomic** (`UPDATE … WHERE delivered_at IS NULL … RETURNING`), so the UI poller and an
  agent wait can run concurrently without either stealing the other's message. `delivered_to`
  records which.
- **Stop conditions**: a claimed message; timeout; `ctx` cancelled (task stopped/deleted); identity
  not `active`; provider reports expiry; attempt cap. Every exit returns the elapsed time and poll
  count.
- **Errors are typed**, never flattened to a string: `ErrNoMessages`, `ErrProviderRefused`,
  `ErrRateLimited`, `ErrExpired`, `ErrUnparseable`. `ErrUnparseable` names the provider and never
  becomes `ErrNoMessages` (FR-017).
- **Dedupe**: `(identity_id, provider_msg_id)` unique; a second insert with a new id but the same
  `body_sha256` marks the row `delivered_at = now()` at insert time so it is stored for provenance
  but does not re-enter a wait.

No goroutine outlives its context: the loop only spawns nothing; `List`/`Fetch` take `ctx`.

## Extraction design

### HTML

`html.go` walks `golang.org/x/net/html`, collects text nodes, and inserts a single space **only**
between block-level siblings (`p`, `div`, `li`, `tr`, `br`, headings). Inline siblings concatenate
with no separator, so `<b>48</b>21` renders `4821` and `<td>Order</td><td>1234</td>` does not become
`Order1234`. `script`/`style`/`head` are skipped. Text is NFKC-normalised and `\u00a0` folded to space.

### OTP candidates

```
normalise:  join `\d{3}[- ]\d{3}`  →  `\d{6}`   (kill the separator before matching)
match:      (?:^|[^0-9])([0-9]{4,8})(?:[^0-9]|$)   over the rendered text, byte offsets kept
```

Both the text part and the rendered HTML part are matched; the union is deduped by value with the
**highest** single score kept, which is the fix for the reference implementation returning a code
twice when it appears in both parts.

Scores (sum, clamped 0..100), each feature carrying its reason string for the `score_json` audit:

| Feature | Δ |
|---|---|
| verification keyword within ±80 chars (`code`, `otp`, `passcode`, `verification`, `verify`, `one-time`, `pin`, `token`, `security code`) | +40 |
| only 4–8 digit run in its line | +25 |
| line contains `your` and a keyword | +15 |
| the same value appears ≥2 times in the document | +10 |
| value is 1900–2035 **and** near a month name or `dd/mm` shape | −35 |
| within 40 chars of `order`, `invoice`, `tracking`, `reference`, `ticket`, `#` | −30 |
| inside a URL span | −25 |
| currency symbol before, or `%`/`usd`/`eur`/`kg` after | −40 |
| phone-shaped context (`+`, `(`, `)`, `-` groups) or 10–11 digits | −20 |

`score_json` holds `[{value_sha8, score, reasons[]}]` ordered by score - **no plaintext candidate value**, so the seal on `otp` is not defeated by the audit trail. A human can still see why without reading the code.
`[{value, score, reasons[]}]` ordered by score, so a human can see why — and so the "order number
outranks the code" failure is a test, not an opinion (`SC-005`).

### Link ranking

Candidates: `https?://[^\s"'<>)\]},]+` on rendered text and on the raw HTML, trailing `.,;:` trimmed,
deduped.

| Feature | Δ |
|---|---|
| path/query matches `verify|confirm|activate|validate|reset|token|code|magic|auth|login|signup|register|callback` | +50 |
| query param named `token|code|key|t|id|hash|sig|nonce` | +30 |
| host is the sender's registrable domain or a subdomain of it | +25 |
| query value ≥ 16 chars and base64/hex-ish | +15 |
| path matches `unsubscribe|preferences|opt-?out|manage|privacy|terms|help|account` | −60 |
| host is a known ESP click tracker (`*.sendgrid.net`, `*.mailchimp.com`, `mandrillapp.com`, `*.list-manage.com`, `*.sparkpostmail.com`) | −40 |
| only `utm_*` query parameters | −20 |

Top 3 are stored in `score_json.links` with reasons; `link` holds the top-ranked URL. Registrable
domain is computed with a small suffix list (the repo already carries `publicsuffix-go` indirectly
through `projectdiscovery`; the adapter uses a two-label heuristic rather than adding a direct
dependency, which is enough to catch `mail.example.com.evil.tld`).

## Agent tools

Defined in `agent/tools_identity.go`, added to `ToolSet.WorkerTools()` at `agent/tools_insert.go:665`; per-agent bindings live in `agent/toolcatalog.go:50-51`, and backfill hooks in `agent/orchestration.go:932-1020` pick them up for existing DBs. All are
them up and the UI can bind/unbind them per agent (`toolcatalog.go` already drives that). All are
`writeTool`/`readTool` per the existing helpers, and all guard a nil store like `tools_creds.go`.

| Tool | Input schema | Output | Limits |
|---|---|---|---|
| `identity_create` | `{provider?: string, label?: string, purpose?: string}` | `{identity_id, address, provider, privacy, expires_at}` | requires an active task; `provider` ∈ registry; ≤5 creates per task per 10 min |
| `identity_list` | `{}` | `{identities:[{id,address,provider,state,message_count,created_at,expires_at}]}` | current task only |
| `identity_wait` | `{identity_id: int, timeout_seconds?: int, match?: "any"\|"code"\|"link"}` | `{status:"received", waited_seconds, polls, message:{id,from,subject,otp,otp_confidence,link}}` or `{status:"timeout"\|"expired"\|"provider_error", waited_seconds, polls, reason}` | timeout clamped 10–180s; interval fixed at 5s for the tool; one wait per identity at a time (second returns `busy`) |
| `identity_messages` | `{identity_id: int}` | `{messages:[{id,from,subject,received_at,otp_present,link_present}]}` | metadata only, no bodies |
| `identity_read` | `{message_id: int}` | `{from,subject,received_at,otp,otp_confidence,links:[…],body_text}` | body truncated to 32 KB in the result; full body via `/api/identity-messages/{id}/raw` |
| `identity_release` | `{identity_id: int}` | `{released: true, provider_state}` | best-effort provider call; local state is authoritative |
| `identity_link_evidence` | `{finding_id: int, message_id: int, role?: string, note?: string}` | `{binding_id, role, position}` | never writes `findings.status` |

`identity_read` is deliberately separate from `identity_wait` for the same reason
`list_task_credentials` and `save_task_credential` are separate: a body full of marketing HTML must
not enter the context unless the agent asked for it.

Safety limits, all enforced server-side rather than in the schema description: 5 creates per task per
10 minutes; 180-second wait ceiling; 45-poll cap; 32 KB body cap; `username` pattern
`^[a-z0-9][a-z0-9._-]{2,23}$`; no parameter is ever used as a URL.

## API contract (the Identities panel builds against this)

All under the existing `requireAuth` wrapper, registered in `server/server.go` next to the task
group. JSON helpers `writeJSON`/`writeErr`; ids via `r.PathValue("id")` + `strconv.ParseInt`.

Identity JSON:

```json
{"id":7,"task_id":42,"provider":"guerrilla","address":"tmp8f3a1c@guerrillamailblock.com",
 "label":"victim-b","purpose":"reset binding","privacy":"session","state":"active",
 "created_at":"...","expires_at":"...","message_count":2,"undelivered":1}
```

Message JSON (metadata): `{"id":11,"identity_id":7,"from":"noreply@target","subject":"Verify",
"received_at":"...","otp_present":true,"otp_confidence":"high","link_present":true,"delivered_at":"..."}`

| Method | Path | Body / query | Result |
|---|---|---|---|
| GET | `/api/tasks/{id}/identities` | - | `{"identities":[...]}` newest first |
| POST | `/api/tasks/{id}/identities` | `{"provider?","label?","purpose?","username?"}` | `{"identity":{...}}`; 409 `{"error":"no active task"}` when the task is not running |
| GET | `/api/identities/{id}` | - | `{"identity":{...}}`, 404 |
| DELETE | `/api/identities/{id}` | - | `{"released":true}` (local `released`, provider best-effort) |
| POST | `/api/identities/{id}/check` | - | one non-blocking fetch: `{"new":N,"messages":[...],"provider_state":"ok"}` |
| GET | `/api/identities/{id}/messages` | `?undelivered=1` | `{"messages":[...]}` metadata only |
| GET | `/api/identity-messages/{id}` | - | `{"message":{...,"links":[...]}}` body included, sealed column opened |
| GET | `/api/identity-messages/{id}/raw` | - | `text/plain` attachment, the raw `.eml` |
| POST | `/api/findings/{id}/identity-evidence` | `{"message_id","role?","note?"}` | `{"binding":{...}}`; 404 unknown message, 409 duplicate |
| DELETE | `/api/findings/{id}/identity-evidence/{bid}` | - | `{"deleted":true}` |
| GET | `/api/identity-providers` | - | `[{"name","enabled","available","privacy","key_set"}]` — never the key |
| PUT | `/api/identity-providers/{name}` | `{"enabled?","api_key?"}` | `{"provider":{...}}`; `api_key` write-only, empty string clears |
| DELETE | `/api/identity-providers/{name}/key` | - | `{"key_set":false}` |

The panel needs no other endpoint: list → messages → one message. `check` exists so the UI can poll
without holding a request open for 180 seconds.

## Evidence linkage

- Raw message persisted at `<data>/evidence/identities/<identity_id>/<message_id>-<sha8>.eml`
  (0600), `body_sha256` + `body_bytes` in the row. The file is written before the row, and an orphan
  file is harmless; the reverse would be a row pointing at nothing.
- `identity_evidence_bindings` mirrors `finding_traffic_bindings` (same `role`/`position`/`note`
  shape, same `UNIQUE(finding_id, …)`). Position defaults to `max+1` per finding.
- **No identity path writes `findings.status`.** The link handler inserts a row and nothing else;
  the G2 run asserts a `pending` finding is still `pending` afterwards. This is the product form of
  "the finder never validates" and it is enforced by the absence of the write, not by a check.
- Retention: the nightly GC pass extends `evidence.Store.RunGC`-style sweeping — identities
  `released`/`expired` older than 30 days cascade-delete messages and their files.

## Tests

**Unit, no network**

| Test | Asserts |
|---|---|
| `TestExtract_OrderNumberVsCode` | `"order 12345678 shipped. Code: 4821"` → `4821` first, `high` |
| `TestExtract_YearAndPrice` | `"2024 invoice $1299. Code 55-1234"` → code wins, year and price demoted |
| `TestExtract_DedupBodyAndHTML` | one candidate when the code is in both parts |
| `TestExtract_SplitAcrossTags` | `<b>48</b>21` → `4821` |
| `TestExtract_NoCandidates` | `confidence:"none"`, no panic on empty body |
| `TestRankLinks_UnsubscribeDemoted` | confirmation link outranks `unsubscribe?token=…` |
| `TestRankLinks_ForeignHostDemoted` | `target.com.evil.tld` loses to `mail.target.com` |
| `TestDirectClient_IgnoresProxyEnv` | zero connections on a proxied listener (SC-002) |
| `TestDirectClient_DialGuard` | `evil.example` refused before a socket is attempted |
| `TestDirectClient_RedirectOffAllowlist` | redirect refused |
| `TestClampWait` | 1s→10s, 900s→180s, attempts ≤45 |
| `TestUsernamePattern` | 200-char payload rejected before any request |

**Mock-provider integration** (`httptest`, per adapter, zero real provider calls)

| Test | Asserts |
|---|---|
| `TestWait_MessageArrivedBeforeWait` | returned immediately (SC-006, the otpkit bug) |
| `TestWait_TwoMessagesOneInterval` | both returned, in order, exactly once (SC-007) |
| `TestWait_Timeout` | `status:"timeout"`, poll count reported, no row created |
| `TestWait_TaskCancelled` | returns promptly, no goroutine leak (`goleak`-free: assert counter) |
| `TestCreate_NoActiveTask` | 409, no row |
| `TestFallback_Primary503` | lands on secondary, response names it |
| `TestProvider_UnparseableIsNotEmpty` | parse failure → `provider_error`, not `new:0` |
| `TestSecrets_KeyAndBodySealed` | row contains `enc:v1:`, API yields `key_set`, never the value |
| `TestEvidence_DoesNotTouchStatus` | `pending` stays `pending` |

**Build gate**: `go build ./...` clean; no new `go.mod` requirement.

CI never calls a real provider: the adapters are constructed with a base URL in tests, and production
wiring passes the package constants.

## Rollout / acceptance (G2 runtime evidence)

No restart of the live instance on 8790/8791/8792. Run a second isolated engine exactly as phase 004A
does:

```
virusai.exe -addr 127.0.0.1:8890 -proxy 127.0.0.1:8891 -pg-port 8892 \
            -data <temp> -pg-home <repo>\pgsql
```

with the mock provider (`identities/mockprov`, a 30-line `httptest` binary that serves the Guerrilla
shape and a `POST /deliver` control endpoint).

Sequence and the artifact each step produces:

1. Create a task with a declared scope → `G-scope` unchanged.
2. `POST /api/tasks/{id}/identities` → identity row, provider `guerrilla`, address returned.
3. Mock `POST /deliver` with a body containing an order number and a code → `POST /api/identities/{id}/check`
   → `new:1`, `otp_confidence:"high"`.
4. `identity_wait` on a second identity created *after* delivery → returns the message immediately
   (SC-006 recorded as the bug this phase exists to avoid).
5. `POST /api/findings/{id}/identity-evidence` → binding; `GET /api/tasks/{id}` shows the finding
   still `pending` (SC-012 class).
6. `GET /api/traffic` → **zero** rows for `api.guerrillamail.com`; proxy log → zero mentions (SC-003).
7. Stop the instance, delete the temp dir.

Gate statement written into the engagement plan: "G2-identities: mock-provider lifecycle green,
traffic log clean, delivered-before-wait returned, finding status untouched."

## Explicit non-goals

- **SMS of any kind.** Free numbers are public and already registered elsewhere; the one scrapeable
  source returned 403 to a clean client on 2026-11-17. Paid providers (5sim, smspool) are a cost
  model and a key-management surface of their own → 007B at the earliest.
- **No IMAP/POP3/Gmail.** This is disposable inboxes, not the operator's mail.
- **No browser automation.** The agent drives the existing proxied browser to register; this phase
  only supplies the address and reads the mail.
- **The verification link is never fetched by this package.** Following it is a target action: it
  goes through the browser or `WebFetch`, which are scope-gated and recorded. Keeping that line is
  what makes the unrecorded channel defensible.
- **No per-project identities.** Task-owned only; a project view can join later.
- **No provider health dashboard, no automatic provider rotation beyond create-time fallback.**
- **No change to** `findings.status` semantics, the scope gate, the proxy, `db/projects.go`,
  `db/memory.go`, `web/`, `desktop/src/` (004A and Gemini own those), or any existing endpoint.

## Files

| File | Action |
|---|---|
| `db/migrations/0006_identities.sql` | new |
| `db/identities.go`, `db/identities_test.go` | new |
| `db/secrets.go` | 5 `secretColumn` entries + 5 in `secretColumns` |
| `identities/{provider,client,guerrilla,maildrop,html,extract,poller}.go` + tests | new |
| `identities/mockprov/main.go` | new (test binary) |
| `server/identities.go`, `server/identities_api_test.go` | new |
| `server/server.go` | route registration only |
| `agent/tools_identity.go`, `agent/tools_identity_test.go` | new |
| `agent/tools.go` | add the seven tools to `WorkerTools()` |
| `intercept/target_extract.go` | add the seven names to `noTargetTools`, with the FR-003 comment |
| `evidence/store.go` | one GC branch for identity artefacts |
| `specs/007-disposable-identities/*` | this plan and `spec.md` |

## Out of bounds

`web/`, `desktop/`, `db/projects.go`, `db/memory.go`, `server/projects.go`, `server/memory.go`,
existing migrations `0001`–`0005`, the live instance on 8790/8791/8792, and any new third-party Go
Defined in `agent/tools_identity.go`, added to `ToolSet.WorkerTools()` at `agent/tools_insert.go:665`; per-agent bindings live in `agent/toolcatalog.go:50-51`, and backfill hooks in `agent/orchestration.go:932-1020` pick them up for existing DBs. All are
## Reviewer corrections (2026-11-17)

The following are binding additions to the plan above; they override any conflicting sentence.

### Task graph (four builders, sequential)

| Task | Output | Done criteria |
|---|---|---|
| 007-1 | identities/{provider,client,guerrilla,maildrop,html,extract}.go + unit tests | go build ./identities/... clean; TestDirectClient_IgnoresProxyEnv, TestDirectClient_DialGuard, TestDirectClient_RedirectOffAllowlist, TestExtract_*, TestRankLinks_* green; no DB touched |
| 007-2 | db/migrations/0006_identities.sql, db/identities.go, secrets columns, identities/poller.go | migration applies on a fresh DB; atomic claim test green; go test ./db -run Identity green |
| 007-3 | server/identities.go, gent/tools_identity.go, WorkerTools() edit, 
oTargetTools edit, route registration | go build ./... clean; go test ./server -run Identity green; intercept/target_extract.go still denies URLs |
| 007-4 | identities/mockprov/main.go, isolated G2 run, evidence GC branch | mock-provider lifecycle green, traffic log clean, delivered-before-wait returned, finding status untouched |

### Active-task predicate for POST /api/tasks/{id}/identities

A task is eligible only when 	asks.status IN ('running','active') (confirm the exact enum values in db/schema.sql 	asks table before coding; if the column is named differently, quote it). Any other status returns 409 {"error":"no active task"} and creates no row.

### Create-rate limiter home

In-process map[int64]*rateLimiter guarded by a sync.Mutex on the Server (or a package-level var in server/identities.go), keyed by task id, 5 creates per 10 minutes. Resets on process restart. State the location in the code before 007-3 starts.

### Direct-client proxy test (complete)

TestDirectClient_IgnoresProxyEnv must also set ALL_PROXY=socks5://127.0.0.1:<sink> and assert zero connections, and repeat with NO_PROXY=* both set and unset.

### Slice size

007 is one phase but four builder tasks; no single builder lands more than one task. 007B (SMS) remains out of scope.
