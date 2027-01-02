import { get, post } from "./core";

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

// 021 T027: what the panel lists under the preflight. A scan row is the operator's
// record of what was started and under which policy; an import row is what the
// importer did with that run's findings, including a refusal.
export interface StrixScan {
  id: number;
  task_id: number;
  engine: string;
  status: string;
  policy: string;
  mode: string;
  targets: string[];
  run_dir: string;
  error: string;
  started_by: string;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  is_live: boolean;
  target_count: number;
}

export interface StrixImport {
  id: number;
  scan_id: number;
  source: string;
  external_key: string;
  finding_id: number;
  status: string;
  reason: string;
  finding_name: string;
  severity: string;
  lifecycle_state: string;
  created_at: string;
}

// 021 T032: the two writes the panel offers. Both are an operator's own action -
// nothing on this page fires them on load - and both answer with what the server
// actually did, including the refusal it gave.
export interface StrixStartBody {
  task_id: number;
  targets: string[];
  scope_assertion: string;
  mode?: string;
  budget?: number;
  timeout_seconds?: number;
}

export interface StrixStartResult {
  id: number;
  scan_id: string;
  status: string;
  policy: string;
  pid: number;
  pgid: number;
  run_dir: string;
  state: string;
}

export interface StrixCancelResult {
  id: number;
  scan_id: string;
  status: string;
  signal: string;
  stopped: boolean;
  audit_written: boolean;
  reason?: string;
}

export const strixApi = {
  strixPreflight: () => get<StrixPreflight>("/settings/strix"),
  strixScans: () => get<{ scans: StrixScan[]; limit: number }>("/strix/scans"),
  strixImports: () => get<{ imports: StrixImport[]; limit: number }>("/strix/imports"),
  strixStartScan: (body: StrixStartBody) => post<StrixStartResult>("/strix/scans", body),
  strixCancelScan: (id: number) => post<StrixCancelResult>(`/strix/scans/${id}/cancel`),
};
