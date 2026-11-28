import { create } from "zustand";

import { api } from "@/lib/api";
import type { Project } from "@/lib/types";
import { bridge } from "@/lib/virusai";

// 015 FR-010: activate the project, then point the engine at the project's most
// recent task (the scoped task list is newest-first) — or leave the task pointer
// alone when the project has no tasks / the scoped list is unavailable. A project
// id is never sent to the active-task endpoint.
async function activateProjectAndTask(p: Project) {
  await api.activateProject(p.id).catch(() => {});
  try {
    const tr = await api.tasks(p.id);
    const first = tr.tasks[0];
    if (first?.id) {
      await api.setActive(String(first.id)).catch(() => {});
    }
  } catch {
    // no task pointer change
  }
}

interface ProjectStoreState {
  projects: Project[];
  activeProject: Project | null;
  loading: boolean;
  initialized: boolean;
  error: string | null;

  fetchProjects: (force?: boolean) => Promise<void>;
  setActiveProject: (p: Project | null) => void;
  selectProject: (p: Project) => Promise<void>;
  createProject: (input: { name: string; description?: string; workspace_root?: string }) => Promise<Project>;
  deleteProject: (p: Project) => Promise<boolean>;
}

export const useProjectStore = create<ProjectStoreState>((set, get) => ({
  projects: [],
  activeProject: null,
  loading: false,
  initialized: false,
  error: null,

  fetchProjects: async (force = false) => {
    if (get().loading) return;
    if (get().initialized && !force) return;

    try {
      set({ loading: true, error: null });
      // 015 FR-010: a project is not a task — the list no longer merges tasks
      // into the project list (which used to fabricate projects with task ids).
      const [list, active] = await Promise.all([
        api.projects().catch(() => [] as Project[]),
        api.activeProject().catch(() => null),
      ]);

      const combined: Project[] = Array.isArray(list) ? [...list] : [];

      let currentActive = active;
      if (!currentActive && combined.length > 0) {
        currentActive = combined.find((p) => p.active) || combined[0];
      }

      set({
        projects: combined,
        activeProject: currentActive,
        initialized: true,
      });
    } catch (err: any) {
      set({ error: err?.message || String(err) });
    } finally {
      set({ loading: false });
    }
  },

  setActiveProject: (p) => set({ activeProject: p }),

  selectProject: async (p) => {
    try {
      set({ loading: true, activeProject: p });
      await activateProjectAndTask(p);

      const b = bridge();
      if (p.workspace_root && b?.fs?.setRoot) {
        await b.fs.setRoot(p.workspace_root).catch(() => {});
      }

      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("virusai:project-switched", { detail: p }));
      }
    } finally {
      set({ loading: false });
    }
  },

  createProject: async (input) => {
    set({ loading: true, error: null });
    try {
      let createdProject: Project | null = null;
      try {
        createdProject = await api.createProject({
          name: input.name,
          description: input.description || undefined,
          workspace_root: input.workspace_root || undefined,
        });
      } catch (pErr: any) {
        if (pErr?.message?.includes("already exists")) {
          throw pErr;
        }
      }

      let createdTaskId = "";
      try {
        const task = await api.createTask({
          name: input.name,
          description: input.description || `Security engagement for ${input.name}`,
          goal: `[targetless] Security engagement and pentest workspace for ${input.name}`,
        });
        if (task?.id) {
          createdTaskId = task.id;
        }
      } catch (tErr) {
        console.warn("api.createTask:", tErr);
      }

      if (!createdProject && !createdTaskId) {
        throw new Error("Unable to create project. Please ensure name is unique.");
      }

      if (createdProject?.id) {
        await api.activateProject(createdProject.id).catch(() => {});
      }
      if (createdTaskId) {
        await api.setActive(createdTaskId).catch(() => {});
      }

      const resultingProject: Project = createdProject || {
        id: Number(createdTaskId) || Date.now(),
        name: input.name,
        description: input.description ?? "",
        workspace_root: input.workspace_root ?? "",
        active: true,
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
        session_count: 0,
        fact_count: 0,
      };

      const b = bridge();
      if (input.workspace_root && b?.fs?.setRoot) {
        await b.fs.setRoot(input.workspace_root).catch(() => {});
      }

      set((state) => ({
        projects: [resultingProject, ...state.projects.filter((p) => p.id !== resultingProject.id)],
        activeProject: resultingProject,
      }));

      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("virusai:project-switched", { detail: resultingProject }));
      }

      return resultingProject;
    } finally {
      set({ loading: false });
    }
  },

  deleteProject: async (p: Project) => {
    set({ loading: true, error: null });
    try {
      // 015 FR-011: the delete guard needs BOTH confirm counts. Seed them from
      // the one-call overview snapshot; a 409 body carries the real counts and
      // drives a corrective retry (session/task totals may have moved).
      let sessions = p.session_count || 0;
      let tasks = 0;
      try {
        const ov = await api.projectOverview(p.id);
        sessions = ov.session_count;
        tasks = ov.task_count;
      } catch {
        // Overview unavailable — attempt with the counts we already hold.
      }

      let result = await api.deleteProject(p.id, sessions, tasks);
      for (let i = 0; i < 2 && !result.deleted; i++) {
        if (result.session_count === undefined && result.task_count === undefined) break;
        if (result.session_count !== undefined) sessions = result.session_count;
        if (result.task_count !== undefined) tasks = result.task_count;
        result = await api.deleteProject(p.id, sessions, tasks);
      }
      if (!result.deleted) {
        throw new Error(`Project "${p.name}" delete was refused: confirm the exact session and task counts.`);
      }

      // Update store state
      const remaining = get().projects.filter((proj) => proj.id !== p.id);
      let newActive = get().activeProject;
      if (newActive?.id === p.id) {
        newActive = remaining.length > 0 ? remaining[0] : null;
        if (newActive) {
          await activateProjectAndTask(newActive);
          if (typeof window !== "undefined") {
            window.dispatchEvent(new CustomEvent("virusai:project-switched", { detail: newActive }));
          }
        }
      }

      set({
        projects: remaining,
        activeProject: newActive,
      });

      return true;
    } catch (err: any) {
      set({ error: err?.message || String(err) });
      throw err;
    } finally {
      set({ loading: false });
    }
  },
}));
