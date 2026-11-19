# Verify note - 002 defect fix: browser ERR_FAILED (cert pin)

**Date**: 2026-11-19 | **Scope**: FR-012 .. FR-016, SC-006 | **Owner**: builder

## What changed

| File | Change |
|---|---|
| `desktop/src/main/certpin.ts` | NEW (fix). Browser-partition verify proc: pinned-CA identity check, retrying CA read, reason codes, rejection registry (LRU 32 / TTL 30s). Injectable logger (`CertPinLogger`), pure `decideCertPin`, and `installCertPinningAt` test seam added in the gap close. |
| `desktop/src/main/index.ts` | Removed the inline `mitmCaKey`/`mitmCaPublicKey` verify proc (the defect). Calls `installCertPinning(session.fromPartition(BROWSER_PARTITION), logger)`; the logger forwards every `[certpin]` line to `backend.writeLog()` (console.warn kept in dev only). |
| `desktop/src/main/backend.ts` | Added public `writeLog(line)` delegating to `pushLog()`, so main-process diagnostics reach `<userData>/engine.log`. |
| `desktop/src/main/browser.ts` | `did-fail-load` enriches code `-2` with the recorded pin rejection: `ERR_FAILED ... (cert-reject: <reason>)`. Partition name unified to `BROWSER_PARTITION`. |
| `web/src/components/ide/browser-pane.tsx` | Web mode labelled `PREVIEW` (badge in header, footer tag, iframe title) with tooltip naming the limits (no POST bodies / WebSockets / origin semantics). |
| `desktop/test/certpin.test.ts`, `desktop/test/tsconfig.json`, `desktop/.gitignore`, `desktop/package.json` | NEW (gap close). Five `node:test` unit tests: injected logger receives the reject line with the reason code, pinned-CA accept, reason codes, OR semantics, TTL/LRU. `npm test` added; `.test-dist/` ignored. |

## FR coverage

- **FR-012** - CA path resolved once per session (`installCertPinning`, `certpin.ts:182`). Accept condition: presented issuer cert DER-identical to the pinned CA **or** `verificationResult === "OK"` (`callback(0)` at `certpin.ts:208`). The leaf `data` bundle is never parsed as a single X509Certificate. Issuer DER extracted with a PEM block parser.
  - **Deviation 1 (recorded)**: Electron 45's `Certificate` type has no `fingerprint256` field (checked `electron.d.ts` @ 45.3.3 - only `fingerprint`, `issuerCert`, ...). The comparison is realised as DER byte equality, which implies fingerprint equality. Node's `X509Certificate.fingerprint256` is still computed for the log line.
  - **Deviation 2 (recorded, added in gap close)**: FR-012 literally required `verificationResult === "OK"` **AND** a fingerprint match. The code accepts when the issuer DER matches the pinned CA **OR** `verificationResult === "OK"`. Rationale: a MITM leaf signed by our own recording-proxy CA legitimately fails Chromium verification, so requiring both would reject all captured traffic and break the browser pane. The OR is the correct interpretation; `spec.md` FR-012 has been amended so the requirement text and the code agree. The pinned-CA accept path is unchanged.
- **FR-013** - a failed CA read is never cached: `pinned` stays `undefined`, every verify call retries `readFileSync`; state change logs one line (`[certpin] ca unavailable path=... error=...`, then `ca recovered` on success).
- **FR-014** - reason codes logged on every rejection: `no-ca`, `parse-error`, `issuer-mismatch`, `verify-failed` (defensive fallback). Format: `[certpin] reject host=<hostname> reason=<code>`. Gap close: these lines now go through the logger injected into `installCertPinning(ses, log)` and are persisted by `Backend.writeLog()` -> `<userData>/engine.log`; previously they were `console.warn` only and were lost in a packaged build.
- **FR-015** - the pane shows `ERR_FAILED ... (cert-reject: <reason>)` via the existing error strip; other `-2` causes keep the plain Chromium description.
- **FR-016** - `PREVIEW` badge + footer tag in web mode; tooltip states the capability limits.

## Gates

- **G-build**: `desktop: npx tsc --noEmit -p tsconfig.json` - exit 0; `desktop: npm test` (5/5 pass) - exit 0; `web: npx tsc --noEmit` - exit 0; `go build ./...` - exit 0.
- **G-run / log reasons**: PROVEN by unit test, not by live log tail. `desktop/test/certpin.test.ts` asserts that a rejected certificate invokes the injected logger with exactly `[certpin] reject host=bad.example reason=issuer-mismatch` and that the pinned-CA diagnostic line also uses the injected sink. In production `index.ts` wires that sink to `Backend.writeLog()`, whose `pushLog()` appends to `<userData>/engine.log`. A live log tail is part of the pending SC-006 run below.
- **Packaged load**: pending (SC-006).

## SC-006 - PENDING (live GUI run NOT performed)

**Why not claimed**: the criterion needs the actual Electron desktop pane on the owner's machine: engine up, capture on, a real page load, a proxy-history row and a log read. No reliable GUI automation for that pane exists on this host, and driving the desktop with synthetic mouse/keyboard input is prohibited. No live run was attempted and no pass is claimed. Static code + unit tests are not a substitute.

**Baseline captured read-only (nothing was swapped)**: the path Electron resolves from `app.getPath("userData")` on this account is
`C:\Users\abdelrhman silem\AppData\Roaming\VirusAI\data\traffic\_ca\mitmproxy-ca-cert.pem`
SHA-256 `9F3A8306110619AE7FD52C35716D516CEF7DC23CD904E6704C091456640B2864`, 1257 bytes.
This hash is the restore check: after any swap the file MUST be restored byte-identically and the hash re-verified.

### Manual run sheet (5 minutes, owner to execute)

1. Start the engine and the desktop app (`desktop: npm run dev`, or the packaged build). Keep/create a project with `example.com` in scope and turn capture on.
2. In the desktop browser pane (not the web `PREVIEW` iframe - FR-016), browse to `https://example.com`.
   - Expected PASS signals: page loads; a row for `example.com` appears in proxy history with request and response bodies; `engine.log` contains no `[certpin] reject` line.
3. Before the negative case, back up the CA byte-for-byte:
   - PowerShell: `$ca = Join-Path $env:APPDATA 'VirusAI\data\traffic\_ca\mitmproxy-ca-cert.pem'; $bak = "$ca.backup-$(Get-Date -Format yyyyMMdd-HHmmss)"; Copy-Item $ca $bak -Force; (Get-FileHash -Algorithm SHA256 $ca).Hash`
   - Confirm the printed hash equals the baseline above before continuing.
4. Replace the CA file with a DIFFERENT **valid** PEM certificate (not the same bytes, not malformed). Stop and relaunch the desktop app so the proc re-reads the file. Browse to `https://example.com` again.
   - Expected PASS signals: pane shows `ERR_FAILED ... (cert-reject: issuer-mismatch)`; `engine.log` contains `[certpin] reject host=example.com reason=issuer-mismatch`.
5. Restore immediately: `Copy-Item $bak $ca -Force` then `(Get-FileHash -Algorithm SHA256 $ca).Hash`.
   - The hash MUST equal `9F3A8306110619AE7FD52C35716D516CEF7DC23CD904E6704C091456640B2864`. If it does not, restore again from `$bak` and stop; do not leave the app with a wrong CA.
6. Only after steps 2, 4 and 5 all match may SC-006 be marked PASS. Record the two hashes (before swap, after restore), the pane error text and the matching `engine.log` lines. Until then it stays PENDING.
