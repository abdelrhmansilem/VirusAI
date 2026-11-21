import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import {
  decideCertPin,
  finalRejectReason,
  installCertPinningAt,
  lastCertReject,
  type CertPinLogger,
  type PinnedCa,
} from "../src/main/certpin";

// Self-signed test CA, generated once and embedded so the suite is hermetic.
const PINNED_CA_PEM = `-----BEGIN CERTIFICATE-----
MIIC/zCCAeegAwIBAgIUHsoEUEJiN5IlLQtHMLMqZxJwCS0wDQYJKoZIhvcNAQEL
BQAwDzENMAsGA1UEAwwEVGVzdDAeFw0yNjExMTkxMTQzNTJaFw0zNjExMTYxMTQz
NTJaMA8xDTALBgNVBAMMBFRlc3QwggEiMA0GCSqGSIb3DQEBAQUAA4IBDwAwggEK
AoIBAQDwe6kv1x1J+ZX9KG0dOV/J1wOvEXxF+52pjomVXzCirSQeC8BkyS+IwLJh
nurHixfNS/65oOIeva+mLqbtsoQ2iFL9rsA4ibolX7Hj98WZqb2ggKo93s1YEzek
lnrrQeE1aGWFA7e5LsicrEZBtqf0KEE3GSLhISMNMvUx7sdA/igIRMHQevUPIUZU
YI3ZVkaToKOVXZCu/jOzzcBuN/wZrvL0ZaboL5IynGmWCeBH/oGuMlpE1ks6wuKj
RqM065f8tV5E28LDSgsmXasPNpoJIFUX5ceAbxSuRhG0CaOZmm4ng2SjHl3cyVs2
gxdfnh6lVEgnA9fAEwhTBxZ5plrzAgMBAAGjUzBRMB0GA1UdDgQWBBToKkHgETH9
jRt5f0NuX0a/nXK13jAfBgNVHSMEGDAWgBToKkHgETH9jRt5f0NuX0a/nXK13jAP
BgNVHRMBAf8EBTADAQH/MA0GCSqGSIb3DQEBCwUAA4IBAQAWG/GYIK4S/FlNdAYp
5DQQgM+MdNIj7CVBi6h3EUFxcJ1/86NfqY7blbgWkGEAg+mtEBWeKy7vstCSdSjo
uuYZJvtjUrH0hazpFwBEPQKnshfq9SKLccdyiO4vuLJ1UoGxSr4C+c/pG8SYfd5a
cbC6wvQyS5+Yv8t2xJF2FpG86S5f5t0PGLXYQwx96+cox3Q5uh7ujg1aC7P6b1VO
7RAmiLcfhGMiVkgaepnsWKGsUJzjwupQpannF2H7hNoWbXqC47TJdsyhQvCWyHV2
sKQHatr55UMq8kNksnTxWHPi09YXA51qX719lNXDETxbSKbqVDGY8kSk4RpMqo6l
z5S0
-----END CERTIFICATE-----
`;

// Any other PEM block: its DER cannot equal the pinned CA's DER.
const OTHER_CA_PEM = `-----BEGIN CERTIFICATE-----
QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo=
-----END CERTIFICATE-----
`;

function withCa(pem: string | null): { caPath: string; cleanup: () => void } {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "virusai-certpin-"));
  const cleanup = () => fs.rmSync(dir, { recursive: true, force: true });
  if (pem === null) return { caPath: path.join(dir, "missing.pem"), cleanup };
  const caPath = path.join(dir, "mitmproxy-ca-cert.pem");
  fs.writeFileSync(caPath, pem, "utf8");
  return { caPath, cleanup };
}

interface FakeRequest {
  hostname: string;
  certificate?: { data?: string; issuerCert?: { data?: string } };
  verificationResult: string;
}

function req(opts: { host?: string; leaf?: string; issuer?: string; verdict?: string }): FakeRequest {
  return {
    hostname: opts.host ?? "example.com",
    certificate: { data: opts.leaf, issuerCert: { data: opts.issuer } },
    verificationResult: opts.verdict ?? "net::ERR_CERT_AUTHORITY_INVALID",
  };
}

