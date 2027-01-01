/**
 * Proxy attribution for the browser pane.
 *
 * Chromium cannot be handed proxy credentials in the proxy rules: a rule that
 * carries userinfo (`http://virusai-pace:<taskID>@127.0.0.1:8791`) is rejected
 * outright, and the session then blocks every request with ERR_BLOCKED_BY_CLIENT
 * without ever opening a connection to the proxy (measured, Chrome 159, T003).
 * Chromium only sends `Proxy-Authorization` in answer to a `407 Proxy
 * Authentication Required` challenge, and it asks its embedder for the
 * credentials: that is Electron's `app.on('login')` event with
 * `authInfo.isProxy`.
 *
 * So the engine's proxy challenges, and this module answers with the same pace
 * marker the rest of the product uses (`virusai-pace` / task id, see
 * `egress.MarkProxyURL`). The marker is the only attribution the scope gate
 * accepts; when no task is selected this module answers nothing and the
 * challenge goes unanswered, which leaves the request un-attributed and refused.
 */

/** Proxy user of the pace marker; matches `egress.PaceUser` in the engine. */
export const PACE_USER = "virusai-pace";

/** What the browser session is currently pointed at. */
export interface ProxyAttribution {
  enabled: boolean;
  port: number;
  taskId: string;
}

/** The subset of Electron's `authInfo` this decision needs. */
export interface ProxyAuthChallenge {
  isProxy: boolean;
  scheme: string;
  host: string;
  port: number;
}

const LOOPBACK = new Set(["127.0.0.1", "localhost", "::1", "[::1]"]);

let current: ProxyAttribution = { enabled: false, port: 0, taskId: "" };

/** Record the session's proxy target. Called by BrowserTabs.setProxy. */
export function setProxyAttribution(next: ProxyAttribution): void {
  current = { enabled: next.enabled, port: next.port, taskId: next.taskId.trim() };
}

/** The attribution currently in force (copy, for tests and logging). */
export function proxyAttribution(): ProxyAttribution {
  return { ...current };
}

/**
 * Decide the credentials for a proxy authentication challenge.
 *
 * Returns null when the challenge is not for our recording proxy, when the pane
 * is not proxied, or when no task is attributed: the caller then leaves the
 * default (cancel) in place, so an un-attributed browser cannot borrow another
 * session's identity or fall back to the active task.
 */
export function proxyCredentials(
  challenge: ProxyAuthChallenge | undefined | null,
): { username: string; password: string } | null {
  if (!challenge || !challenge.isProxy) return null;
  if (!current.enabled || !current.taskId) return null;
  if (challenge.port !== current.port) return null;
  if (!LOOPBACK.has((challenge.host || "").trim().toLowerCase())) return null;
  if (challenge.scheme && challenge.scheme.trim().toLowerCase() !== "basic") return null;
  return { username: PACE_USER, password: current.taskId };
}

/**
 * The proxy rule the session is pointed at: no userinfo, ever. `<-loopback>`
 * keeps loopback targets proxied instead of silently bypassed.
 */
export function proxyRules(port: number): string {
  return `http://127.0.0.1:${port}`;
}
