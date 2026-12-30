import { test } from "node:test";
import assert from "node:assert/strict";
import net from "node:net";
import http from "node:http";
import { isEnginePort, isPortAvailable, resolvePort } from "../src/main/portfinder";

function listen(server: net.Server | http.Server): Promise<number> {
  return new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      if (address && typeof address === "object") resolve(address.port);
      else reject(new Error("no port"));
    });
  });
}

test("a bound port is not available, and is again once it is closed", async () => {
  const server = net.createServer();
  const port = await listen(server);
  assert.equal(await isPortAvailable(port), false);
  await new Promise<void>((resolve) => server.close(() => resolve()));
  assert.equal(await isPortAvailable(port), true);
});

test("only a healthy VirusAI engine answers isEnginePort", async () => {
  // T041's dialog is only skipped when the port really is an engine; anything
  // else must fall through to the conflict dialog rather than be adopted.
  const healthy = http.createServer((req, res) => {
    if (req.url === "/api/health") {
      res.writeHead(200, { "content-type": "application/json" });
      res.end('{"ok":true}');
      return;
    }
    res.writeHead(404).end();
  });
  const healthyPort = await listen(healthy);
  assert.equal(await isEnginePort(healthyPort), true);
  await new Promise<void>((resolve) => healthy.close(() => resolve()));

  const sick = http.createServer((_req, res) => res.writeHead(503).end());
  const sickPort = await listen(sick);
  assert.equal(await isEnginePort(sickPort), false);
  await new Promise<void>((resolve) => sick.close(() => resolve()));

  assert.equal(await isEnginePort(healthyPort), false, "a closed port is not an engine");
});

test("resolvePort never returns an excluded or busy port", async () => {
  const busy = net.createServer();
  const busyPort = await listen(busy);
  const excluded = busyPort + 1;
  const chosen = await resolvePort(busyPort, [excluded]);
  try {
    assert.notEqual(chosen, busyPort, "returned the busy port");
    assert.notEqual(chosen, excluded, "returned an excluded port");
    assert.equal(await isPortAvailable(chosen), true, "returned a port that is not free");
  } finally {
    await new Promise<void>((resolve) => busy.close(() => resolve()));
  }
});
