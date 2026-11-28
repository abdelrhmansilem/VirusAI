"use client";

import * as React from "react";

import { javascript } from "@codemirror/lang-javascript";
import { json } from "@codemirror/lang-json";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import CodeMirror from "@uiw/react-codemirror";
import {
  BookOpen,
  ChevronDown,
  ChevronRight,
  Columns,
  Eye,
  File,
  FileCode,
  FilePlus,
  Folder,
  FolderOpen,
  FolderPlus,
  FolderTree,
  PanelLeftClose,
  PanelLeftOpen,
  PanelRightClose,
  PanelRightOpen,
  Play,
  Plus,
  RefreshCw,
  Save,
  Sparkles,
  X,
} from "lucide-react";
import { Panel, Group as PanelGroup, Separator as PanelResizeHandle } from "react-resizable-panels";

import { MarkdownPreview } from "@/components/ide/markdown-preview";
import { NOTE_TEMPLATES, type NoteTemplate } from "@/components/ide/notes-templates";
import { workspaceApi } from "@/lib/api/workspace";
import { bridge, type DirEntry } from "@/lib/virusai";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

interface NodeState {
  entries: DirEntry[] | null;
  open: boolean;
  loading: boolean;
}

type EditorMode = "edit" | "preview" | "split";

function languageFor(name: string) {
  if (name.endsWith(".md") || name.endsWith(".markdown")) return [markdown({ base: markdownLanguage })];
  if (name.endsWith(".json")) return [json()];
  if (/\.(ts|tsx|js|jsx|mjs|cjs)$/.test(name))
    return [javascript({ jsx: true, typescript: name.endsWith("x") || name.endsWith(".ts") })];
  return [];
}

