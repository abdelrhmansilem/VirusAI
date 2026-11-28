import { MOCK } from "@/lib/mock/enabled";
import type { MemoryFact, Project, ProjectOverview, ProjectSession } from "@/lib/types";

import { arr, del, get, getToken, patch, post } from "./core";

// Result of DELETE /api/projects/{id}: deleted=true on success; on the 409 guard
// the body carries the real session/task counts the operator must confirm
// (015 FR-011, mirroring the confirm_sessions pattern).
export interface ProjectDeleteResult {
  deleted: boolean;
  session_count?: number;
  task_count?: number;
}

export const projectsApi = {
  // ---- Phase 004: Projects & Durable Memory ----
  projects: () => get<{ projects: Project[] }>("/projects").then((r) => arr(r.projects)),
  createProject: (input: { name: string; description?: string; workspace_root?: string }) =>
    post<{ project: Project }>("/projects", input).then((r) => r.project),
  activeProject: () => get<{ project: Project | null }>("/projects/active").then((r) => r.project),
  getProject: (id: number | string) => get<{ project: Project }>(`/projects/${id}`).then((r) => r.project),
  // 015 FR-009: one-call per-project dashboard snapshot (task/finding/session/asset counts).
  projectOverview: (id: number | string) => get<ProjectOverview>(`/projects/${id}/overview`),
  updateProject: (id: number | string, input: { name?: string; description?: string; workspace_root?: string }) =>
    patch<{ project: Project }>(`/projects/${id}`, input).then((r) => r.project),
  activateProject: (id: number | string) =>
    post<{ project: Project }>(`/projects/${id}/activate`, {}).then((r) => r.project),
  // 015 FR-011: delete now requires BOTH confirm counts (confirm_sessions alone no
  // longer deletes a project that has tasks). A 409 is returned as a result object
  // (not thrown) because the body carries the real counts for the retry confirm;
  // the raw fetch is what makes that body readable (core `del` would flatten it).
  deleteProject: async (id: number | string, confirmSessions = 0, confirmTasks = 0): Promise<ProjectDeleteResult> => {
    if (MOCK) return { deleted: true };
    const token = getToken();
    const r = await fetch(
      `/api/projects/${encodeURIComponent(String(id))}?confirm_sessions=${confirmSessions}&confirm_tasks=${confirmTasks}`,
      { method: "DELETE", headers: token ? { Authorization: `Bearer ${token}` } : {} },
    );
    if (r.status === 409) {
      const body = (await r.json().catch(() => ({}))) as { session_count?: number; task_count?: number };
      return { deleted: false, session_count: body.session_count, task_count: body.task_count };
    }
    if (!r.ok) throw new Error(`DELETE /projects/${id}: ${r.status}`);
    return r.json() as Promise<{ deleted: boolean }>;
  },
  projectSessions: (id: number | string) =>
    get<{ sessions: ProjectSession[] }>(`/projects/${id}/sessions`).then((r) => arr(r.sessions)),
  createProjectSession: (id: number | string, title = "") =>
    post<{ session: ProjectSession }>(`/projects/${id}/sessions`, { title }).then((r) => r.session),
  updateSession: (id: number | string, input: { title?: string; summary?: string; close?: boolean }) =>
    patch<{ session: ProjectSession }>(`/sessions/${id}`, input).then((r) => r.session),
  deleteSession: (id: number | string) => del<{ deleted: boolean }>(`/sessions/${id}`),
  identityMemory: () => get<{ facts: MemoryFact[] }>("/memory").then((r) => arr(r.facts)),
  createIdentityMemory: (text: string) => post<{ fact: MemoryFact }>("/memory", { text }).then((r) => r.fact),
  projectMemory: (id: number | string, layer = "", state = "") => {
    const q = new URLSearchParams();
    if (layer) q.set("layer", layer);
    if (state) q.set("state", state);
    return get<{ facts: MemoryFact[] }>(`/projects/${id}/memory${q.toString() ? `?${q.toString()}` : ""}`).then((r) =>
      arr(r.facts),
    );
  },
  createProjectMemory: (
    id: number | string,
    input: { layer: "engagement"; text: string; state?: "hypothesis" | "confirmed" },
  ) => post<{ fact: MemoryFact }>(`/projects/${id}/memory`, input).then((r) => r.fact),
  promoteMemoryLesson: (id: number | string, findingId: number | string, text: string) =>
    post<{ fact: MemoryFact }>(`/projects/${id}/memory/promote`, { finding_id: Number(findingId), text }).then(
      (r) => r.fact,
    ),
  updateMemoryFact: (id: number | string, input: { text?: string; state?: "hypothesis" | "confirmed" }) =>
    patch<{ fact: MemoryFact }>(`/memory/${id}`, input).then((r) => r.fact),
  deleteMemoryFact: (id: number | string) => del<{ deleted: boolean }>(`/memory/${id}`),
};
