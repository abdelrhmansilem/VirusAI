import { get } from "./core";

export const systemApi = {
  // Backend application version (injected via ldflags at release, default "dev").
  health: () => get<{ ok: boolean; service: string; version: string; latest_version?: string }>("/health"),
};