export function FilesPane({
  onRunInTerminal,
  onActiveFileChange,
}: {
  onRunInTerminal?: (cmd: string) => void;
  onActiveFileChange?: (path: string, content: string) => void;
}) {
  const api = bridge();
  const resolvedThemeMode = usePreferencesStore((s) => s.resolvedThemeMode);
  const [root, setRoot] = React.useState("");
  const [rootSource, setRootSource] = React.useState("");
  const [nodes, setNodes] = React.useState<Record<string, NodeState>>({});
  const [selected, setSelected] = React.useState<string>("");
  const [content, setContent] = React.useState<string>("");
  const [original, setOriginal] = React.useState<string>("");
  const [mode, setMode] = React.useState<EditorMode>("preview");
  const [error, setError] = React.useState("");
  const [saving, setSaving] = React.useState(false);
  const [showTemplates, setShowTemplates] = React.useState(false);
  const [creatingType, setCreatingType] = React.useState<"file" | "folder" | null>(null);
  const [newItemName, setNewItemName] = React.useState("");
  const [showTree, setShowTree] = React.useState(true);
  const editorContainerRef = React.useRef<HTMLDivElement>(null);

  const handleCreateItem = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = newItemName.trim();
    if (!name || !api) return;
    try {
      if (creatingType === "file") {
        await api.fs.write(name, "");
        setCreatingType(null);
        setNewItemName("");
        setNodes({});
        await loadDir("");
        await openFile(name);
      } else if (creatingType === "folder") {
        await api.fs.mkdir(name);
        setCreatingType(null);
        setNewItemName("");
        setNodes({});
        await loadDir("");
      }
    } catch (err) {
      setError(String(err));
    }
  };

  const loadDir = React.useCallback(
    async (path: string) => {
      if (!api) return;
      setNodes((prev) => ({
        ...prev,
        [path]: { ...(prev[path] ?? { open: true, entries: null }), loading: true },
      }));
      try {
        const entries = await api.fs.list(path, false);
        setNodes((prev) => ({ ...prev, [path]: { entries, open: true, loading: false } }));
      } catch (err) {
        setError(String(err));
        setNodes((prev) => ({ ...prev, [path]: { entries: [], open: true, loading: false } }));
      }
    },
    [api],
  );

  React.useEffect(() => {
    if (!api) return;
    const refreshWorkspace = async () => {
      // 015 FR-006 / handoff §2: the resolver owns the root. GET /api/workspace/root
      // is re-read on mount and on every project switch, and the tree re-roots at
      // the reported path — unless the source is "project-missing", in which case
      // the previous (bridge) root is kept instead of silently re-rooting.
      let nextRoot = "";
      let nextSource = "";
      try {
        const info = await workspaceApi.workspaceRoot();
        if (info.source !== "project-missing" && info.path) {
          nextRoot = info.path;
          nextSource = info.source;
        }
      } catch (e) {
        console.warn("Failed to read workspace root from engine", e);
      }
      if (!nextRoot) {
        try {
          nextRoot = await api.fs.root();
        } catch {
          nextRoot = "";
        }
      }
      setRoot(nextRoot);
      setRootSource(nextSource);
      setNodes({});
      setSelected("");
      setContent("");
      void loadDir("");
    };

    void refreshWorkspace();

    const handleSwitch = () => {
      void refreshWorkspace();
    };
    window.addEventListener("virusai:project-switched", handleSwitch);
    return () => {
      window.removeEventListener("virusai:project-switched", handleSwitch);
    };
  }, [api, loadDir]);

  const openFile = async (path: string) => {
    if (!api) return;
    try {
      const text = await api.fs.read(path);
      setSelected(path);
      setContent(text);
      setOriginal(text);
      setError("");
      onActiveFileChange?.(path, text);
      if (path.endsWith(".md") || path.endsWith(".markdown")) {
        // User directive: Default editor mode in IDE to Review (preview), not Split
        setMode("preview");
      } else {
        setMode("edit");
      }
    } catch (err) {
      setError(String(err));
    }
  };

  const handleContentChange = (val: string) => {
    setContent(val);
    if (selected) {
      onActiveFileChange?.(selected, val);
    }
  };

  const save = async () => {
    if (!api || !selected) return;
    setSaving(true);
    try {
      await api.fs.write(selected, content);
      setOriginal(content);
      setError("");
    } catch (err) {
      setError(String(err));
    } finally {
      setSaving(false);
    }
  };

  const createNoteFromTemplate = async (template: NoteTemplate) => {
    if (!api) return;
    setShowTemplates(false);
    try {
      let targetPath = template.filename;
      // If file already exists, create with timestamp
      const stamp = Date.now().toString().slice(-4);
      targetPath = targetPath.replace(/\.md$/, `-${stamp}.md`);

      await api.fs.write(targetPath, template.content);
      void loadDir("");
      void loadDir("notes");
      void openFile(targetPath);
    } catch (err) {
      setError(`Failed to create template: ${String(err)}`);
    }
  };

  // Keyboard shortcut Ctrl+Shift+E to toggle Folders & Files
  React.useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.shiftKey && event.key.toLowerCase() === "e") {
        event.preventDefault();
        setShowTree((v) => !v);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // Keyboard shortcut Ctrl+S
  React.useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
        event.preventDefault();
        void save();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  // Image Paste Handler (Ctrl+V)
  const handlePaste = async (e: React.ClipboardEvent) => {
    if (!api || !selected) return;
    const items = e.clipboardData?.items;
    if (!items) return;

    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (item.type.startsWith("image/")) {
        e.preventDefault();
        const file = item.getAsFile();
        if (!file) continue;

        const reader = new FileReader();
        reader.onload = async () => {
          const base64 = (reader.result as string).split(",")[1];
          if (!base64) return;

          const stamp = Date.now();
          const imgRelPath = `notes/img/shot-${stamp}.png`;
          try {
            const binaryData =
              typeof Buffer !== "undefined" ? Buffer.from(base64, "base64").toString("binary") : atob(base64);
            await api.fs.write(imgRelPath, binaryData);
            // Insert markdown link
            const mdTag = `\n![Screenshot](./${imgRelPath})\n`;
            setContent((prev) => prev + mdTag);
            void loadDir("notes");
            void loadDir("notes/img");
          } catch (err) {
            setError(`Image paste failed: ${String(err)}`);
          }
        };
        reader.readAsDataURL(file);
        break;
      }
    }
  };

  // Test / Run file in terminal
  const handleRun = () => {
    if (!selected) return;
    let cmd = "";
    if (selected.endsWith(".ps1")) {
      cmd = `powershell -ExecutionPolicy Bypass -File .\\${selected.replace(/\//g, "\\")}`;
    } else if (selected.endsWith(".sh")) {
      cmd = `bash ./${selected}`;
    } else if (selected.endsWith(".py")) {
      cmd = `python ./${selected}`;
    } else if (selected.endsWith(".js") || selected.endsWith(".mjs")) {
      cmd = `node ./${selected}`;
    } else {
      cmd = `cat ./${selected}`;
    }

    if (onRunInTerminal) {
      onRunInTerminal(cmd);
    } else {
      // Fallback: copy command to clipboard
      navigator.clipboard.writeText(cmd);
      setError(`Copied run command to clipboard: ${cmd}`);
      setTimeout(() => setError(""), 3000);
    }
  };

  if (!api) {
    return (
      <div className="flex h-full items-center justify-center p-6 text-center text-xs text-[#8A8D93]">
        The Files pane needs the desktop app. In browser mode use your local editor.
      </div>
    );
  }

  const dirty = content !== original;
  const isMarkdown = selected.endsWith(".md") || selected.endsWith(".markdown");

  const renderTree = (path: string, depth: number): React.ReactNode => {
    const node = nodes[path];
    if (!node?.entries) {
      return node?.loading ? (
        <div className="px-3 py-1 text-[11px] text-[#8A8D93]" style={{ paddingLeft: 12 + depth * 12 }}>
          loading…
        </div>
      ) : null;
    }
    if (node.entries.length === 0) {
      return (
        <div className="px-3 py-3 text-center text-[11px] text-[#8A8D93]">
          {depth === 0 ? "Empty workspace" : "Empty folder"}
        </div>
      );
    }
    return node.entries.map((entry) => (
      <div key={entry.path}>
        <button
          type="button"
          onClick={() => {
            if (entry.dir) {
              setNodes((prev) => ({
                ...prev,
                [entry.path]: {
                  entries: prev[entry.path]?.entries ?? null,
                  open: !(prev[entry.path]?.open ?? false),
                  loading: false,
                },
              }));
              if (!nodes[entry.path]?.entries) void loadDir(entry.path);
            } else {
              void openFile(entry.path);
            }
          }}
          className={`flex w-full items-center gap-1.5 px-2 py-[3px] text-left text-[12px] font-mono transition-colors ${
            selected === entry.path
              ? "border-l-2 border-[#C8102E] bg-white/[0.08] text-white font-medium"
              : "text-[#8A8D93] hover:text-white hover:bg-white/[0.03]"
          }`}
          style={{ paddingLeft: 8 + depth * 12 }}
        >
          {entry.dir ? (
            nodes[entry.path]?.open ? (
              <ChevronDown className="h-3 w-3 shrink-0 text-[#8A8D93]" />
            ) : (
              <ChevronRight className="h-3 w-3 shrink-0 text-[#8A8D93]" />
            )
          ) : (
            <span className="w-3" />
          )}
          {entry.dir ? (
            nodes[entry.path]?.open ? (
              <FolderOpen className="h-3.5 w-3.5 shrink-0 text-amber-400/80" />
            ) : (
              <Folder className="h-3.5 w-3.5 shrink-0 text-amber-400/80" />
            )
          ) : (
            <File className="h-3.5 w-3.5 shrink-0 text-[#8A8D93]" />
          )}
          <span className="truncate">{entry.name}</span>
        </button>
        {entry.dir && nodes[entry.path]?.open ? renderTree(entry.path, depth + 1) : null}
      </div>
    ));
  };

  const editorSurface = (
    <div className="flex h-full min-w-0 flex-1 flex-col bg-background" ref={editorContainerRef} onPaste={handlePaste}>
      {/* Editor Toolbar Header */}
      <div className="flex items-center justify-between gap-2 border-b border-border bg-card/60 backdrop-blur-xs px-2.5 py-1">
        <div className="flex min-w-0 items-center gap-2">
          {!showTree && (
            <button
              type="button"
              title="Open File Explorer (Ctrl+Shift+E)"
              className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors mr-0.5"
              onClick={() => setShowTree(true)}
            >
              <PanelRightOpen className="h-3.5 w-3.5 text-primary" />
            </button>
          )}
          <span className="truncate font-mono text-[11px] text-foreground font-medium">
            {selected || "Select or create a file"}
            {dirty ? <span className="ml-1.5 text-[#C8102E] font-bold">●</span> : null}
          </span>
          {error && (
            <span className="truncate text-[10px] text-red-400 font-mono" title={error}>
              {error}
            </span>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {/* Markdown View Modes (Only visible for .md files) */}
          {isMarkdown && (
            <div className="flex items-center rounded border border-border bg-background p-0.5">
              <button
                type="button"
                title="Raw Editor"
                onClick={() => setMode("edit")}
                className={`flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[10px] transition-colors ${
                  mode === "edit"
                    ? "bg-accent text-foreground font-medium"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <FileCode className="h-3 w-3" />
                <span>Edit</span>
              </button>
              <button
                type="button"
                title="Markdown Review (Preview)"
                onClick={() => setMode("preview")}
                className={`flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[10px] transition-colors ${
                  mode === "preview"
                    ? "bg-[#C8102E]/25 text-[#ff667a] font-medium"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Eye className="h-3 w-3" />
                <span>Review</span>
              </button>
              <button
                type="button"
                title="Split View (Live Edit + Review)"
                onClick={() => setMode("split")}
                className={`flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[10px] transition-colors ${
                  mode === "split"
                    ? "bg-accent text-foreground font-medium"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Columns className="h-3 w-3" />
                <span>Split</span>
              </button>
            </div>
          )}

          {/* Test / Run Action */}
          {selected && (
            <button
              type="button"
              onClick={handleRun}
              title="Execute or test in active terminal"
              className="flex items-center gap-1 rounded border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 font-mono text-[10px] text-emerald-500 hover:bg-emerald-500/20 transition-colors font-medium"
            >
              <Play className="h-3 w-3 fill-current" />
              <span>Test / Run</span>
            </button>
          )}

          {/* Split Folders Button */}
          {/* Split / Folders Toggle Button */}
          <button
            type="button"
            onClick={() => setShowTree((v) => !v)}
            className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-all ${
              showTree
                ? "bg-primary/20 text-foreground font-semibold border border-primary/50 shadow-xs"
                : "text-muted-foreground hover:text-foreground border border-border bg-card hover:bg-accent"
            }`}
            title={showTree ? "Collapse Folders & Files (Ctrl+Shift+E)" : "Split / Show Folders & Files (Ctrl+Shift+E)"}
          >
            <FolderTree className="h-3 w-3 text-amber-400" />
            <span>Split Folders</span>
          </button>

          {/* Save Button */}
          <button
            type="button"
            onClick={() => void save()}
            disabled={saving || !selected || !dirty}
            className={`flex items-center gap-1 rounded px-2 py-0.5 font-mono text-[10px] transition-colors ${
              dirty
                ? "bg-[#C8102E] text-white hover:bg-[#a00d24] shadow-[0_0_8px_rgba(200,16,46,0.3)]"
                : "bg-muted text-muted-foreground opacity-60"
            }`}
            title="Save changes (Ctrl+S)"
          >
            <Save className="h-3 w-3" />
            <span>{saving ? "Saving…" : "Save"}</span>
          </button>
        </div>
      </div>

      {/* Content Body */}
      <div className="relative min-h-0 flex-1 overflow-hidden">
        {!selected ? (
          <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center text-muted-foreground">
            <div className="rounded-full border border-border bg-card p-4 shadow-xs">
              <FileCode className="h-8 w-8 text-muted-foreground/60" />
            </div>
            <p className="max-w-xs text-xs">
              Select a file from the explorer on the right or click <strong className="text-foreground">+ File</strong>{" "}
              / <strong className="text-foreground">+ Note</strong> to create exploit PoCs or notes.
            </p>
          </div>
        ) : mode === "preview" && isMarkdown ? (
          <div className="h-full overflow-y-auto p-4 bg-background">
            <MarkdownPreview content={content} currentFilePath={selected} />
          </div>
        ) : mode === "split" && isMarkdown ? (
          <div className="flex h-full w-full">
            {/* Left: CodeMirror */}
            <div className="h-full w-1/2 border-r border-border overflow-auto">
              <CodeMirror
                value={content}
                height="100%"
                theme={resolvedThemeMode === "dark" ? "dark" : "light"}
                extensions={languageFor(selected)}
                onChange={handleContentChange}
                className="h-full text-xs font-mono"
              />
            </div>
            {/* Right: Rendered Markdown */}
            <div className="h-full w-1/2 overflow-y-auto p-4 bg-background">
              <MarkdownPreview content={content} currentFilePath={selected} />
            </div>
          </div>
        ) : (
          <div className="h-full overflow-auto">
            <CodeMirror
              value={content}
              height="100%"
              theme={resolvedThemeMode === "dark" ? "dark" : "light"}
              extensions={languageFor(selected)}
              onChange={handleContentChange}
              className="h-full text-xs font-mono"
            />
          </div>
        )}
      </div>
    </div>
  );

  const treeSurface = (
    <div className="flex h-full w-full min-w-0 flex-col border-l border-border bg-card/60 backdrop-blur-xs overflow-hidden">
      <div className="flex items-center justify-between gap-1 border-b border-border px-2 py-1 bg-card/80">
        {/* 015 §3: the header shows the resolver's reported root source
            (project / task / engine), not a hardcoded engine-dir label. */}
        <span
          className="flex min-w-0 items-center gap-1"
          title={root ? `${root}${rootSource ? ` (root source: ${rootSource})` : ""}` : undefined}
        >
          <span className="truncate font-mono text-[10px] uppercase tracking-wider text-muted-foreground font-semibold">
            {root ? root.split(/[\\/]/).pop() || "workspace" : "workspace"}
          </span>
          {rootSource && (
            <span className="shrink-0 rounded border border-border bg-muted/40 px-1 py-px font-mono text-[9px] text-muted-foreground">
              {rootSource}
            </span>
          )}
        </span>
        <div className="flex items-center gap-0.5">
          {/* New File Button */}
          <button
            type="button"
            title="Create New File"
            className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors"
            onClick={() => {
              setCreatingType("file");
              setNewItemName("");
            }}
          >
            <FilePlus className="h-3.5 w-3.5" />
          </button>

          {/* New Folder Button */}
          <button
            type="button"
            title="Create New Folder"
            className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors"
            onClick={() => {
              setCreatingType("folder");
              setNewItemName("");
            }}
          >
            <FolderPlus className="h-3.5 w-3.5" />
          </button>

          {/* New Note from Template */}
          <div className="relative">
            <button
              type="button"
              title="Create Note from Security Template"
              className="flex items-center gap-1 rounded bg-[#C8102E]/10 border border-[#C8102E]/30 px-1.5 py-0.5 text-[10px] font-mono text-[#ff667a] hover:bg-[#C8102E]/25 transition-colors"
              onClick={() => setShowTemplates((v) => !v)}
            >
              <Plus className="h-3 w-3" />
              <span>Note</span>
            </button>

            {showTemplates && (
              <div className="absolute right-0 top-full z-50 mt-1 w-56 rounded-lg border border-border bg-card p-1.5 shadow-2xl backdrop-blur-md">
                <div className="px-2 py-1 text-[10px] font-mono uppercase tracking-wider text-muted-foreground">
                  Security Note Templates
                </div>
                {NOTE_TEMPLATES.map((tmpl) => (
                  <button
                    key={tmpl.id}
                    type="button"
                    className="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-xs text-foreground hover:bg-accent transition-colors"
                    onClick={() => createNoteFromTemplate(tmpl)}
                  >
                    <Sparkles className="h-3.5 w-3.5 text-[#C8102E] shrink-0" />
                    <span className="truncate">{tmpl.name}</span>
                  </button>
                ))}
              </div>
            )}
          </div>

          {/* Collapse / Split Button */}
          <button
            type="button"
            title="Collapse File Explorer (Ctrl+Shift+E)"
            className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors ml-0.5"
            onClick={() => setShowTree(false)}
          >
            <PanelRightClose className="h-3.5 w-3.5" />
          </button>

          <button
            type="button"
            title="Refresh Directory"
            className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors"
            onClick={() => {
              setNodes({});
              void loadDir("");
            }}
          >
            <RefreshCw className="h-3 w-3" />
          </button>
        </div>
      </div>

      {/* Inline Creator Input Row */}
      {creatingType && (
        <form
          onSubmit={(e) => void handleCreateItem(e)}
          className="flex items-center gap-1 border-b border-border bg-accent/40 p-1.5 font-mono"
        >
          {creatingType === "file" ? (
            <File className="size-3 text-[#ff4d6a] shrink-0" />
          ) : (
            <Folder className="size-3 text-amber-400 shrink-0" />
          )}
          <input
            autoFocus
            type="text"
            placeholder={creatingType === "file" ? "name.md / script.py" : "folder-name"}
            value={newItemName}
            onChange={(e) => setNewItemName(e.target.value)}
            className="h-5 flex-1 rounded border border-border bg-background px-1.5 text-[10px] text-foreground outline-none focus:border-primary"
          />
          <button
            type="submit"
            disabled={!newItemName.trim()}
            className="rounded bg-primary/20 border border-primary/40 text-primary px-1.5 py-0.5 text-[9px] font-bold hover:bg-primary/30"
          >
            Add
          </button>
          <button
            type="button"
            onClick={() => setCreatingType(null)}
            className="rounded p-0.5 text-muted-foreground hover:text-foreground"
          >
            <X className="size-2.5" />
          </button>
        </form>
      )}

      <div className="min-h-0 flex-1 overflow-auto py-1">{renderTree("", 0)}</div>
    </div>
  );

  return (
    <div className="h-full w-full min-h-0 bg-background text-foreground">
      {showTree ? (
        <PanelGroup orientation="horizontal" className="h-full w-full">
          <Panel id="files-editor-surface" defaultSize="72%" minSize="35%" className="min-w-0">
            {editorSurface}
          </Panel>
          <PanelResizeHandle className="relative w-[4px] bg-border transition-colors hover:bg-primary cursor-col-resize active:bg-primary before:absolute before:inset-y-0 before:-left-1.5 before:-right-1.5 before:z-20" />
          <Panel id="files-tree-surface" defaultSize="28%" minSize="200px" maxSize="55%" className="min-w-0">
            {treeSurface}
          </Panel>
        </PanelGroup>
      ) : (
        <div className="h-full w-full min-w-0">{editorSurface}</div>
      )}
    </div>
  );
}
