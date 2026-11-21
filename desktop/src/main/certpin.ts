import { app, session } from "electron";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

/**
 * Certificate pinning for the browser partition (specs/002 FR-012..FR-014).
 *
 * The browser pane looks at targets through the local recording proxy. That
 * proxy MITMs TLS and re-signs each leaf with its own CA, which is not in the
 * system trust store. This proc pins that CA instead of trusting every
 * certificate. Accept paths, in order:
 *
 *   1. the presented issuer certificate IS the pinned proxy CA;
 *   2. Chromium already trusts the chain (verificationResult === "OK"), so
 *      passthrough browsing keeps working when the proxy is off or the
 *      connection bypasses the MITM.
 *
 * These are OR-ed, not AND-ed. A leaf minted by our own proxy CA is *expected*
 * to fail Chromium's public trust check; requiring "OK" AND a pin match would
 * reject every captured page. See the deviations in the 002 verify note.
 *
 * Everything else is rejected with a logged reason code so a failure is
 * diagnosable from the log alone: `no-ca` (CA file unreadable), `parse-error`
 * (no usable issuer certificate in the presented chain), `issuer-mismatch`
 * (issuer is not the pinned CA), `verify-failed` (defensive fallback).
 *
 * FR-014 requires those lines to survive in a packaged build, where there is
 * no console. The proc therefore writes through an injected `CertPinLogger`;
 * index.ts supplies a logger that delegates to Backend.writeLog(), which
 * appends to <userData>/engine.log. The default (console.warn) keeps existing
 * callers and dev runs unchanged.
 *
 * Electron 45's `Certificate` carries no `fingerprint256` field, so the
 * FR-012 comparison is realised as DER byte equality against the pinned CA:
 * identical bytes imply identical fingerprints, and it never parses the leaf
 * `data` bundle as a single X509Certificate (that was the ERR_FAILED defect).
 */

export const BROWSER_PARTITION = "persist:virusai-browser";

/** Sink for certpin diagnostics. Injected so lines reach <userData>/engine.log. */
export type CertPinLogger = (line: string) => void;

/** Rejection reasons a did-fail-load handler can surface to the operator. */
export type CertRejectReason = "no-ca" | "parse-error" | "issuer-mismatch" | "verify-failed";

interface CertReject {
  reason: CertRejectReason;
  at: number;
}

const REJECT_TTL_MS = 30_000;
const REJECT_MAX = 32;

const rejects = new Map<string, CertReject>();

/** Most recent rejection recorded for `hostname`, if it is still fresh. */
export function lastCertReject(hostname: string): CertReject | undefined {
  const hit = rejects.get(hostname.toLowerCase());
  if (!hit) return undefined;
  if (Date.now() - hit.at > REJECT_TTL_MS) {
    rejects.delete(hostname.toLowerCase());
    return undefined;
  }
  return hit;
}

/**
 * Look up a fresh rejection for the host of `rawUrl`. The verify proc records
 * under the TLS connection's hostname (the redirect target, e.g.
 * "www.google.com"), while did-fail-load carries the URL the renderer asked
 * for ("https://google.com/") — so both www-variants are tried before giving
 * up; otherwise the operator sees a bare ERR_FAILED with no reason code.
 */
export function certRejectForUrl(rawUrl: string): CertReject | undefined {
  let host: string;
  try {
    host = new URL(rawUrl).hostname.toLowerCase();
  } catch {
    return undefined;
  }
  if (!host) return undefined;
  if (host.startsWith("www.")) {
    return lastCertReject(host) ?? lastCertReject(host.slice(4));
  }
  return lastCertReject(host) ?? lastCertReject(`www.${host}`);
}

function recordReject(hostname: string, reason: CertRejectReason): void {
  const key = hostname.toLowerCase();
  if (!key) return;
  // Insertion-ordered map doubles as an LRU cap.
  if (rejects.size >= REJECT_MAX) {
    const oldest = rejects.keys().next().value;
    if (oldest !== undefined) rejects.delete(oldest);
  }
  rejects.set(key, { reason, at: Date.now() });
}

