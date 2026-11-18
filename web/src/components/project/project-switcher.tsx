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
  Trash2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { api, http } from "@/lib/api";
import type { Project } from "@/lib/types";
import { bridge, isDesktop } from "@/lib/virusai";
import { useProjectStore } from "@/stores/project-store";
import { FolderPickerModal } from "./folder-picker-modal";

interface ProjectSwitcherProps {
  className?: string;
  onProjectChange?: (project: Project) => void;
}

export function ProjectSwitcher({ className = "", onProjectChange }: ProjectSwitcherProps) {
  const {
    projects,
    activeProject,
    loading,
    fetchProjects,
    selectProject,
    createProject,
    deleteProject,
  } = useProjectStore();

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
  const onProjectChangeRef = React.useRef(onProjectChange);

  React.useEffect(() => {
    onProjectChangeRef.current = onProjectChange;
  }, [onProjectChange]);

  React.useEffect(() => {
    void fetchProjects();
  }, [fetchProjects]);

  React.useEffect(() => {
    const handleSwitch = (e: Event) => {
      const custom = e as CustomEvent<Project>;
      if (custom.detail) {
        onProjectChangeRef.current?.(custom.detail);
      }
    };
    window.addEventListener("virusai:project-switched", handleSwitch);
    return () => window.removeEventListener("virusai:project-switched", handleSwitch);
  }, []);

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

      // In web mode, attempt native local directory picker via backend endpoint
      try {
        const res = await http<{ path?: string; canceled?: boolean }>("/workspace/pick-local-folder");
        if (res && res.path && !res.canceled) {
          setNewFolder(res.path);
          return;
        }
        if (res && res.canceled) {
          return;
        }
      } catch (pickErr) {
        console.warn("pick-local-folder API unavailable, falling back to modal", pickErr);
      }

      // Fallback: open the interactive in-app folder picker modal
      setFolderPickerOpen(true);
    } catch (e) {
      console.warn("Folder picker error", e);
      setFolderPickerOpen(true);
    }
  };

  const handleSelectProject = async (p: Project) => {
    try {
      setDropdownOpen(false);
      await selectProject(p);
      onProjectChangeRef.current?.(p);
      toast.success(`Active project: ${p.name}`);
    } catch (err) {
      setError(String(err));
      toast.error(String(err));
    }
  };

  const handleDeleteProject = async (p: Project) => {
    const confirmed = typeof window !== "undefined"
      ? window.confirm(`Are you sure you want to delete project "${p.name}"?`)
      : true;
    if (!confirmed) return;

    try {
      await deleteProject(p);
      toast.success(`Project "${p.name}" deleted`);
    } catch (err: any) {
      const msg = err?.message || String(err);
      toast.error(`Failed to delete project: ${msg}`);
    }
  };

  const handleCreateProject = async (e: React.FormEvent) => {
    e.preventDefault();
    const projectName = newName.trim();
    if (!projectName) return;
    try {
      setCreating(true);
      setError("");

      const resultingProject = await createProject({
        name: projectName,
        description: newDesc.trim() || undefined,
        workspace_root: newFolder.trim() || undefined,
      });

      onProjectChangeRef.current?.(resultingProject);
      setNewName("");
      setNewDesc("");
      setNewFolder("");
      setCreateModalOpen(false);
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
        onClick={() => setDropdownOpen((prev) => !prev)}
        className="flex h-7 items-center gap-1.5 rounded-md border border-border bg-card/60 px-2 font-mono text-[11px] text-foreground hover:bg-accent hover:border-primary/40 transition-all shadow-xs cursor-pointer select-none"
        title="Active Project / Engagement (Click to switch)"
      >
        <FolderGit2 className="size-3.5 text-[#C8102E] shrink-0" />
        <span className="max-w-[130px] truncate font-semibold text-foreground">
          {activeProject?.name || "Default Project"}
        </span>
        <ChevronDown
          className={`size-3 text-muted-foreground shrink-0 transition-transform duration-200 ${
            dropdownOpen ? "rotate-180" : ""
          }`}
        />
      </button>

      {/* Quick Direct Create Button */}
      <button
        type="button"
        onClick={() => {
          setError("");
          setCreateModalOpen(true);
        }}
        className="flex h-7 w-7 items-center justify-center rounded-md border border-border bg-card/60 text-foreground hover:bg-accent hover:border-primary/40 transition-all shadow-xs cursor-pointer"
        title="Create New Project (+)"
      >
        <Plus className="size-3.5 text-[#C8102E]" />
      </button>

      {/* Dropdown Menu */}
      {dropdownOpen && (
        <div className="absolute left-0 top-full z-[100] mt-1 w-64 rounded-lg border border-border bg-card/95 p-1 text-foreground shadow-2xl backdrop-blur-md animate-in fade-in-50 zoom-in-95 duration-100">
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
                <div
                  key={p.id}
                  className={`group/item flex w-full items-center justify-between rounded px-2 py-1.5 text-left font-mono text-[11px] transition-colors ${
                    isSelected
                      ? "bg-[#C8102E]/15 text-[#ff4d6a] font-semibold border-l-2 border-[#C8102E]"
                      : "text-foreground hover:bg-accent"
                  }`}
                >
                  <button
                    type="button"
                    onClick={() => void handleSelectProject(p)}
                    className="flex flex-1 items-center gap-2 min-w-0 text-left cursor-pointer"
                  >
                    <div className="flex flex-col min-w-0 pr-1">
                      <span className="truncate font-medium">{p.name}</span>
                      {p.description && (
                        <span className="truncate text-[9px] text-muted-foreground">{p.description}</span>
                      )}
                    </div>
                  </button>

                  <div className="flex items-center gap-1 shrink-0">
                    {isSelected && <Check className="size-3 text-[#C8102E] shrink-0" />}
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        void handleDeleteProject(p);
                      }}
                      className="opacity-70 hover:opacity-100 rounded p-1 text-muted-foreground hover:bg-red-500/20 hover:text-red-400 transition-all cursor-pointer"
                      title={`Delete project "${p.name}"`}
                    >
                      <Trash2 className="size-3" />
                    </button>
                  </div>
                </div>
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
              className="flex w-full items-center gap-1.5 rounded-md px-2 py-1.5 font-mono text-[11px] text-[#ff4d6a] hover:bg-[#C8102E]/10 transition-colors font-medium cursor-pointer"
            >
              <Plus className="size-3.5" />
              <span>Create New Project</span>
            </button>
          </div>
        </div>
      )}

      {/* Modal: Create New Project */}
      {createModalOpen && (
        <div className="fixed inset-0 z-[200] flex items-center justify-center bg-black/60 backdrop-blur-xs p-4">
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
                className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors cursor-pointer"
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
                    className="shrink-0 flex items-center gap-1 rounded-md border border-border bg-muted/60 px-2.5 py-1.5 text-xs text-foreground hover:bg-muted transition-colors font-medium cursor-pointer"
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
                  className="rounded-md border border-border px-3 py-1.5 text-xs text-muted-foreground hover:bg-accent transition-colors cursor-pointer"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={creating || !newName.trim()}
                  className="flex items-center gap-1.5 rounded-md bg-[#C8102E] px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-[#a00d24] disabled:opacity-50 transition-colors shadow-xs cursor-pointer"
                >
                  <Sparkles className="size-3" />
                  <span>{creating ? "Creating…" : "Create & Activate"}</span>
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* In-App Folder Picker Modal for Web Mode Fallback */}
      <FolderPickerModal
        open={folderPickerOpen}
        initialPath={newFolder}
        onClose={() => setFolderPickerOpen(false)}
        onSelect={(folderPath) => setNewFolder(folderPath)}
      />
    </div>
  );
}
