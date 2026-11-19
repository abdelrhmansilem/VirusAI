# Verify note - 002 defect fix: browser ERR_FAILED (cert pin)

**Date**: 2026-11-19 | **Scope**: FR-012 .. FR-016, SC-006 | **Owner**: builder

## What changed

| File | Change |
|---|---|
| `desktop/src/main/certpin.ts` | NEW. Owns the browser-partition verify proc: pinned-CA identity check, retrying CA read, reason codes, rejection registry (LRU 32 / TTL 30s). Exports `BROWSER_PARTITION`. |
| `desktop/src/main/index.ts` | Removed the inline `mitmCaKey`/`mitmCaPublicKey` verify proc (the defect). Now calls `installCertPinning(session.fromPartition(BROWSER_PARTITION))` once per session. `crypto`/`fs` imports dropped from this file. |
| `desktop/src/main/browser.ts` | `did-fail-load` enriches code `-2` with the recorded pin rejection: `ERR_FAILED ... (cert-reject: <reason>)`. Partition name unified to `BROWSER_PARTITION`. |
| `web/src/components/ide/browser-pane.tsx` | Web mode labelled `PREVIEW` (badge in header, footer tag, iframe title) with tooltip naming the limits (no POST bodies / WebSockets / origin semantics). |

## FR coverage

- **FR-012** — CA path resolved once per session (`installCertPinning`). Accept condition: presented issuer cert DER-identical to the pinned CA **or** `verificationResult === "OK"`. The leaf `data` bundle is never parsed as a single X509Certificate. Issuer DER extracted with a PEM block parser.
  - **Deviation (recorded)**: Electron 45's `Certificate` type has no `fingerprint256` field (checked `electron.d.ts` @ 45.3.3 — only `fingerprint`, `issuerCert`, ...). The comparison is realised as DER byte equality, which implies fingerprint equality. Node's `X509Certificate.fingerprint256` is still computed for the log line.
- **FR-013** — a failed CA read is never cached: `pinned` stays `undefined`, every verify call retries `readFileSync`; state change logs one line (`[certpin] ca unavailable path=... error=...`, then `ca recovered` on success).
- **FR-014** — reason codes logged on every rejection: `no-ca`, `parse-error`, `issuer-mismatch`, `verify-failed` (defensive fallback when Chromium verdict is not OK but no pin reason was recorded). Format: `[certpin] reject host=<hostname> reason=<code>`.
- **FR-015** — the pane shows `ERR_FAILED ... (cert-reject: <reason>)` via the existing error strip; other `-2` causes keep the plain Chromium description.
- **FR-016** — `PREVIEW` badge + footer tag in web mode; tooltip states the capability limits.

## Gates

- **G-build**: `desktop: npm run build` (tsc) — clean, exit 0. `web: npx tsc --noEmit` — exit 0. `go build ./...` (regression, nothing Go touched) — OK.
- **G-run / log reasons**: reason-code logging implemented and routed (certpin → console → engine log path of the desktop shell). Live confirmation pending below.
- **Packaged load**: pending (see gap).

## SC-006 — NOT yet closed

The success criterion requires a live GUI session: engine running, capture on, `https://example.com` loading in the desktop pane, appearing in proxy history, and a wrong-CA run rejected with `issuer-mismatch`. That needs a desktop launch on this machine and is **not** claimed here. Evidence gap, not a done claim.

Live check procedure for the operator (5 minutes):

1. `desktop: npm run dev` (or packaged build), create/keep a project with `example.com` in scope, capture on, browse to `https://example.com` in the pane → page loads, row appears in proxy history, no `[certpin] reject` line in the log.
2. Stop the app, swap the CA file content (`...data/traffic/_ca/mitmproxy-ca-cert.pem`) with any other PEM, relaunch, browse again → pane shows `ERR_FAILED ... (cert-reject: issuer-mismatch)` and the log line matches. Restore the real CA afterwards.
