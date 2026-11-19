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
 * Everything else is rejected with a logged reason code so a failure is
 * diagnosable from the log alone: `no-ca` (CA file unreadable), `parse-error`
 * (no usable issuer certificate in the presented chain), `issuer-mismatch`
 * (issuer is not the pinned CA), `verify-failed` (defensive fallback).
 *
 * Electron 45's `Certificate` carries no `fingerprint256` field, so the
 * FR-012 comparison is realised as DER byte equality against the pinned CA —
 * identical bytes imply identical fingerprints, and it never parses the leaf
 * `data` bundle as a single X509Certificate (that was the ERR_FAILED defect).
 */

export const BROWSER_PARTITION = "persist:virusai-browser";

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

interface PinnedCa {
  der: Buffer;
  fingerprint256: string;
}

let caPath = "";
let pinned: PinnedCa | undefined;
let caFailed = false;

/**
 * FR-013: a failed CA read is never cached — the next verify call retries.
 * A successful read is cached (the engine writes the file once and reuses it).
 * Each failure state change logs one line with the resolved path and the error.
 */
function readPinnedCa(): PinnedCa | undefined {
  if (pinned) return pinned;
  try {
    const pem = fs.readFileSync(caPath);
    const blocks = pemBlocksToDer(pem.toString("utf8"));
    if (blocks.length === 0) throw new Error("no PEM certificate block in file");
    const cert = new crypto.X509Certificate(blocks[0]);
    pinned = { der: blocks[0], fingerprint256: cert.fingerprint256 };
    if (caFailed) console.warn(`[certpin] ca recovered at ${caPath}`);
    caFailed = false;
    console.warn(`[certpin] pinned proxy ca path=${caPath} fp256=${pinned.fingerprint256}`);
    return pinned;
  } catch (err) {
    if (!caFailed) {
      caFailed = true;
      console.warn(`[certpin] ca unavailable path=${caPath} error=${String(err)}`);
    }
    return undefined;
  }
}

/**
 * Install the pinning proc on the browser partition. Resolves the CA path once
 * per session (FR-012) from the same directory traffic.Open writes it to:
 * <userData>/data + traffic/_ca/mitmproxy-ca-cert.pem.
 */
export function installCertPinning(ses: Electron.Session): void {
  caPath = path.join(app.getPath("userData"), "data", "traffic", "_ca", "mitmproxy-ca-cert.pem");

  ses.setCertificateVerifyProc((request, callback) => {
    const ca = readPinnedCa();
    let reason: CertRejectReason | null = null;
    if (!ca) {
      reason = "no-ca";
    } else if (!request.certificate?.issuerCert?.data) {
      reason = "parse-error";
    } else {
      const issuerDer = pemBlocksToDer(String(request.certificate.issuerCert.data));
      if (issuerDer.length === 0) {
        reason = "parse-error";
      } else if (!issuerDer.some((der) => der.equals(ca.der))) {
        reason = "issuer-mismatch";
      } else {
        callback(0); // issued by our own recording-proxy CA
        return;
      }
    }
    // The proc overrides Chromium entirely — there is no "defer" result code.
    // If Chromium already trusts the chain (proxy disabled / passthrough TLS),
    // accept it so normal browsing keeps working; otherwise reject and say why.
    if (request.verificationResult === "OK") {
      callback(0);
      return;
    }
    const final = reason ?? "verify-failed";
    recordReject(request.hostname, final);
    console.warn(`[certpin] reject host=${request.hostname} reason=${final}`);
    callback(-2);
  });

  console.warn(
    "[certpin] browser partition accepts the local recording-proxy CA plus chains Chromium already trusts, and rejects everything else",
  );
}
