/**
 * Phase 014 T-04 — loopback bridge client for the Electron main process.
 *
 * The engine mints a per-run token into <dataDir>/bridge.json (mode 0600).
 * Only the main process reads it — it is never sent to the renderer over IPC
 * and never logged. This module dials the engine's loopback WebSocket with the
 * token as `Authorization: Bearer <token>` and exposes an op-handler registry
 * for the browser CDP layer (T-05) to implement. No browser op lives here.
 *
 * There is deliberately no reconnect: if the socket drops, in-flight requests
 * fail immediately with a typed `desktop_unavailable` error so the agent sees
 * one real error instead of a missing tool or a hang.
 *
 * No third-party WS library is used (the desktop has none). A small, masked
 * RFC-6455 client is implemented over the raw upgrade socket.
 */

import crypto from "node:crypto";
import fs from "node:fs/promises";
import http from "node:http";
import type { Socket } from "node:net";
import path from "node:path";

export interface BridgeRequest {
  id: string;
  op: string;
  args: unknown;
}

export type BridgeResponse =
  | { id: string; ok: true; result: unknown }
  | { id: string; ok: false; error: { code: string; message: string } };

export type OpHandler = (req: BridgeRequest) => BridgeResponse | Promise<BridgeResponse>;

/** Typed fail-fast error. Its code matches the engine's `desktop_unavailable`. */
export class BridgeUnavailableError extends Error {
  readonly code = "desktop_unavailable";
  constructor(message = "desktop runtime is not connected") {
    super(message);
    this.name = "BridgeUnavailableError";
  }
}

export interface DesktopBridge {
  readonly connected: boolean;
  /** Register a handler for an op. Returns an unregister function. */
  registerOpHandler(op: string, handler: OpHandler): () => void;
  /** Notified when the socket drops with in-flight requests outstanding. */
  onUnavailable(cb: (err: BridgeUnavailableError) => void): () => void;
  /** Close the socket. No reconnect is attempted afterwards. */
  close(): void;
}

export interface BridgeOptions {
  dataDir: string;
  enginePort: number;
  /** Defaults to 127.0.0.1. Loopback only — never accept a remote engine. */
  host?: string;
}

/** Read the run token from <dataDir>/bridge.json. Never logged or returned to IPC. */
async function readBridgeToken(dataDir: string): Promise<string> {
  const file = path.join(dataDir, "bridge.json");
  const raw = await fs.readFile(file, "utf8");
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error("bridge.json is not valid JSON");
  }
  const token = (parsed as { token?: unknown } | null)?.token;
  if (typeof token !== "string" || token.length === 0) {
    throw new Error("bridge.json has no token");
  }
  // Defence in depth: once the main process holds the token, remove the file.
  // The renderer's workspace root can fall back to the userData dir, and a
  // one-run token has no use after this handshake. The engine's shutdown
  // removal (RemoveBridgeTokenFile) treats an already-missing file as a no-op.
  await fs.unlink(file).catch(() => undefined);
  return token;
}

/** Minimal RFC-6455 client: masked client frames, unmasked server frames. */
class WsTransport {
  private socket: Socket | null = null;
  private buf = Buffer.alloc(0);
  private fragChunks: Buffer[] = [];
  private fragmenting = false;
  private closed = false;

  onMessage?: (text: string) => void;
  onClose?: () => void;

  constructor(
    private readonly opts: {
      host: string;
      port: number;
      path: string;
      token: string;
    },
  ) {}

