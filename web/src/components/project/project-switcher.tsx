"use client";

import * as React from "react";
import {
  Check,
  ChevronDown,
  Folder,
  FolderGit2,
  FolderPlus,
  Plus,
  Sparkles,
  Target,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { api } from "@/lib/api";
import type { Project, Task } from "@/lib/types";
import { bridge, isDesktop } from "@/lib/virusai";
import { FolderPickerModal } from "./folder-picker-modal";

interface ProjectSwitcherProps {
  className?: string;
  onProjectChange?: (project: Project) => void;
}

export function ProjectSwitcher({ className = "", onProjectChange }: ProjectSwitcherProps) {
  const [projects, setProjects] = React.useState<Project[]>([]);
  const [activeProject, setActiveProject] = React.useState<Project | null>(null);
  const [loading, setLoading] = React.useState(false);
  const [dropdownOpen, setDropdownOpen] = React.useState(false);
  const [createModalOpen, setCreateModalOpen] = React.useState(false);
  const [folderPickerOpen, setFolderPickerOpen] = React.useState(false);

  // Create form state
  const [newName, setNewName] = React.useState("");
  const [newDesc, setNewDesc] = React.useState("");
  const [newFolder, setNewFolder] = React.useState("");
  const [creating, setCreating] = React.useState(false);
  const [error, setError] = React.useState("");

  const dropdownRef = React.useRef<HTMLDivElement>(null);

  const handleBrowseFolder = async () => {
    try {
      if (isDesktop()) {
        const b = bridge();
        if (b?.app?.chooseFolder) {
          const folder = await b.app.chooseFolder();
          if (folder) {
            setNewFolder(folder);
            return;
          }
        }
      }
      // In web mode, open the interactive in-app folder picker modal
      setFolderPickerOpen(true);
    } catch (e) {
      console.warn("Folder picker error", e);
      setFolderPickerOpen(true);
    }
  };

  const loadProjects = React.useCallback(async () => {
    try {
      setLoading(true);
      const [list, active, taskRes] = await Promise.all([
        api.projects().catch(() => [] as Project[]),
        api.activeProject().catch(() => null),
        api.tasks().catch(() => null),
      ]);

      let combined: Project[] = Array.isArray(list) ? [...list] : [];

      // If projects list has few or no entries, incorporate tasks list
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

      setProjects(combined);

      if (active) {
        setActiveProject(active);
        onProjectChange?.(active);
      } else if (combined.length > 0) {
        const activeItem = combined.find((p) => p.active) || combined[0];
        setActiveProject(activeItem);
        onProjectChange?.(activeItem);
      }
    } finally {
      setLoading(false);
    }
  }, [onProjectChange]);

  React.useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  // Click outside listener for dropdown
  React.useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setDropdownOpen(false);
      }
    }
    if (dropdownOpen) {
      document.addEventListener("mousedown", handleClickOutside);
    }
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
    };
  }, [dropdownOpen]);

  const handleSelectProject = async (p: Project) => {
    try {
      setLoading(true);
      await Promise.allSettled([
        api.activateProject(p.id),
        api.setActive(String(p.id)),
      ]);
      setActiveProject(p);
      setDropdownOpen(false);
      onProjectChange?.(p);

      // Re-root local desktop or web workspace to project directory if specified
      const b = bridge();
      if (p.workspace_root && b?.fs?.setRoot) {
        await b.fs.setRoot(p.workspace_root).catch(() => {});
      }

      // Broadcast project change event for workspace & tasks
      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("virusai:project-switched", { detail: p }));
      }
      toast.success(`Active project: ${p.name}`);
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };

  const handleCreateProject = async (e: React.FormEvent) => {
    e.preventDefault();
    const projectName = newName.trim();
    if (!projectName) return;
    try {
      setCreating(true);
      setError("");

      const projectDesc = newDesc.trim();
      const projectFolder = newFolder.trim();

      // 1. Create Project in projects table (Phase 004 Project API)
      let createdProject: Project | null = null;
      try {
        createdProject = await api.createProject({
          name: projectName,
          description: projectDesc || undefined,
          workspace_root: projectFolder || undefined,
        });
      } catch (pErr: any) {
        console.warn("api.createProject:", pErr);
        if (pErr?.message?.includes("already exists")) {
          throw pErr;
        }
      }

      // 2. Also create corresponding Task so that task-scoped features work seamlessly
      let createdTaskId = "";
      try {
        const task = await api.createTask({
          name: projectName,
          description: projectDesc || `Security engagement for ${projectName}`,
          goal: `[targetless] Security engagement and pentest workspace for ${projectName}`,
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

      // Activate both
      if (createdProject?.id) {
        await api.activateProject(createdProject.id).catch(() => {});
      }
      if (createdTaskId) {
        await api.setActive(createdTaskId).catch(() => {});
      }

      // Update workspace root if provided
      const b = bridge();
      if (projectFolder && b?.fs?.setRoot) {
        await b.fs.setRoot(projectFolder).catch(() => {});
      }

      const resultingProject: Project = createdProject || {
        id: Number(createdTaskId) || Date.now(),
        name: projectName,
        description: projectDesc,
        workspace_root: projectFolder,
        active: true,
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
        session_count: 0,
        fact_count: 0,
      };

      setActiveProject(resultingProject);
      onProjectChange?.(resultingProject);

      setNewName("");
      setNewDesc("");
      setNewFolder("");
      setCreateModalOpen(false);

      await loadProjects();

      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("virusai:project-switched", { detail: resultingProject }));
      }
      toast.success(`Project "${projectName}" created and activated!`);
    } catch (err: any) {
      const msg = err?.message || String(err);
      const friendlyMsg = msg.includes("already exists")
        ? "A project with this name already exists. Please choose a different name."
        : msg;
      setError(friendlyMsg);
      toast.error(friendlyMsg);
    } finally {
      setCreating(false);
    }
  };

  return (
    <div className={`relative inline-flex items-center gap-1 ${className}`} ref={dropdownRef}>
      {/* Trigger Button */}
      <button
        type="button"
        onClick={() => setDropdownOpen(!dropdownOpen)}
        disabled={loading}
        className="flex h-7 items-center gap-1.5 rounded-md border border-border bg-card/60 px-2 font-mono text-[11px] text-foreground hover:bg-accent hover:border-primary/40 transition-all shadow-xs"
        title="Active Project / Engagement (Click to switch)"
      >
        <FolderGit2 className="size-3.5 text-[#C8102E] shrink-0" />
        <span className="max-w-[130px] truncate font-semibold text-foreground">
          {activeProject?.name || "Default Project"}
        </span>
        <ChevronDown className="size-3 text-muted-foreground shrink-0 transition-transform duration-200" />
      </button>

      {/* Quick Direct Create Button */}
      <button
        type="button"
        onClick={() => {
          setError("");
          setCreateModalOpen(true);
        }}
        className="flex h-7 w-7 items-center justify-center rounded-md border border-border bg-card/60 text-foreground hover:bg-accent hover:border-primary/40 transition-all shadow-xs"
        title="Create New Project (+)"
      >
        <Plus className="size-3.5 text-[#C8102E]" />
      </button>

      {/* Dropdown Menu */}
      {dropdownOpen && (
        <div className="absolute left-0 top-full z-50 mt-1 w-64 rounded-lg border border-border bg-card/95 p-1 text-foreground shadow-xl backdrop-blur-md animate-in fade-in-50 zoom-in-95 duration-100">
          <div className="flex items-center justify-between border-b border-border/80 px-2 py-1.5">
            <span className="font-mono text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
              Projects & Engagements
            </span>
            <span className="text-[10px] font-mono text-muted-foreground">
              {projects.length} Total
            </span>
          </div>

          <div className="max-h-56 overflow-y-auto py-1">
            {projects.map((p) => {
              const isSelected = activeProject?.id === p.id;
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => void handleSelectProject(p)}
                  className={`flex w-full items-center justify-between rounded px-2 py-1.5 text-left font-mono text-[11px] transition-colors ${
                    isSelected
                      ? "bg-[#C8102E]/15 text-[#ff4d6a] font-semibold border-l-2 border-[#C8102E]"
                      : "text-foreground hover:bg-accent"
                  }`}
                >
                  <div className="flex flex-col min-w-0 pr-2">
                    <span className="truncate font-medium">{p.name}</span>
                    {p.description && (
                      <span className="truncate text-[9px] text-muted-foreground">{p.description}</span>
                    )}
                  </div>
                  {isSelected && <Check className="size-3 text-[#C8102E] shrink-0" />}
                </button>
              );
            })}

            {projects.length === 0 && (
              <div className="px-3 py-3 text-center text-[10px] text-muted-foreground font-mono">
                No custom projects found.
              </div>
            )}
          </div>

          <div className="border-t border-border/80 pt-1">
            <button
              type="button"
              onClick={() => {
                setDropdownOpen(false);
                setError("");
                setCreateModalOpen(true);
              }}
              className="flex w-full items-center gap-1.5 rounded-md px-2 py-1.5 font-mono text-[11px] text-[#ff4d6a] hover:bg-[#C8102E]/10 transition-colors font-medium"
            >
              <Plus className="size-3.5" />
              <span>Create New Project</span>
            </button>
          </div>
        </div>
      )}

      {/* Modal: Create New Project */}
      {createModalOpen && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60 backdrop-blur-xs p-4">
          <div className="w-full max-w-md rounded-xl border border-border bg-card p-5 shadow-2xl text-foreground animate-in zoom-in-95 duration-150">
            <div className="flex items-center justify-between border-b border-border pb-3">
              <div className="flex items-center gap-2">
                <div className="flex size-7 items-center justify-center rounded-lg bg-[#C8102E]/15 text-[#C8102E] border border-[#C8102E]/30">
                  <FolderPlus className="size-4" />
                </div>
                <div>
                  <h3 className="font-bold text-sm text-foreground">Create Security Project</h3>
                  <p className="text-[10px] text-muted-foreground font-mono">
                    Isolate target scope, notes, findings & memory
                  </p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setCreateModalOpen(false)}
                className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors"
              >
                <X className="size-4" />
              </button>
            </div>

            <form onSubmit={(e) => void handleCreateProject(e)} className="mt-4 space-y-3 font-mono">
              <div>
                <label className="block text-[11px] font-semibold text-foreground mb-1">
                  Project Name <span className="text-[#C8102E]">*</span>
                </label>
                <input
                  type="text"
                  required
                  placeholder="e.g. Acme Corp Web Penetration Test"
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  className="w-full rounded-md border border-border bg-background px-2.5 py-1.5 text-xs text-foreground outline-none focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]"
                />
              </div>

              <div>
                <label className="block text-[11px] font-semibold text-foreground mb-1">
                  Local Workspace Folder
                </label>
                <div className="flex items-center gap-1.5">
                  <input
                    type="text"
                    placeholder="e.g. D:\Projects\AcmeCorp (or choose folder)"
                    value={newFolder}
                    onChange={(e) => setNewFolder(e.target.value)}
                    className="w-full rounded-md border border-border bg-background px-2.5 py-1.5 text-xs text-foreground outline-none focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]"
                  />
                  <button
                    type="button"
                    onClick={() => void handleBrowseFolder()}
                    className="shrink-0 flex items-center gap-1 rounded-md border border-border bg-muted/60 px-2.5 py-1.5 text-xs text-foreground hover:bg-muted transition-colors font-medium"
                    title="Select folder on local machine"
                  >
                    <Folder className="size-3.5 text-[#C8102E]" />
                    <span>Browse</span>
                  </button>
                </div>
                <p className="mt-1 text-[10px] text-muted-foreground">
                  The IDE file tree will open this directory directly. Leave blank for default workspace.
                </p>
              </div>

              <div>
                <label className="block text-[11px] font-semibold text-foreground mb-1">
                  Description / Engagement Target (Optional)
                </label>
                <textarea
                  rows={2}
                  placeholder="Scope details, target roots, client contact..."
                  value={newDesc}
                  onChange={(e) => setNewDesc(e.target.value)}
                  className="w-full rounded-md border border-border bg-background px-2.5 py-1.5 text-xs text-foreground outline-none focus:border-[#C8102E] focus:ring-1 focus:ring-[#C8102E]"
                />
              </div>

              {error && (
                <div className="rounded border border-red-500/30 bg-red-500/10 p-2 text-[10px] text-red-400">
                  {error}
                </div>
              )}

              <div className="flex items-center justify-end gap-2 pt-2 border-t border-border">
                <button
                  type="button"
                  onClick={() => setCreateModalOpen(false)}
                  className="rounded-md border border-border px-3 py-1.5 text-xs text-muted-foreground hover:bg-accent transition-colors"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={creating || !newName.trim()}
                  className="flex items-center gap-1.5 rounded-md bg-[#C8102E] px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-[#a00d24] disabled:opacity-50 transition-colors shadow-xs"
                >
                  <Sparkles className="size-3" />
                  <span>{creating ? "Creating…" : "Create & Activate"}</span>
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* In-App Folder Picker Modal for Web Mode */}
      <FolderPickerModal
        open={folderPickerOpen}
        initialPath={newFolder}
        onClose={() => setFolderPickerOpen(false)}
        onSelect={(folderPath) => setNewFolder(folderPath)}
      />
    </div>
  );
}
