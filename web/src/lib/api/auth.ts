import { auth } from "@/lib/auth";

import { get, post } from "./core";

export const authApi = {
  // ---- auth ----
  authStatus: () => get<{ initialized: boolean }>("/auth/status"),
  login: (username: string, password: string) => post<{ token: string }>("/auth/login", { username, password }),
  initPassword: (password: string, setupToken: string) =>
    post<{ token: string }>("/auth/init", { password, setup_token: setupToken }),
  changePassword: async (oldPassword: string, newPassword: string) => {
    const res = await post<{ ok: boolean; token?: string }>("/auth/change-password", {
      old_password: oldPassword,
      new_password: newPassword,
    });
    if (res?.token) {
      auth.setToken(res.token);
    }
    return res;
  },
};