  async open(): Promise<void> {
    const key = crypto.randomBytes(16).toString("base64");
    const req = http.request({
      host: this.opts.host,
      port: this.opts.port,
      method: "GET",
      path: this.opts.path,
      headers: {
        Host: `${this.opts.host}:${this.opts.port}`,
        Connection: "Upgrade",
        Upgrade: "websocket",
        "Sec-WebSocket-Key": key,
        "Sec-WebSocket-Version": "13",
        Authorization: `Bearer ${this.opts.token}`,
      },
    });

    await new Promise<void>((resolve, reject) => {
      const fail = (err: Error) => {
        req.destroy();
        reject(err);
      };
      req.once("error", fail);
      req.once("upgrade", (res, socket, head) => {
        req.off("error", fail);
        if (res.statusCode !== 101) {
          socket.destroy();
          reject(new Error(`bridge handshake rejected (HTTP ${res.statusCode})`));
          return;
        }
        const expected = crypto
          .createHash("sha1")
          .update(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")
          .digest("base64");
        const got = res.headers["sec-websocket-accept"];
        if (typeof got !== "string" || got !== expected) {
          socket.destroy();
          reject(new Error("bridge handshake: bad Sec-WebSocket-Accept"));
          return;
        }
        this.socket = socket as Socket;
        this.socket.setNoDelay(true);
        this.socket.on("data", (chunk: Buffer) => this.onData(chunk));
        this.socket.on("close", () => this.handleClose());
        this.socket.on("error", () => this.handleClose());
        this.socket.on("end", () => this.handleClose());
        if (head.length > 0) this.onData(head);
        resolve();
      });
      req.end();
    });
  }

  send(text: string): boolean {
    return this.sendFrame(0x1, Buffer.from(text, "utf8"));
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    const s = this.socket;
    this.socket = null;
    if (s && !s.destroyed) {
      try {
        s.write(Buffer.from([0x88, 0x00])); // close frame, no payload
      } catch {
        /* best effort */
      }
      s.destroy();
    }
    this.onClose?.();
  }

  private handleClose(): void {
    if (this.closed) return;
    this.closed = true;
    this.socket = null;
    this.onClose?.();
  }

  private sendFrame(opcode: number, payload: Buffer): boolean {
    const s = this.socket;
    if (!s || this.closed || s.destroyed) return false;
    const mask = crypto.randomBytes(4);
    let header: Buffer;
    if (payload.length < 126) {
      header = Buffer.allocUnsafe(2);
      header[1] = 0x80 | payload.length;
    } else if (payload.length <= 0xffff) {
      header = Buffer.allocUnsafe(4);
      header[1] = 0x80 | 126;
      header.writeUInt16BE(payload.length, 2);
    } else {
      header = Buffer.allocUnsafe(10);
      header[1] = 0x80 | 127;
      header.writeBigUInt64BE(BigInt(payload.length), 2);
    }
    header[0] = 0x80 | opcode; // FIN + opcode; client frames are always final
    const masked = Buffer.allocUnsafe(payload.length);
    for (let i = 0; i < payload.length; i++) masked[i] = payload[i] ^ mask[i & 3];
    s.write(Buffer.concat([header, mask, masked]));
    return true;
  }

  private onData(chunk: Buffer): void {
    this.buf = Buffer.concat([this.buf, chunk]);
    while (true) {
      if (this.buf.length < 2) return;
      const b0 = this.buf[0];
      const b1 = this.buf[1];
      const fin = (b0 & 0x80) !== 0;
      const opcode = b0 & 0x0f;
      const isMasked = (b1 & 0x80) !== 0;
      let len = b1 & 0x7f;
      let off = 2;
      if (len === 126) {
        if (this.buf.length < off + 2) return;
        len = this.buf.readUInt16BE(off);
        off += 2;
      } else if (len === 127) {
        if (this.buf.length < off + 8) return;
        const big = this.buf.readBigUInt64BE(off);
        if (big > BigInt(Number.MAX_SAFE_INTEGER)) {
          this.close();
          return;
        }
        len = Number(big);
        off += 8;
      }
      let mask: Buffer | null = null;
      if (isMasked) {
        if (this.buf.length < off + 4) return;
        mask = this.buf.subarray(off, off + 4);
        off += 4;
      }
      if (this.buf.length < off + len) return;
      const payload = Buffer.from(this.buf.subarray(off, off + len));
      this.buf = this.buf.subarray(off + len);
      if (mask) {
        for (let i = 0; i < payload.length; i++) payload[i] ^= mask[i & 3];
      }

      if (opcode === 0x8) {
        this.close();
        return;
      }
      if (opcode === 0x9) {
        this.sendFrame(0xa, payload); // pong
        continue;
      }
      if (opcode === 0xa) continue;

      if (opcode === 0x1) {
        this.fragmenting = true;
        this.fragChunks = [];
      }
      if (opcode === 0x1 || opcode === 0x0) {
        if (!this.fragmenting) continue;
        this.fragChunks.push(payload);
        if (fin) {
          const text = Buffer.concat(this.fragChunks).toString("utf8");
          this.fragmenting = false;
          this.fragChunks = [];
          this.onMessage?.(text);
        }
      }
    }
  }
}

/**
 * Connect to the engine's desktop bridge. Reads the token from disk in the
 * main process, dials loopback only, and returns the op registry to T-05.
 */
export async function connectDesktopBridge(opts: BridgeOptions): Promise<DesktopBridge> {
  const token = await readBridgeToken(opts.dataDir);
  const transport = new WsTransport({
    host: opts.host ?? "127.0.0.1",
    port: opts.enginePort,
    path: "/api/desktop-bridge",
    token,
  });

  const handlers = new Map<string, OpHandler>();
  const inFlight = new Set<Promise<void>>();
  let closed = false;
  let unavailableCb: ((err: BridgeUnavailableError) => void) | undefined;

  const failInFlight = () => {
    if (closed) return;
    closed = true;
    unavailableCb?.(new BridgeUnavailableError());
  };

  transport.onClose = failInFlight;
  transport.onMessage = (text) => {
    let req: BridgeRequest;
    try {
      req = JSON.parse(text) as BridgeRequest;
    } catch {
      return; // ignore malformed frames, never echo their contents
    }
    if (!req || typeof req.id !== "string" || typeof req.op !== "string") return;

    const handler = handlers.get(req.op);
    const task = (async (): Promise<void> => {
      let resp: BridgeResponse;
      if (!handler) {
        resp = {
          id: req.id,
          ok: false,
          error: { code: "unknown_op", message: `no handler registered for op ${req.op}` },
        };
      } else {
        try {
          resp = await handler(req);
          if (!resp || resp.id !== req.id) {
            resp = {
              id: req.id,
              ok: false,
              error: { code: "bad_response", message: "handler returned a malformed response" },
            };
          }
        } catch (err) {
          resp = {
            id: req.id,
            ok: false,
            error: {
              code: "handler_error",
              message: err instanceof Error ? err.message : String(err),
            },
          };
        }
      }
      if (closed) throw new BridgeUnavailableError();
      if (!transport.send(JSON.stringify(resp))) throw new BridgeUnavailableError();
    })();
    inFlight.add(task);
    void task
      .catch((err: unknown) => {
        if (err instanceof BridgeUnavailableError) unavailableCb?.(err);
      })
      .finally(() => inFlight.delete(task));
  };

  await transport.open();

  return {
    get connected() {
      return !closed;
    },
    registerOpHandler(op, handler) {
      handlers.set(op, handler);
      return () => {
        if (handlers.get(op) === handler) handlers.delete(op);
      };
    },
    onUnavailable(cb) {
      unavailableCb = cb;
      return () => {
        if (unavailableCb === cb) unavailableCb = undefined;
      };
    },
    close() {
      closed = true;
      transport.close();
    },
  };
}
