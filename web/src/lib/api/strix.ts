import { get } from "./core";

// 021 T003: the external engine's preflight, as the panel reads it. Read-only by
// design: enabling the capability is an explicit operator write, never something
// a page load does on the operator's behalf.
export interface StrixCheck {
  name: string;
  ok: boolean;
  detail: string;
}

export interface StrixConfig {
  enabled: boolean;
  policy: string;
  docker_path: string;
  strix_path: string;
  provider_profile: string;
  max_concurrent: number;
}

export interface StrixPreflight {
  config: StrixConfig;
  docker: StrixCheck;
  binary: StrixCheck;
  disabled_reason: string;
}

export const strixApi = {
  strixPreflight: () => get<StrixPreflight>("/settings/strix"),
};