function harness(caPath: string, logs: string[]) {
  let proc: ((r: FakeRequest, cb: (n: number) => void) => void) | undefined;
  const ses = {
    setCertificateVerifyProc: (p: typeof proc) => {
      proc = p;
    },
  };
  const logger: CertPinLogger = (line) => {
    logs.push(line);
  };
  installCertPinningAt(ses as unknown as Parameters<typeof installCertPinningAt>[0], caPath, logger);
  return (r: FakeRequest): number | undefined => {
    if (!proc) throw new Error("verify proc not installed");
    let result: number | undefined;
    proc(r, (n) => {
      result = n;
    });
    return result;
  };
}
test("FR-014: injected logger receives the reject line with the reason code", (t) => {
  const { caPath, cleanup } = withCa(PINNED_CA_PEM);
  t.after(cleanup);
  const logs: string[] = [];
  const invoke = harness(caPath, logs);

  assert.equal(invoke(req({ host: "bad.example", issuer: OTHER_CA_PEM })), -2);
  assert.ok(
    logs.some(
      (line) => line.startsWith("[certpin] reject host=bad.example reason=issuer-mismatch") && line.includes("leafFp="),
    ),
    `expected the evidence reject line in injected logger; got ${JSON.stringify(logs)}`,
  );
  // Every certpin diagnostic, not only rejects, uses the injected sink, so
  // production wiring (Backend.writeLog -> engine.log) captures all of them.
  assert.ok(
    logs.some((line) => line.startsWith("[certpin] pinned proxy ca")),
    `pinned-CA line missing from injected logger; got ${JSON.stringify(logs)}`,
  );
});

test("accepts a leaf whose issuer is DER-identical to the pinned CA", (t) => {
  const { caPath, cleanup } = withCa(PINNED_CA_PEM);
  t.after(cleanup);
  const logs: string[] = [];
  const invoke = harness(caPath, logs);

  // Chromium's verdict is deliberately NOT OK: a proxy-MITM leaf is expected
  // to fail public trust, so the pin match alone must accept (OR, not AND).
  assert.equal(invoke(req({ host: "captured.example", issuer: PINNED_CA_PEM })), 0);
  assert.ok(!logs.some((line) => line.startsWith("[certpin] reject host=")), `unexpected reject: ${JSON.stringify(logs)}`);
});

test("rejects with the documented reason codes", (t) => {
  const good = withCa(PINNED_CA_PEM);
  const missing = withCa(null);
  t.after(good.cleanup);
  t.after(missing.cleanup);

  const parseLogs: string[] = [];
  const parseInvoke = harness(good.caPath, parseLogs);
  assert.equal(parseInvoke(req({ host: "parse.example", issuer: "not a pem" })), -2);
  assert.ok(
    parseLogs.some((line) => line.startsWith("[certpin] reject host=parse.example reason=parse-error")),
    `parse-error line missing: ${JSON.stringify(parseLogs)}`,
  );

  const noCaLogs: string[] = [];
  const noCaInvoke = harness(missing.caPath, noCaLogs);
  assert.equal(noCaInvoke(req({ host: "noca.example", issuer: OTHER_CA_PEM })), -2);
  assert.ok(
    noCaLogs.some((line) => line.startsWith("[certpin] reject host=noca.example reason=no-ca")),
    `no-ca line missing: ${JSON.stringify(noCaLogs)}`,
  );
  // FR-013: the second call retries (no cached failure) and still rejects.
  assert.equal(noCaInvoke(req({ host: "noca.example", issuer: OTHER_CA_PEM })), -2);
});
test("decideCertPin: OR semantics and every reason code", () => {
  const der = Buffer.from("pinned-ca-der", "utf8");
  const pinnedPem = `-----BEGIN CERTIFICATE-----\n${der.toString("base64")}\n-----END CERTIFICATE-----`;
  const ca: PinnedCa = { der, pem: pinnedPem, fingerprint256: "AA:BB" };

  // Pinned issuer with a failing Chromium verdict is still accepted.
  assert.deepEqual(decideCertPin(ca, undefined, pinnedPem, "net::ERR_CERT_AUTHORITY_INVALID"), {
    accept: true,
    reason: null,
  });
  assert.deepEqual(decideCertPin(ca, undefined, OTHER_CA_PEM, "net::ERR_CERT_AUTHORITY_INVALID"), {
    accept: false,
    reason: "issuer-mismatch",
  });
  assert.deepEqual(decideCertPin(ca, undefined, "garbage", "net::ERR_CERT_AUTHORITY_INVALID"), {
    accept: false,
    reason: "parse-error",
  });
  assert.deepEqual(decideCertPin(ca, "garbage", undefined, "net::ERR_CERT_AUTHORITY_INVALID"), {
    accept: false,
    reason: "issuer-mismatch",
  });
  assert.deepEqual(decideCertPin(undefined, pinnedPem, undefined, "net::ERR_CERT_AUTHORITY_INVALID"), {
    accept: false,
    reason: "no-ca",
  });
  // Passthrough: Chromium-OK is accepted even when the pin did not match.
  assert.deepEqual(decideCertPin(ca, undefined, OTHER_CA_PEM, "OK"), { accept: true, reason: null });
  assert.deepEqual(decideCertPin(undefined, pinnedPem, undefined, "OK"), { accept: true, reason: null });
  // Defensive fallback kept for the no-specific-reason case.
  assert.equal(finalRejectReason(null), "verify-failed");
});

