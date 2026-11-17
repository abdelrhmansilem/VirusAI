import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface ContextSources {
  terminal: boolean;
  browser: boolean;
  file: boolean;
  traffic: boolean;
  findings: boolean;
  tasks: boolean;
}

interface OmniAgentState {
  isOpen: boolean;
  isExpanded: boolean;
  autoSync: boolean;
  sources: ContextSources;

  // Live Perception Buffers
  terminalBuffer: string;
  activeBrowserUrl: string;
  activeBrowserTitle: string;
  activeFilePath: string;
  activeFileContent: string;
  injectedPrompt: string;

  // Registered Action Callbacks
  runTerminalHandler: ((cmd: string) => void) | null;
  navigateBrowserHandler: ((url: string) => void) | null;

  // Actions
  setOpen: (open: boolean) => void;
  toggleOpen: () => void;
  setExpanded: (expanded: boolean) => void;
  setAutoSync: (sync: boolean) => void;
  toggleSource: (key: keyof ContextSources) => void;
  setAllSources: (enabled: boolean) => void;
  
  setTerminalBuffer: (buf: string) => void;
  setBrowserContext: (url: string, title?: string) => void;
  setFileContext: (path: string, content: string) => void;
  setInjectedPrompt: (prompt: string) => void;

  registerHandlers: (handlers: {
    runTerminal?: (cmd: string) => void;
    navigateBrowser?: (url: string) => void;
  }) => void;
}

export const useOmniAgentStore = create<OmniAgentState>()(
  persist(
    (set) => ({
      isOpen: false,
      isExpanded: false,
      autoSync: true,
      sources: {
        terminal: true,
        browser: true,
        file: true,
        traffic: true,
        findings: true,
        tasks: true,
      },

      terminalBuffer: "",
      activeBrowserUrl: "https://www.google.com/",
      activeBrowserTitle: "Active Browser",
      activeFilePath: "",
      activeFileContent: "",
      injectedPrompt: "",

      runTerminalHandler: null,
      navigateBrowserHandler: null,

      setOpen: (open) => set({ isOpen: open }),
      toggleOpen: () => set((state) => ({ isOpen: !state.isOpen })),
      setExpanded: (isExpanded) => set({ isExpanded }),
      setAutoSync: (autoSync) => set({ autoSync }),

      toggleSource: (key) =>
        set((state) => ({
          sources: {
            ...state.sources,
            [key]: !state.sources[key],
          },
        })),

      setAllSources: (enabled) =>
        set({
          sources: {
            terminal: enabled,
            browser: enabled,
            file: enabled,
            traffic: enabled,
            findings: enabled,
            tasks: enabled,
          },
        }),

      setTerminalBuffer: (terminalBuffer) =>
        set((state) => (state.terminalBuffer === terminalBuffer ? state : { terminalBuffer })),

      setBrowserContext: (activeBrowserUrl, activeBrowserTitle = "Active Browser") =>
        set((state) =>
          state.activeBrowserUrl === activeBrowserUrl && state.activeBrowserTitle === activeBrowserTitle
            ? state
            : { activeBrowserUrl, activeBrowserTitle },
        ),

      setFileContext: (activeFilePath, activeFileContent) =>
        set((state) =>
          state.activeFilePath === activeFilePath && state.activeFileContent === activeFileContent
            ? state
            : { activeFilePath, activeFileContent },
        ),

      setInjectedPrompt: (injectedPrompt) =>
        set((state) => (state.injectedPrompt === injectedPrompt ? state : { injectedPrompt })),

      registerHandlers: ({ runTerminal, navigateBrowser }) =>
        set((state) => {
          const run = runTerminal ?? null;
          const nav = navigateBrowser ?? null;
          if (state.runTerminalHandler === run && state.navigateBrowserHandler === nav) {
            return state;
          }
          return {
            runTerminalHandler: run,
            navigateBrowserHandler: nav,
          };
        }),
    }),
    {
      name: "virusai-omni-agent-storage",
      partialize: (state) => ({
        autoSync: state.autoSync,
        sources: state.sources,
      }),
    },
  ),
);
