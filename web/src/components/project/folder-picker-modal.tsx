"use client";

import * as React from "react";
import {
  ChevronRight,
  Folder,
  FolderPlus,
  Home,
  Loader2,
  RefreshCw,
  X,
} from "lucide-react";
import { bridge, type DirEntry } from "@/lib/virusai";

interface FolderPickerModalProps {
  open: boolean;
  initialPath?: string;
  onClose: () => void;
  onSelect: (folderPath: string) => void;
}

export function FolderPickerModal({
  open,
  initialPath = "",
  onClose,
  onSelect,
}: FolderPickerModalProps) {
  const [currentPath, setCurrentPath] = React.useState(initialPath);
  const [folders, setFolders] = React.useState<DirEntry[]>([]);
  const [loading, setLoading] = React.useState(false);
  const [error, setError] = React.useState("");

  // Create subfolder state
  const [isCreatingFolder, setIsCreatingFolder] = React.useState(false);
  const [newFolderName, setNewFolderName] = React.useState("");
  const [creating, setCreating] = React.useState(false);

  const loadDirectories = React.useCallback(async (targetPath: string) => {
    try {
      setLoading(true);
      setError("");
      // Clean path for web fs: strip Windows drive letters and leading slashes
      let cleanPath = targetPath.replace(/^[a-zA-Z]:[/\\]/, "").replace(/\\/g, "/");
      if (cleanPath.startsWith("/")) cleanPath = cleanPath.slice(1);

      const b = bridge();
      if (!b?.fs?.list) {
        throw new Error("Workspace filesystem bridge is not available");
      }
      const entries = await b.fs.list(cleanPath, false);
      const dirOnly = (entries || []).filter((e) => e.dir);
      setFolders(dirOnly);
    } catch (err) {
      console.warn("loadDirectories error:", err);
      // Fallback: if targeted path failed, try listing root workspace
      if (targetPath) {
        try {
          const b = bridge();
          const fallbackEntries = await b?.fs?.list?.("", false);
          if (fallbackEntries) {
            setFolders(fallbackEntries.filter((e) => e.dir));
            setCurrentPath("");
            return;
          }
        } catch {}
      }
      setError(String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  React.useEffect(() => {
    if (open) {
      setCurrentPath(initialPath);
      void loadDirectories(initialPath);
    }
  }, [open, initialPath, loadDirectories]);

  if (!open) return null;

  const navigateTo = (path: string) => {
    setCurrentPath(path);
    void loadDirectories(path);
  };

  const handleGoUp = () => {
    if (!currentPath) return;
    const segments = currentPath.split("/").filter(Boolean);
    segments.pop();
    const parentPath = segments.join("/");
    navigateTo(parentPath);
  };

  const handleCreateSubfolder = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = newFolderName.trim();
    if (!name) return;
    try {
      setCreating(true);
      const b = bridge();
      const target = currentPath ? `${currentPath}/${name}` : name;
      await b?.fs?.mkdir(target);
      setNewFolderName("");
      setIsCreatingFolder(false);
      await loadDirectories(currentPath);
    } catch (err) {
      setError(String(err));
    } finally {
      setCreating(false);
    }
  };

  const pathSegments = currentPath.split("/").filter(Boolean);

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4 animate-in fade-in duration-150">
      <div className="flex flex-col w-full max-w-xl max-h-[85vh] rounded-xl border border-border/80 bg-card text-card-foreground shadow-2xl overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-border">
          <div className="flex items-center gap-2.5">
            <div className="p-2 rounded-lg bg-[#C8102E]/10 text-[#C8102E]">
              <Folder className="w-5 h-5" />
            </div>
            <div>
              <h2 className="text-sm font-semibold tracking-wide text-foreground">
                Select Workspace Directory
              </h2>
              <p className="text-xs text-muted-foreground">
                Choose or create a target directory for this assessment project
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1 rounded-md text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Path Bar & Actions */}
        <div className="flex items-center justify-between gap-2 px-5 py-2.5 bg-muted/40 border-b border-border/60 text-xs">
          {/* Breadcrumb Path */}
          <div className="flex items-center gap-1.5 overflow-x-auto py-1 scrollbar-none text-muted-foreground">
            <button
              type="button"
              onClick={() => navigateTo("")}
              className={`flex items-center gap-1 hover:text-foreground transition-colors ${
                !currentPath ? "text-[#C8102E] font-medium" : ""
              }`}
            >
              <Home className="w-3.5 h-3.5" />
              <span>root</span>
            </button>
            {pathSegments.map((segment, idx) => {
              const subPath = pathSegments.slice(0, idx + 1).join("/");
              const isLast = idx === pathSegments.length - 1;
              return (
                <React.Fragment key={subPath}>
                  <ChevronRight className="w-3 h-3 text-muted-foreground/60 shrink-0" />
                  <button
                    type="button"
                    onClick={() => navigateTo(subPath)}
                    className={`hover:text-foreground transition-colors shrink-0 ${
                      isLast ? "text-[#C8102E] font-medium" : ""
                    }`}
                  >
                    {segment}
                  </button>
                </React.Fragment>
              );
            })}
          </div>

          {/* Action buttons */}
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              type="button"
              onClick={() => void loadDirectories(currentPath)}
              title="Refresh"
              className="p-1.5 rounded text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? "animate-spin" : ""}`} />
            </button>
            <button
              type="button"
              onClick={() => setIsCreatingFolder((prev) => !prev)}
              className="flex items-center gap-1 px-2.5 py-1 rounded bg-secondary hover:bg-secondary/80 text-secondary-foreground font-medium transition-colors"
            >
              <FolderPlus className="w-3.5 h-3.5 text-[#C8102E]" />
              <span>New Folder</span>
            </button>
          </div>
        </div>

        {/* New Folder Inline Form */}
        {isCreatingFolder && (
          <form
            onSubmit={handleCreateSubfolder}
            className="flex items-center gap-2 px-5 py-2.5 bg-[#C8102E]/5 border-b border-[#C8102E]/20"
          >
            <input
              type="text"
              autoFocus
              placeholder="Folder name (e.g., target-recon)"
              value={newFolderName}
              onChange={(e) => setNewFolderName(e.target.value)}
              className="flex-1 px-3 py-1.5 text-xs rounded border border-border bg-background text-foreground focus:outline-none focus:ring-1 focus:ring-[#C8102E]"
            />
            <button
              type="submit"
              disabled={creating || !newFolderName.trim()}
              className="px-3 py-1.5 text-xs rounded bg-[#C8102E] text-white font-medium hover:bg-[#9B0C23] disabled:opacity-50 transition-colors"
            >
              {creating ? "Creating..." : "Create"}
            </button>
            <button
              type="button"
              onClick={() => {
                setIsCreatingFolder(false);
                setNewFolderName("");
              }}
              className="px-2.5 py-1.5 text-xs rounded text-muted-foreground hover:text-foreground hover:bg-muted"
            >
              Cancel
            </button>
          </form>
        )}

        {/* Directory Explorer Body */}
        <div className="flex-1 overflow-y-auto min-h-[220px] max-h-[360px] p-2 divide-y divide-border/30">
          {error && (
            <div className="p-3 m-2 text-xs rounded bg-destructive/10 text-destructive border border-destructive/20">
              {error}
            </div>
          )}

          {currentPath && (
            <button
              type="button"
              onClick={handleGoUp}
              className="flex items-center gap-2.5 w-full px-3 py-2 rounded-lg text-xs font-medium text-muted-foreground hover:text-foreground hover:bg-muted/60 transition-colors text-left"
            >
              <Folder className="w-4 h-4 text-muted-foreground" />
              <span>.. (Up one level)</span>
            </button>
          )}

          {loading ? (
            <div className="flex flex-col items-center justify-center py-12 gap-2 text-muted-foreground text-xs">
              <Loader2 className="w-5 h-5 animate-spin text-[#C8102E]" />
              <span>Loading folders...</span>
            </div>
          ) : folders.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center text-xs text-muted-foreground">
              <Folder className="w-8 h-8 opacity-25 mb-1.5" />
              <span>No subdirectories in this location</span>
              <span className="text-[11px] opacity-75 mt-0.5">Click "New Folder" above to create one</span>
            </div>
          ) : (
            folders.map((folder) => (
              <div
                key={folder.path}
                onDoubleClick={() => navigateTo(folder.path)}
                onClick={() => setCurrentPath(folder.path)}
                className={`flex items-center justify-between w-full px-3 py-2 rounded-lg text-xs cursor-pointer transition-colors ${
                  currentPath === folder.path
                    ? "bg-[#C8102E]/10 text-foreground font-medium"
                    : "hover:bg-muted/60 text-muted-foreground hover:text-foreground"
                }`}
              >
                <div className="flex items-center gap-2.5 min-w-0">
                  <Folder
                    className={`w-4 h-4 shrink-0 ${
                      currentPath === folder.path ? "text-[#C8102E]" : "text-[#8A8D93]"
                    }`}
                  />
                  <span className="truncate">{folder.name}</span>
                </div>
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    navigateTo(folder.path);
                  }}
                  className="p-1 rounded text-muted-foreground/60 hover:text-foreground hover:bg-muted"
                  title="Open folder"
                >
                  <ChevronRight className="w-3.5 h-3.5" />
                </button>
              </div>
            ))
          )}
        </div>

        {/* Footer */}
        <div className="flex items-center justify-between px-5 py-3.5 border-t border-border bg-muted/20">
          <div className="flex items-center gap-1.5 text-xs text-muted-foreground truncate max-w-[55%]">
            <span className="font-medium shrink-0">Selected:</span>
            <span className="font-mono text-foreground truncate bg-muted px-1.5 py-0.5 rounded border border-border/50">
              {currentPath || "/ (workspace root)"}
            </span>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="px-3.5 py-1.5 text-xs rounded-lg border border-border text-foreground hover:bg-muted transition-colors"
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={() => {
                onSelect(currentPath);
                onClose();
              }}
              className="px-4 py-1.5 text-xs rounded-lg bg-[#C8102E] text-white font-medium hover:bg-[#9B0C23] shadow-md shadow-[#C8102E]/20 transition-colors"
            >
              Select Folder
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