const PEM_BLOCK_RE = /-----BEGIN CERTIFICATE-----\s*([A-Za-z0-9+/=\s]+?)-----END CERTIFICATE-----/g;

/** Every DER certificate body found in a PEM (or PEM bundle) string. */
function pemBlocksToDer(pem: string): Buffer[] {
  const out: Buffer[] = [];
  PEM_BLOCK_RE.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = PEM_BLOCK_RE.exec(pem)) !== null) {
    try {
      out.push(Buffer.from(m[1].replace(/\s+/g, ""), "base64"));
    } catch {
      // malformed block: skip it, the next one may still be usable
    }
  }
  return out;
}

export interface PinnedCa {
  der: Buffer;
  pem: string;
  fingerprint256: string;
}

let caPath = "";
let pinned: PinnedCa | undefined;
let caFailed = false;
let acceptLogCount = 0;

/**
 * FR-013: a failed CA read is never cached - the next verify call retries.
 * A successful read is cached (the engine writes the file once and reuses it).
 * Each failure state change logs one line with the resolved path and the error.
 */
function readPinnedCa(log: CertPinLogger): PinnedCa | undefined {
  if (pinned) return pinned;
  try {
    const pem = fs.readFileSync(caPath);
    const blocks = pemBlocksToDer(pem.toString("utf8"));
    if (blocks.length === 0) throw new Error("no PEM certificate block in file");
    const cert = new crypto.X509Certificate(blocks[0]);
    pinned = { der: blocks[0], pem: pem.toString("utf8"), fingerprint256: cert.fingerprint256 };
    if (caFailed) log(`[certpin] ca recovered at ${caPath}`);
    caFailed = false;
    log(`[certpin] pinned proxy ca path=${caPath} fp256=${pinned.fingerprint256}`);
    return pinned;
  } catch (err) {
    if (!caFailed) {
      caFailed = true;
      log(`[certpin] ca unavailable path=${caPath} error=${String(err)}`);
    }
    return undefined;
  }
}

/** Pure accept/reject decision for one certificate check. */
export interface CertPinDecision {
  accept: boolean;
  reason: CertRejectReason | null;
}

/**
 * The decision logic of the verify proc, extracted with no I/O so it can be
 * unit-tested directly. `leafData` is Electron's PEM-encoded certificate.data
 * (the leaf the proxy minted); `issuerData` is PEM-encoded issuerCert.data.
 *
 * Accept paths, in order:
 *   1. the presented issuer certificate IS the pinned proxy CA (byte-equal DER);
 *   2. the leaf is cryptographically SIGNED by the pinned CA. This path does
 *      not depend on chain plumbing at all: Electron 45 documents issuerCert
 *      as "issuer certificate (if not self-signed)" and may not surface the
 *      served chain to the verify proc, so path 1 alone rejected leaves our
 *      CA genuinely minted (the issuer-mismatch the 0.1.0-beta.1 browser hit
 *      even with a byte-identical pinned file and a well-formed served chain).
 */
export function decideCertPin(
  ca: PinnedCa | undefined,
  leafData: string | undefined,
  issuerData: string | undefined,
  verificationResult: string,
): CertPinDecision {
  let reason: CertRejectReason | null = null;
  if (ca && (leafData || issuerData)) {
    if (issuerData) {
      const issuerDer = pemBlocksToDer(String(issuerData));
      if (issuerDer.some((der) => der.equals(ca.der))) {
        return { accept: true, reason: null }; // issued by our own recording-proxy CA
      }
    }
    if (leafData) {
      try {
        const leaf = new crypto.X509Certificate(String(leafData));
        const caCert = new crypto.X509Certificate(ca.pem);
        if (leaf.verify(caCert.publicKey)) {
          return { accept: true, reason: null }; // signed by the pinned CA, whatever Electron reported as issuer
        }
      } catch {
        // unparseable leaf or CA: fall through to the reject reasons below
      }
    }
    const issuerParsed = issuerData ? pemBlocksToDer(String(issuerData)).length > 0 : false;
    reason = issuerParsed || leafData ? "issuer-mismatch" : "parse-error";
  } else {
    reason = ca ? "parse-error" : "no-ca";
  }
  // The proc overrides Chromium entirely - there is no "defer" result code.
  // If Chromium already trusts the chain (proxy disabled / passthrough TLS),
  // accept it even when the pin did not match, so normal browsing works.
  if (verificationResult === "OK") {
    return { accept: true, reason: null };
  }
  return { accept: false, reason: finalRejectReason(reason) };
}

