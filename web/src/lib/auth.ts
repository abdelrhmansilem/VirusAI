// The web client holds the JWT in memory only. The backend (server/auth.go) issues
// it as an HttpOnly cookie (virusai_token) that the browser sends automatically on
// same-origin requests, so no JavaScript-writeable cookie or browser storage is needed.
let memoryToken: string | null = null;

export interface CurrentUser {
  id: string;
  name: string;
  username: string;
  email: string;
  avatar: string;
  role: string;
}

export const auth = {
  getToken(): string | null {
    if (memoryToken) return memoryToken;
    return process.env.NODE_ENV !== "production" && process.env.NEXT_PUBLIC_MOCK === "1" ? "mock-demo" : null;
  },

  setToken(token: string): void {
    memoryToken = token;
  },

  saveToken(token: string): void {
    this.setToken(token);
  },

  clearToken(): void {
    memoryToken = null;
    // Clear the server-set HttpOnly cookie; JS cannot touch it directly.
    // Fire-and-forget: logout is best-effort and must never block the UI.
    if (typeof window !== "undefined") {
      void fetch("/api/auth/logout", { method: "POST", credentials: "same-origin" }).catch(() => undefined);
    }
  },

  // Parse the current user from the JWT payload's sub field; display only, no signature verification.
  // Used only as an immediate fallback until /api/auth/me returns the authoritative user.
  getCurrentUser(): CurrentUser | null {
    const token = this.getToken();
    if (!token) return null;
    try {
      const parts = token.split(".");
      if (parts.length !== 3) return null;
      // base64url → base64
      const payload = JSON.parse(atob(parts[1].replace(/-/g, "+").replace(/_/g, "/")));
      const username: string = payload.sub ?? "VirusAI";
      return { id: "1", name: username, username, email: "", avatar: "", role: "operator" };
    } catch {
      return null;
    }
  },
};
