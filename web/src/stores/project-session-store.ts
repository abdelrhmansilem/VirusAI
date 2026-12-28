import { create } from "zustand";
import { persist } from "zustand/middleware";

import { api } from "@/lib/api";

export interface BrowserTab {
  id: string;
  url: string;
  label: string;
}

export interface TerminalTab {
  id: string;
  profile: string;
  label: string;
}

type HostOS = "windows" | "linux" | "darwin" | "unknown";

// Module-level cache of the engine (Go runtime.GOOS) OS read once from
// GET /api/health. Navigator is only a fallback when this is unavailable.
let cachedEngineOS: HostOS | null = null;
let engineOSFetchStarted = false;

function hostOS(): HostOS {
  if (typeof navigator === "undefined") return "unknown";
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } };
  const platform =
    `${nav.userAgentData?.platform ?? ""} ${navigator.platform ?? ""} ${navigator.userAgent}`.toLowerCase();
  if (platform.includes("win")) return "windows";
  if (platform.includes("mac")) return "darwin";
  if (platform.includes("linux") || platform.includes("x11")) return "linux";
  return "unknown";
}

function resolveDefaultOS(explicit?: HostOS): HostOS {
  if (explicit) return explicit;
  if (cachedEngineOS) return cachedEngineOS;
  return hostOS();
}

export function defaultTerminalTab(os?: HostOS): TerminalTab {
  const resolved = resolveDefaultOS(os);
  if (resolved === "linux" || resolved === "darwin") {
    return { id: "term-1", profile: "shell", label: "Shell" };
  }
  return { id: "term-1", profile: "powershell", label: "PowerShell" };
}

export interface ProjectSession {
  browserTabs: BrowserTab[];
  activeBrowserTab: string;
  terminalTabs: TerminalTab[];
  activeTerminalTab: string;
  activeFilePath?: string;
  activeFileContent?: string;
  terminalHistory: string[];
  conversationId?: number | null;
  isDirty?: boolean;
  savedAt?: string;
}

const DEFAULT_SESSION: ProjectSession = {
  browserTabs: [{ id: "browser-1", url: "about:blank", label: "New Tab" }],
  activeBrowserTab: "browser-1",
  terminalTabs: [defaultTerminalTab()],
  activeTerminalTab: "term-1",
  activeFilePath: "",
  activeFileContent: "",
  terminalHistory: [],
  conversationId: null,
  isDirty: false,
};

interface ProjectSessionStoreState {
  /** sessions keyed by taskId */
  sessions: Record<string, ProjectSession>;
  currentTaskId: string;

  /** Engine (Go) OS read once from /api/health; null until loaded. */
  engineOS: HostOS | null;
  ensureEngineOS: () => void;

  /** Current session helpers (derived from sessions[currentTaskId]) */
  getCurrentSession: () => ProjectSession;

  /** Switch to a new project – auto-saves current, restores or creates session for newTaskId */
  switchProject: (newTaskId: string) => void;

  /** Persist the current session state from the IDE */
  saveSession: (taskId: string, partial: Partial<ProjectSession>) => void;

  /** Update browser tabs for current project */
  setBrowserTabs: (tabsOrFn: BrowserTab[] | ((prev: BrowserTab[]) => BrowserTab[])) => void;
  setActiveBrowserTab: (id: string) => void;

  /** Update terminal tabs for current project */
  setTerminalTabs: (tabsOrFn: TerminalTab[] | ((prev: TerminalTab[]) => TerminalTab[])) => void;
  setActiveTerminalTab: (id: string) => void;

  /** Update active file for current project */
  setActiveFile: (path: string, content: string) => void;

  /** Update active AI conversation for current project */
  setConversationId: (id: number | null) => void;

  /** Mark dirty status */
  markDirty: (dirty?: boolean) => void;

  /** Append a command to terminal history (capped at 50) */
  appendTerminalHistory: (cmd: string) => void;
}

