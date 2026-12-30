import type { LedgerView } from "@/lib/types";

import { get } from "./core";

export const ledgerApi = {
  // 024 T023: the candidate ledger grouped by root cause. Read-only: candidates
  // arrive through the ledger submit endpoint, which the engine's tools call.
  candidates: () => get<LedgerView>("/ledger/candidates"),
};