// The 0.1.0-beta.1 browser failure: Electron 45 may not surface the served
// chain through issuerCert, so the byte-equality path missed leaves the pinned
// CA genuinely signed. Signature verification accepts them regardless.
test("accepts a leaf signed by the pinned CA even when issuerCert is useless", (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "virusai-certpin-sig-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const key = path.join(dir, "ca.key");
  const caPem = path.join(dir, "ca.pem");
  const leafPem = path.join(dir, "leaf.pem");
  try {
    execFileSync("openssl", ["genrsa", "-out", key, "2048"], { stdio: "ignore" });
    execFileSync(
      "openssl",
      ["req", "-x509", "-new", "-key", key, "-days", "30", "-subj", "/CN=VerifyCA", "-out", caPem],
      { stdio: "ignore" },
    );
    execFileSync(
      "openssl",
      [
        "req", "-new", "-subj", "/CN=verify.example",
        "-key", key, "-out", path.join(dir, "leaf.csr"),
      ],
      { stdio: "ignore" },
    );
    // The leaf is signed by the CA but re-signed serial/der differ from the CA.
    execFileSync(
      "openssl",
      ["x509", "-req", "-in", path.join(dir, "leaf.csr"), "-CA", caPem, "-CAkey", key,
        "-CAcreateserial", "-days", "30", "-out", leafPem],
      { stdio: "ignore" },
    );
  } catch {
    t.skip("openssl CLI unavailable on this host");
    return;
  }

  const { caPath, cleanup } = withCa(fs.readFileSync(caPem, "utf8"));
  t.after(cleanup);
  const logs: string[] = [];
  const invoke = harness(caPath, logs);

  const leaf = fs.readFileSync(leafPem, "utf8");
  // Electron's quirk, simulated: issuerCert reports garbage, Chromium verdict
  // is not OK — the signature path must still accept the genuinely-pinned leaf.
  assert.equal(
    invoke(req({ host: "sig.example", leaf, issuer: OTHER_CA_PEM })),
    0,
    "a leaf signed by the pinned CA must be accepted without a usable issuerCert",
  );
  assert.ok(!logs.some((line) => line.startsWith("[certpin] reject host=sig.example")), `unexpected reject: ${JSON.stringify(logs)}`);
});

test("rejection registry: TTL expiry and LRU cap", (t) => {
  const { caPath, cleanup } = withCa(PINNED_CA_PEM);
  t.after(cleanup);
  const realNow = Date.now;
  let now = 1_000;
  Date.now = () => now;
  t.after(() => {
    Date.now = realNow;
  });

  const invoke = harness(caPath, []);
  invoke(req({ host: "ttl.example", issuer: OTHER_CA_PEM }));
  assert.equal(lastCertReject("TTL.example")?.reason, "issuer-mismatch");
  now += 30_001;
  assert.equal(lastCertReject("ttl.example"), undefined, "entry must expire after the TTL");

  for (let i = 0; i < 33; i++) {
    invoke(req({ host: `h${i}.example`, issuer: OTHER_CA_PEM }));
  }
  assert.equal(lastCertReject("h0.example"), undefined, "oldest entry must be evicted at the LRU cap");
  assert.ok(lastCertReject("h32.example"), "newest entry must survive");
});
