import { test } from "node:test";
import assert from "node:assert/strict";
import {
  PACE_USER,
  proxyAttribution,
  proxyCredentials,
  proxyRules,
  setProxyAttribution,
} from "../src/main/proxy-auth";

const proxyChallenge = (over: Record<string, unknown> = {}) => ({
  isProxy: true,
  scheme: "basic",
  host: "127.0.0.1",
  port: 8791,
  ...over,
});

test("the proxy rule never carries userinfo", () => {
  // A rule with credentials is rejected by Chromium outright: the session then
  // blocks every request without contacting the proxy (T003).
  assert.equal(proxyRules(8791), "http://127.0.0.1:8791");
  assert.ok(!proxyRules(8791).includes("@"));
  assert.ok(!proxyRules(8791).includes(PACE_USER));
});

test("no task attributed: the challenge is left unanswered", () => {
  setProxyAttribution({ enabled: false, port: 0, taskId: "" });
  assert.equal(proxyCredentials(proxyChallenge()), null);

  // Proxied but with an empty task id: still nothing to answer with, so the
  // request stays un-attributed and the gate refuses it.
  setProxyAttribution({ enabled: true, port: 8791, taskId: "   " });
  assert.equal(proxyCredentials(proxyChallenge()), null);
});

test("an attributed session answers with the pace marker", () => {
  setProxyAttribution({ enabled: true, port: 8791, taskId: "task-42" });
  assert.deepEqual(proxyCredentials(proxyChallenge()), {
    username: PACE_USER,
    password: "task-42",
  });
  assert.deepEqual(proxyCredentials(proxyChallenge({ host: "localhost" })), {
    username: PACE_USER,
    password: "task-42",
  });
});

test("only our own proxy is answered", () => {
  setProxyAttribution({ enabled: true, port: 8791, taskId: "task-42" });
  // A different port, a remote host, an origin (not proxy) challenge or a
  // non-Basic scheme must never receive the marker.
  assert.equal(proxyCredentials(proxyChallenge({ port: 8080 })), null);
  assert.equal(proxyCredentials(proxyChallenge({ host: "proxy.example.com" })), null);
  assert.equal(proxyCredentials(proxyChallenge({ isProxy: false })), null);
  assert.equal(proxyCredentials(proxyChallenge({ scheme: "negotiate" })), null);
  assert.equal(proxyCredentials(undefined), null);
});

test("turning the proxy off forgets the attribution", () => {
  setProxyAttribution({ enabled: true, port: 8791, taskId: "task-42" });
  setProxyAttribution({ enabled: false, port: 0, taskId: "" });
  assert.deepEqual(proxyAttribution(), { enabled: false, port: 0, taskId: "" });
  assert.equal(proxyCredentials(proxyChallenge()), null);
});
