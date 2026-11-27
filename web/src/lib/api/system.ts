import { get } from "./core";

// The engine OS (Go runtime.GOOS, e.g. "windows" | "linux" | "darwin") is the OS
// the terminal will actually run on, which is not necessarily the browser's OS
// when the UI is opened from another machine. Optional fields because the
// unauthenticated health response omits service/version.
export const systemApi = {
  // Backend application version (injected via ldflags at release, default "dev").
  health: () =>
    get<{ ok: boolean; service?: string; version?: string; os?: string; latest_version?: string }>("/health"),
};
