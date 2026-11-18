import net from "node:net";

/**
 * Checks whether a loopback port is available to bind.
 */
export async function isPortAvailable(port: number, host = "127.0.0.1"): Promise<boolean> {
  return new Promise((resolve) => {
    const server = net.createServer();
    server.unref();
    server.once("error", () => {
      resolve(false);
    });
    server.once("listening", () => {
      server.close(() => resolve(true));
    });
    server.listen(port, host);
  });
}

/**
 * Probes whether a port is already serving an active VirusAI engine.
 */
export async function isEnginePort(port: number): Promise<boolean> {
  try {
    const res = await fetch(`http://127.0.0.1:${port}/api/health`, {
      signal: AbortSignal.timeout(800),
    });
    return res.ok;
  } catch {
    return false;
  }
}

/**
 * Resolves an available port for the VirusAI backend, adopting an existing healthy engine
 * if already present, or locating the next free port.
 */
export async function resolveBackendPort(defaultPort = 8790): Promise<number> {
  if (await isEnginePort(8790)) {
    return 8790;
  }
  if (defaultPort !== 8790 && await isEnginePort(defaultPort)) {
    return defaultPort;
  }
  if (await isPortAvailable(8790)) {
    return 8790;
  }
  if (defaultPort !== 8790 && await isPortAvailable(defaultPort)) {
    return defaultPort;
  }
  for (let p = 8790 + 1; p < 8790 + 100; p++) {
    if (await isPortAvailable(p)) {
      return p;
    }
  }
  return 8790;
}

/**
 * Resolves an available port for proxy or PostgreSQL, skipping excluded ports and busy sockets.
 */
export async function resolvePort(defaultPort: number, excludePorts: number[] = []): Promise<number> {
  let port = defaultPort;
  while (excludePorts.includes(port) || !(await isPortAvailable(port))) {
    port++;
    if (port > defaultPort + 100) break;
  }
  return port;
}
