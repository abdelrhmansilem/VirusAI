import type { ExecutionBudgets, ScopeProfile, Settings } from "@/lib/types";

import { get, post, put } from "./core";

export const settingsApi = {
  // ---- app settings (runtime toggles) ----
  settings: () => get<Settings>(`/settings`),
  setSettings: (patch: Partial<Settings>) => put<Settings>(`/settings`, patch),
  noiseStatus: () => get<import("@/lib/types").NoiseStatus>(`/settings/noise`),
  // 024 T061: the execution budgets and one engagement's scope profile.
  budgets: () => get<ExecutionBudgets>(`/settings/budgets`),
  setBudgets: (patch: Partial<ExecutionBudgets>) => put<ExecutionBudgets>(`/settings/budgets`, patch),
  scopeProfile: (taskId: number) => get<ScopeProfile>(`/tasks/${taskId}/scope-profile`),
  setScopeProfile: (taskId: number, profile: ScopeProfile) =>
    put<ScopeProfile>(`/tasks/${taskId}/scope-profile`, profile),
  // Run a real "test" search with the given (or saved) config to verify it works.
  testWebSearch: (patch: {
    web_search_backend?: string;
    web_search_proxy?: string;
    brave_search_api_key?: string;
    tavily_search_api_key?: string;
  }) => post<{ ok: boolean; error?: string; count?: number; backend?: string }>(`/settings/web-search/test`, patch),
};