export const useProjectSessionStore = create<ProjectSessionStoreState>()(
  persist(
    (set, get) => ({
      sessions: {},
      currentTaskId: "",
      engineOS: null,

      ensureEngineOS: () => {
        if (typeof window === "undefined") return;
        const current = get().engineOS;
        if (current && current !== "unknown") return;
        if (engineOSFetchStarted) return;
        engineOSFetchStarted = true;
        void (async () => {
          try {
            const res = await api.health();
            const os = (res?.os ?? "").toLowerCase();
            const mapped: HostOS =
              os === "windows" ? "windows" : os === "darwin" ? "darwin" : os === "linux" ? "linux" : "unknown";
            if (mapped !== "unknown") {
              cachedEngineOS = mapped;
              set({ engineOS: mapped });
            } else {
              engineOSFetchStarted = false;
            }
          } catch {
            engineOSFetchStarted = false;
          }
        })();
      },

      getCurrentSession: () => {
        const { sessions, currentTaskId } = get();
        return sessions[currentTaskId] ?? { ...DEFAULT_SESSION };
      },

      switchProject: (newTaskId: string) => {
        const { sessions, currentTaskId } = get();
        if (newTaskId === currentTaskId) return;

        // Restore or create a fresh default session for the new project
        const newSession: ProjectSession = sessions[newTaskId] ?? {
          ...DEFAULT_SESSION,
          browserTabs: [{ id: `browser-${Date.now()}`, url: "about:blank", label: "New Tab" }],
          activeBrowserTab: `browser-${Date.now()}`,
          terminalTabs: [{ ...defaultTerminalTab(), id: `term-${Date.now()}` }],
          activeTerminalTab: `term-${Date.now()}`,
          isDirty: false,
        };

        set((state) => ({
          currentTaskId: newTaskId,
          sessions: {
            ...state.sessions,
            [newTaskId]: newSession,
          },
        }));
      },

      saveSession: (taskId, partial) => {
        if (!taskId) return;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [taskId]: {
              ...(state.sessions[taskId] ?? { ...DEFAULT_SESSION }),
              ...partial,
              isDirty: false,
              savedAt: new Date().toISOString(),
            },
          },
        }));
      },

      setBrowserTabs: (tabsOrFn) => {
        const { currentTaskId, sessions } = get();
        if (!currentTaskId) return;
        const current = sessions[currentTaskId]?.browserTabs ?? DEFAULT_SESSION.browserTabs;
        const nextTabs = typeof tabsOrFn === "function" ? tabsOrFn(current) : tabsOrFn;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              browserTabs: nextTabs,
              isDirty: true,
            },
          },
        }));
      },

      setActiveBrowserTab: (id) => {
        const { currentTaskId } = get();
        if (!currentTaskId) return;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              activeBrowserTab: id,
            },
          },
        }));
      },

      setTerminalTabs: (tabsOrFn) => {
        const { currentTaskId, sessions } = get();
        if (!currentTaskId) return;
        const current = sessions[currentTaskId]?.terminalTabs ?? DEFAULT_SESSION.terminalTabs;
        const nextTabs = typeof tabsOrFn === "function" ? tabsOrFn(current) : tabsOrFn;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              terminalTabs: nextTabs,
              isDirty: true,
            },
          },
        }));
      },

      setActiveTerminalTab: (id) => {
        const { currentTaskId } = get();
        if (!currentTaskId) return;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              activeTerminalTab: id,
            },
          },
        }));
      },

      setActiveFile: (filePath, fileContent) => {
        const { currentTaskId } = get();
        if (!currentTaskId) return;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              activeFilePath: filePath,
              activeFileContent: fileContent,
              isDirty: true,
            },
          },
        }));
      },

      setConversationId: (id) => {
        const { currentTaskId } = get();
        if (!currentTaskId) return;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              conversationId: id,
              isDirty: true,
            },
          },
        }));
      },

      markDirty: (dirty = true) => {
        const { currentTaskId } = get();
        if (!currentTaskId) return;
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              isDirty: dirty,
            },
          },
        }));
      },

      appendTerminalHistory: (cmd) => {
        const { currentTaskId, sessions } = get();
        if (!currentTaskId) return;
        const existing = sessions[currentTaskId]?.terminalHistory ?? [];
        const updated = [...existing, cmd].slice(-50);
        set((state) => ({
          sessions: {
            ...state.sessions,
            [currentTaskId]: {
              ...(state.sessions[currentTaskId] ?? { ...DEFAULT_SESSION }),
              terminalHistory: updated,
            },
          },
        }));
      },
    }),
    {
      name: "virusai-project-sessions",
      partialize: (state) => ({ sessions: state.sessions }),
    },
  ),
);

// One-time engine OS read on the client (SSR-safe: guarded by window check).
if (typeof window !== "undefined") {
  queueMicrotask(() => {
    try {
      useProjectSessionStore.getState().ensureEngineOS();
    } catch {
      // ignore
    }
  });
}
