import { app } from "electron";
import { ChildProcessWithoutNullStreams, spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { EventEmitter } from "node:events";
import type { Settings } from "./settings";

const sensitiveDesktopToken = /(Setup token for the \/setup page:\s*)[A-Za-z0-9]+|(Desktop session token for the local shell:\s*)[A-Za-z0-9]+/g;

export type BackendState = {
  running: boolean;
  starting: boolean;
  baseUrl: string;
  version: string;
  setupToken: string;
  desktopToken: string;
  lastError: string;
  restarts: number;
};

/**
 * Supervises the VirusAI engine process.
 *
 * The engine is the Go binary that serves both the JSON API and the embedded
 * UI. The desktop shell owns its lifetime: it starts it on launch, restarts it
 * after a crash, and kills it on quit.
 */
export class Backend extends EventEmitter {
  private child: ChildProcessWithoutNullStreams | null = null;
  private stopping = false;
  private restarts = 0;
  private restartTimer: NodeJS.Timeout | null = null;
  private readonly logRing: string[] = [];
  private state: BackendState = {
    running: false,
    starting: false,
    baseUrl: "",
    version: "",
    setupToken: "",
    desktopToken: "",
    lastError: "",
    restarts: 0,
  };

  constructor(private readonly settings: Settings) {
    super();
    this.state.baseUrl = `http://127.0.0.1:${settings.backendPort}`;
  }

  get baseUrl(): string {
    return this.state.baseUrl;
  }

  getState(): BackendState {
    return { ...this.state, setupToken: this.state.setupToken, desktopToken: this.state.desktopToken };
  }

  getLogs(): string[] {
    return [...this.logRing];
  }

  /**
   * Resolve the engine binary.
   *
   * Dev: repo-relative `virusai.exe` next to the desktop folder, or the path in
   * VIRUSAI_BACKEND. Packaged: an extraResource under resources/backend.
   */
  private binaryPath(): string {
    const env = process.env.VIRUSAI_BACKEND;
    if (env && fs.existsSync(env)) return env;

    // The engine is named for the platform it was built for. Accept either
    // name, preferring the host's own, so a Linux or macOS package does not
    // have to ship a file renamed to look like Windows (and vice versa).
    const names = process.platform === "win32" ? ["virusai.exe", "virusai"] : ["virusai", "virusai.exe"];
    const roots = [
      path.join(process.resourcesPath ?? "", "backend"),
      path.join(app.getAppPath(), "..", ".."),
      path.join(app.getAppPath(), ".."),
      app.getAppPath(),
    ];
    for (const root of roots) {
      for (const name of names) {
        const candidate = path.join(root, name);
        if (candidate && fs.existsSync(candidate)) return candidate;
      }
    }
    return "";
  }

  async start(): Promise<void> {
    if (this.child || this.state.starting) return;
    try {
      const res = await fetch(this.state.baseUrl + "/api/health", { signal: AbortSignal.timeout(1000) });
      if (res.ok) {
        this.state.running = true;
        this.pushLog("[desktop] engine already running on " + this.state.baseUrl);
        this.emit("state", this.getState());
        return;
      }
    } catch {}
    const bin = this.binaryPath();
    if (!bin) {
      this.fail("VirusAI engine binary not found (set VIRUSAI_BACKEND or build virusai.exe)");
      return;
    }

    const dataDir = path.join(app.getPath("userData"), "data");
    fs.mkdirSync(dataDir, { recursive: true });

    const keysDir = path.join(app.getPath("userData"), "keys");
    fs.mkdirSync(keysDir, { recursive: true });

    // Seed keys from binDir or repo root if they already exist
    const binDir = path.dirname(bin);
    for (const keyFile of ["secret.key", "jwt.key"]) {
      const dest = path.join(keysDir, keyFile);
      if (!fs.existsSync(dest)) {
        const candidates = [
          path.join(binDir, keyFile),
          path.join(app.getPath("userData"), keyFile),
          path.join(app.getAppPath(), "..", keyFile),
          path.join(app.getAppPath(), "..", "..", keyFile),
        ];
        for (const cand of candidates) {
          if (fs.existsSync(cand)) {
            try {
              fs.copyFileSync(cand, dest);
              break;
            } catch {}
          }
        }
      }
    }

    const args = [
      "-addr",
      `127.0.0.1:${this.settings.backendPort}`,
      "-proxy",
      `127.0.0.1:${this.settings.proxyPort}`,
      "-pg-port",
      String(this.settings.pgPort || 8792),
      "-data",
      dataDir,
    ];

    const env: NodeJS.ProcessEnv = {
      ...process.env,
      VIRUSAI_JWT_KEY_DIR: keysDir,
    };
    if (this.settings.pgDsn) env.VIRUSAI_PG_DSN = this.settings.pgDsn;

    this.state.starting = true;
    this.state.lastError = "";
    this.pushLog(`[desktop] starting engine: ${bin} ${args.join(" ")}`);

    const child = spawn(bin, args, {
      cwd: path.dirname(bin),
      env,
      windowsHide: true,
    });
    this.child = child;

    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (chunk: string) => this.ingest(chunk));
    child.stderr.on("data", (chunk: string) => this.ingest(chunk));

    child.on("error", (err) => this.fail(err.message));
    child.on("exit", (code, signal) => {
      this.child = null;
      this.state.running = false;
      if (this.stopping) return;
      this.pushLog(`[desktop] engine exited (code=${code} signal=${signal ?? "-"})`);
      this.scheduleRestart();
    });

    // The first launch runs initdb before the engine can answer anything: a
    // cold cluster takes ~45s on this machine, so 60s is not a product-grade
    // default. Later launches adopt the running cluster and answer in ~2s.
    const startupBudgetMs = 180_000;
    const ok = await this.waitHealthy(startupBudgetMs);
    this.state.starting = false;
    if (!ok) {
      this.fail(`engine did not become healthy in ${Math.round(startupBudgetMs / 1000)}s`);
      return;
    }
    this.state.running = true;
    this.restarts = 0;
    this.state.restarts = 0;
    this.pushLog("[desktop] engine healthy");
    this.emit("state", this.getState());
  }

  private scheduleRestart(): void {
    if (this.restartTimer) return;
    if (this.restarts >= 5) {
      this.fail("engine crashed 5 times; giving up");
      return;
    }
    const delay = Math.min(30_000, 1000 * 2 ** this.restarts);
    this.restarts += 1;
    this.state.restarts = this.restarts;
    this.pushLog(`[desktop] restarting engine in ${delay}ms (attempt ${this.restarts})`);
    this.restartTimer = setTimeout(() => {
      this.restartTimer = null;
      void this.start();
    }, delay);
  }

  async stop(): Promise<void> {
    this.stopping = true;
    if (this.restartTimer) {
      clearTimeout(this.restartTimer);
      this.restartTimer = null;
    }
    const child = this.child;
    if (!child) return;
    await new Promise<void>((resolve) => {
      const done = () => resolve();
      child.once("exit", done);
      try {
        child.kill();
      } catch {
        resolve();
      }
      setTimeout(done, 4000);
    });
    this.child = null;
    this.state.running = false;
  }

  async restart(): Promise<void> {
    this.stopping = true;
    await this.stop();
    this.stopping = false;
    this.restarts = 0;
    await this.start();
  }

  private ingest(chunk: string): void {
    for (const line of chunk.split(/\r?\n/)) {
      if (!line.trim()) continue;
      // The setup token is printed once per launch until an admin password is
      // set. Surfacing it here is what makes a first run possible without
      // reading the engine's stdout by hand.
      const m = /Setup token for the \/setup page:\s*([A-Za-z0-9]+)/.exec(line);
      if (m) {
        this.state.setupToken = m[1];
        this.emit("state", this.getState());
      }
      // Once the password exists the engine prints a one-time desktop session
      // token instead: consuming it signs the shell in without a login form.
      const d = /Desktop session token for the local shell:\s*([A-Za-z0-9]+)/.exec(line);
      if (d) {
        this.state.desktopToken = d[1];
        this.emit("state", this.getState());
      }
	  // Tokens are consumed from memory by the local shell. The persistent log
	  // must remain useful for diagnostics without becoming credential storage.
	  this.pushLog(line.replace(sensitiveDesktopToken, (_match, setupPrefix?: string, desktopPrefix?: string) => `${setupPrefix ?? desktopPrefix}<redacted>`));
    }
  }

  /**
   * Public log seam for main-process diagnostics (certpin) that must be
   * persisted in a packaged build, where there is no console to write to.
   */
  writeLog(line: string): void {
    this.pushLog(line);
  }

  private pushLog(line: string): void {
    this.logRing.push(line);
    if (this.logRing.length > 2000) this.logRing.shift();
    // Mirror to disk. A packaged app has no console, and this file is the only
    // place the first-run setup token and an engine crash are readable after
    // the window is already showing its splash.
    try {
      fs.appendFileSync(path.join(app.getPath("userData"), "engine.log"), line + "\n", "utf8");
    } catch {
      // a full or read-only disk must not take the engine supervisor down
    }
    this.emit("log", line);
  }

  private fail(message: string): void {
    this.state.starting = false;
    this.state.running = false;
    this.state.lastError = message;
    this.pushLog(`[desktop] ERROR ${message}`);
    this.emit("state", this.getState());
  }

  private async waitHealthy(timeoutMs: number): Promise<boolean> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      if (!this.child) return false;
      try {
        const res = await fetch(`${this.state.baseUrl}/api/health`, {
          signal: AbortSignal.timeout(1500),
        });
        if (res.ok) {
          const body = (await res.json()) as { version?: string };
          this.state.version = body.version ?? "";
          return true;
        }
      } catch {
        // not up yet
      }
      await new Promise((r) => setTimeout(r, 400));
    }
    return false;
  }
}
