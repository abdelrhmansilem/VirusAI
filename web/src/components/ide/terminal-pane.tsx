"use client";

import * as React from "react";
import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";

const THEME = {
  background: "#0B0B0C",
  foreground: "#e6edf3",
  cursor: "#C8102E",
  selectionBackground: "#C8102E40",
  black: "#0B0B0C",
  red: "#C8102E",
  green: "#3fb950",
  yellow: "#d29922",
  blue: "#7c9cff",
  magenta: "#bc8cff",
  cyan: "#39c5cf",
  white: "#e6edf3",
};

export interface TerminalHandle {
  reconnect(): void;
}

interface Props {
  profile: string;
  /** Called once when the shell process ends, so the tab can show it. */
  onExit?: () => void;
  /** Command to execute in the terminal session */
  pendingCommand?: string;
  onCommandExecuted?: () => void;
}

/**
 * xterm.js bound to the engine's /api/pty websocket.
 *
 * The shell is started by the Go backend, not by Electron: that keeps the
 * terminal available in the plain web UI too, and means the Windows build needs
 * no native node module at all.
 */
export function TerminalView({ profile, onExit, pendingCommand, onCommandExecuted }: Props) {
  const hostRef = React.useRef<HTMLDivElement | null>(null);
  const wsRef = React.useRef<WebSocket | null>(null);
  const [status, setStatus] = React.useState<"connecting" | "open" | "closed" | "error">("connecting");
  const [nonce, setNonce] = React.useState(0);
  const [message, setMessage] = React.useState("");

  React.useEffect(() => {
    if (!pendingCommand) return;
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(new TextEncoder().encode(pendingCommand + "\r\n"));
      onCommandExecuted?.();
    }
  }, [pendingCommand, onCommandExecuted]);

  React.useEffect(() => {
    const host = hostRef.current;
    if (!host) return;

    const term = new Terminal({
      fontFamily: 'ui-monospace, "JetBrains Mono", "Cascadia Code", Consolas, monospace',
      fontSize: 13,
      lineHeight: 1.25,
      cursorBlink: true,
      scrollback: 8000,
      allowProposedApi: true,
      theme: THEME,
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(host);

    const safeFit = () => {
      try {
        fit.fit();
      } catch {
        // the pane can be zero-sized while a split is dragging
      }
    };
    safeFit();

    const proto = window.location.protocol === "https:" ? "wss" : "ws";
    const url =
      `${proto}://${window.location.host}/api/pty` +
      `?profile=${encodeURIComponent(profile)}&cols=${term.cols}&rows=${term.rows}`;

    let closed = false;
    let ws: WebSocket;
    try {
      ws = new WebSocket(url);
      wsRef.current = ws;
    } catch (err) {
      setStatus("error");
      setMessage(String(err));
      return () => term.dispose();
    }
    ws.binaryType = "arraybuffer";
    setStatus("connecting");

    ws.onopen = () => {
      setStatus("open");
      safeFit();
      // Nudge the shell so the prompt renders at the fitted size.
      ws.send(JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }));
    };

    ws.onmessage = (event) => {
      if (typeof event.data === "string") {
        try {
          const control = JSON.parse(event.data) as { type?: string; error?: string };
          if (control.type === "error" && control.error) {
            setStatus("error");
            setMessage(control.error);
            term.writeln(`\r\n\x1b[31m${control.error}\x1b[0m`);
          }
        } catch {
          term.write(event.data);
        }
        return;
      }
      term.write(new Uint8Array(event.data as ArrayBuffer));
    };

    ws.onerror = () => {
      setStatus("error");
      setMessage("websocket error — is the engine still running?");
    };

    ws.onclose = () => {
      closed = true;
      setStatus("closed");
      term.writeln("\r\n\x1b[90m[session ended]\x1b[0m");
      onExit?.();
    };

    const dataSub = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(data));
    });

    const resizeSub = term.onResize(({ cols, rows }) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: "resize", cols, rows }));
    });

    const observer = new ResizeObserver(() => safeFit());
    observer.observe(host);

    return () => {
      observer.disconnect();
      resizeSub.dispose();
      dataSub.dispose();
      if (!closed && ws.readyState <= WebSocket.OPEN) ws.close();
      term.dispose();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [profile, nonce]);

  return (
    <div className="relative h-full w-full overflow-hidden bg-[#0B0B0C]">
      <div ref={hostRef} className="h-full w-full px-1 py-1" />
      {status !== "open" ? (
        <div className="absolute inset-x-0 bottom-0 flex items-center justify-between gap-2 border-t border-white/10 bg-black/70 px-3 py-1 text-[11px] text-zinc-400">
          <span>
            {status === "connecting" ? "opening shell…" : status === "closed" ? "session ended" : message}
          </span>
          {status !== "connecting" ? (
            <button
              className="rounded border border-white/15 px-2 py-0.5 text-[11px] text-zinc-200 hover:bg-white/10"
              onClick={() => setNonce((n) => n + 1)}
              type="button"
            >
              reconnect
            </button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
