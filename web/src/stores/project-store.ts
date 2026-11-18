import { create } from "zustand";
import { api } from "@/lib/api";
import { bridge } from "@/lib/virusai";
import type { Project } from "@/lib/types";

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
      const [list, active, taskRes] = await Promise.all([
        api.projects().catch(() => [] as Project[]),
        api.activeProject().catch(() => null),
        api.tasks().catch(() => null),
      ]);

      let combined: Project[] = Array.isArray(list) ? [...list] : [];

      if (taskRes && Array.isArray(taskRes.tasks) && taskRes.tasks.length > 0) {
        for (const t of taskRes.tasks) {
          const tName = t.name || t.description || `Task #${t.id}`;
          if (!combined.some((p) => p.name.toLowerCase() === tName.toLowerCase() || String(p.id) === String(t.id))) {
            combined.push({
              id: Number(t.id) || Date.now(),
              name: tName,
              description: t.description,
              workspace_root: "",
              active: taskRes.active === t.id,
              created_at: t.created_at || new Date().toISOString(),
              updated_at: new Date().toISOString(),
              session_count: 0,
              fact_count: 0,
            });
          }
        }
      }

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
      await Promise.allSettled([
        api.activateProject(p.id),
        api.setActive(String(p.id)),
      ]);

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
        description: input.description || "",
        workspace_root: input.workspace_root || "",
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
      // 1. Delete project from backend
      try {
        await api.deleteProject(p.id, p.session_count || 0);
      } catch (delErr: any) {
        try {
          const sessions = await api.projectSessions(p.id).catch(() => []);
          await api.deleteProject(p.id, sessions.length);
        } catch (innerErr) {
          console.warn("api.deleteProject error:", innerErr);
        }
      }

      // 2. Also attempt deleting corresponding task if exists
      try {
        await api.deleteTask(String(p.id), {
          delete_assets: false,
          delete_traffic: false,
          delete_files: false,
          delete_findings: false,
          delete_llm_records: false,
        });
      } catch {}

      // 3. Update store state
      const remaining = get().projects.filter((proj) => proj.id !== p.id);
      let newActive = get().activeProject;
      if (newActive?.id === p.id) {
        newActive = remaining.length > 0 ? remaining[0] : null;
        if (newActive) {
          await api.activateProject(newActive.id).catch(() => {});
          await api.setActive(String(newActive.id)).catch(() => {});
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