/** Defensive final fallback when no specific pin reason was recorded. */
export function finalRejectReason(reason: CertRejectReason | null): CertRejectReason {
  return reason ?? "verify-failed";
}

/**
 * Install the pinning proc on the browser partition. Resolves the CA path once
 * per session (FR-012) from the same directory traffic.Open writes it to:
 * <userData>/data + traffic/_ca/mitmproxy-ca-cert.pem.
 *
 * `log` is where every [certpin] diagnostic is written; in a packaged build
 * index.ts passes Backend.writeLog() so the lines reach engine.log.
 */
export function installCertPinning(ses: Electron.Session, log: CertPinLogger = console.warn): void {
  const resolved = path.join(app.getPath("userData"), "data", "traffic", "_ca", "mitmproxy-ca-cert.pem");
  installCertPinningAt(ses, resolved, log);
}

/**
 * Testable seam: same proc, but with an explicit CA path so unit tests can
 * exercise the logger and decision logic without booting Electron.
 */
export function installCertPinningAt(
  ses: Electron.Session,
  caFilePath: string,
  log: CertPinLogger = console.warn,
): void {
  caPath = caFilePath;
  pinned = undefined;
  caFailed = false;
  acceptLogCount = 0;
  rejects.clear();

  ses.setCertificateVerifyProc((request, callback) => {
    const ca = readPinnedCa(log);
    const decision = decideCertPin(ca, request.certificate?.data, request.certificate?.issuerCert?.data, request.verificationResult);
    if (decision.accept) {
      // Throttled evidence for accepts too: if a page still fails after the
      // proc accepted, the failure is post-TLS (proxy/network), not the pin.
      acceptLogCount++;
      if (acceptLogCount <= 20 || acceptLogCount % 50 === 0) {
        log(`[certpin] accept host=${request.hostname} verdict=${request.verificationResult} (#${acceptLogCount})`);
      }
      callback(0);
      return;
    }
    const reason = finalRejectReason(decision.reason);
    recordReject(request.hostname, reason);
    // Evidence line: what each side actually was, so an unexpected rejection
    // is diagnosable from engine.log alone (FR-014). subject/issuer CNs and
    // Chromium's own verdict separate a real-chain passthrough failure from a
    // MITM-chain mismatch at a glance.
    const fpOf = (data: string | undefined): string => {
      try {
        return new crypto.X509Certificate(String(data)).fingerprint256;
      } catch {
        return "unparseable";
      }
    };
    const cnOf = (data: string | undefined): string => {
      try {
        return new crypto.X509Certificate(String(data)).subject.split("\n")[0] ?? "?";
      } catch {
        return "unparseable";
      }
    };
    log(
      `[certpin] reject host=${request.hostname} reason=${reason} verdict=${request.verificationResult}` +
        ` knownRoot=${request.isIssuedByKnownRoot}` +
        ` leafFp=${fpOf(request.certificate?.data)} leafCN=${cnOf(request.certificate?.data)}` +
        ` issuerCN=${cnOf(request.certificate?.issuerCert?.data)} issuerFp=${fpOf(request.certificate?.issuerCert?.data)}` +
        ` pinnedFp=${ca?.fingerprint256 ?? "none"}`,
    );
    callback(-2);
  });

  log(
    "[certpin] browser partition accepts the local recording-proxy CA plus chains Chromium already trusts, and rejects everything else",
  );
}
