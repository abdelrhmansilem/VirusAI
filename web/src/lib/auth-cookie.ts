// Shared auth-cookie contract. Kept free of any `location`/`window` reference at
// module scope because proxy.ts imports this on the server side.
//
// Browsers only accept a `__Host-` prefixed cookie when it is Secure, has
// Path=/, and carries no Domain attribute. Plain-HTTP LAN dev cannot set Secure,
// so it keeps the legacy name; HTTPS uses the hardened __Host- name. This file is
// environment-free: callers decide `secure` from their own context.
//
// The Go backend (server/auth.go) now sets the auth cookie server-side as HttpOnly
// on login/init and clears it on logout; JavaScript never writes it. These names
// and helpers are kept so proxy.ts can recognise the cookie on the server side.

export const AUTH_COOKIE_SECURE = "__Host-virusai_token";
export const AUTH_COOKIE_LEGACY = "virusai_token";

export function authCookieName(secure: boolean): string {
  return secure ? AUTH_COOKIE_SECURE : AUTH_COOKIE_LEGACY;
}

export function authCookieNames(): string[] {
  return [AUTH_COOKIE_SECURE, AUTH_COOKIE_LEGACY];
}

export function authCookieAttributes(secure: boolean, maxAge: number): string {
  return `path=/; max-age=${maxAge}; SameSite=Strict${secure ? "; Secure" : ""}`;
}
