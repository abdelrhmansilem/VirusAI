"use client";

import { useEffect, useState } from "react";

import { auth, type CurrentUser } from "@/lib/auth";
import { MOCK } from "@/lib/mock/enabled";

const FALLBACK: CurrentUser = {
  id: "1",
  name: "VirusAI",
  username: "operator",
  email: "",
  avatar: "",
  role: "operator",
};

export function useCurrentUser(): CurrentUser {
  // Immediate fallback from the in-memory token while the authoritative /me fetch resolves.
  const [user, setUser] = useState<CurrentUser>(() => auth.getCurrentUser() ?? FALLBACK);

  useEffect(() => {
    if (MOCK) return; // no backend in demo mode; the in-memory parse is the only source
    void fetch("/api/auth/me", { credentials: "same-origin" })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { user?: Partial<CurrentUser> } | null) => {
        if (data?.user) setUser({ ...FALLBACK, ...data.user });
      })
      .catch(() => undefined);
  }, []);

  return user;
}
