/**
 * Session tokens in the desktop shell.
 *
 * The engine prints a one-time setup token until an admin password exists, and
 * afterwards a one-time desktop session token per launch. Both are credentials:
 * the shell consumes them from memory, and they must never reach the persistent
 * log, which is the file an operator attaches to a bug report.
 *
 * These live here, exported, so the rules are testable without spawning the
 * engine: redaction is a string function and the auto-login decision is a
 * two-input predicate.
 */

/** Matches either token as the engine prints it, keeping the label. */
const TOKEN_PATTERNS = [
  /(Setup token for the \/setup page:\s*)[A-Za-z0-9]+/g,
  /(Desktop session token for the local shell:\s*)[A-Za-z0-9]+/g,
];

/** Replace any session token in a log line with `<redacted>`. */
export function redactTokens(line: string): string {
  let out = line;
  for (const pattern of TOKEN_PATTERNS) {
    out = out.replace(pattern, (_match, prefix: string) => `${prefix}<redacted>`);
  }
  return out;
}

/**
 * Whether this launch may sign the shell in with the engine's desktop session
 * token. Auto-login is opt-in: a cold start on a machine with no explicit
 * "keep me signed in" choice must show the login form, so a missing or false
 * setting wins over the presence of a token.
 */
export function shouldUseDesktopSession(autoLogin: boolean | undefined, token: string | undefined): boolean {
  return autoLogin === true && Boolean(token && token.trim());
}
