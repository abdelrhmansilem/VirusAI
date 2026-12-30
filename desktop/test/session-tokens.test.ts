import { test } from "node:test";
import assert from "node:assert/strict";
import { redactTokens, shouldUseDesktopSession } from "../src/main/session-tokens";

test("both session tokens are redacted and their labels survive", () => {
  const setup = "Setup token for the /setup page: AbC123xyz";
  const desktop = "Desktop session token for the local shell: ZyX987wvu";
  assert.equal(redactTokens(setup), "Setup token for the /setup page: <redacted>");
  assert.equal(redactTokens(desktop), "Desktop session token for the local shell: <redacted>");
  // The label is what makes the line useful in a bug report.
  assert.ok(redactTokens(setup).includes("/setup page"));
  assert.ok(!redactTokens(desktop).includes("ZyX987wvu"));
});

test("redaction does not touch ordinary log lines", () => {
  for (const line of [
    "[desktop] engine healthy",
    "VirusAI 0.2.0-beta.1 engine listening on 127.0.0.1:8790",
    "[scope] denied example.com: host not in task scope",
  ]) {
    assert.equal(redactTokens(line), line);
  }
});

test("auto-login is opt-in and needs a token", () => {
  assert.equal(shouldUseDesktopSession(true, "tok"), true);
  assert.equal(shouldUseDesktopSession(false, "tok"), false);
  assert.equal(shouldUseDesktopSession(undefined, "tok"), false);
  assert.equal(shouldUseDesktopSession(true, ""), false);
  assert.equal(shouldUseDesktopSession(true, "   "), false);
  assert.equal(shouldUseDesktopSession(true, undefined), false);
});
