import type { MemoryFact, Project, ProjectSession } from "@/lib/types";

import { arr, del, get, patch, post } from "./core";

export const projectsApi = {
  // ---- Phase 004: Projects & Durable Memory ----
  projects: () => get<{ projects: Project[] }>("/projects").then((r) => arr(r.projects)),
  createProject: (input: { name: string; description?: string; workspace_root?: string }) =>
    post<{ project: Project }>("/projects", input).then((r) => r.project),
  activeProject: () => get<{ project: Project | null }>("/projects/active").then((r) => r.project),
  getProject: (id: number | string) => get<{ project: Project }>(`/projects/${id}`).then((r) => r.project),
  updateProject: (id: number | string, input: { name?: string; description?: string; workspace_root?: string }) =>
    patch<{ project: Project }>(`/projects/${id}`, input).then((r) => r.project),
  activateProject: (id: number | string) =>
    post<{ project: Project }>(`/projects/${id}/activate`, {}).then((r) => r.project),
  deleteProject: (id: number | string, confirmSessions = 0) =>
    del<{ deleted: boolean }>(`/projects/${id}?confirm_sessions=${confirmSessions}`),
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
