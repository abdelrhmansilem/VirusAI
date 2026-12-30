package server

// Phase 024 T022: the grouped ledger, as an endpoint.
//
// The response shape is documented here because it is what the ledger view
// (T023) renders and what an operator reads:
//
//	{
//	  "groups": [
//	    {
//	      "root_cause": "the q parameter is concatenated",
//	      "candidates": [
//	        {
//	          "id": 1,
//	          "dedup_key": "cand:9f2c...",
//	          "class": "sqli",
//	          "target": "https://app.example/search",
//	          "owner_role": "family-injection",
//	          "state": "candidate",
//	          "evidence": ["evidence/req-1.txt"],
//	          "created_at": "2026-12-30T14:00:00Z",
//	          "updated_at": "2026-12-30T14:05:00Z",
//	          "submissions": [
//	            {"actor": "recon-a", "role": "recon", "dedup_outcome": "new", "at": "..."},
//	            {"actor": "family-injection-b", "role": "family-injection", "dedup_outcome": "duplicate", "at": "..."}
//	          ]
//	        }
//	      ]
//	    }
//	  ],
//	  "total_candidates": 3,
//	  "total_submissions": 4
//	}
//
// Groups are ordered by root cause and candidates inside a group by creation, so
// two reads of an unchanged ledger return the same document. An empty ledger is
// an empty `groups` array, not null.

import (
	"net/http"
)

// ledgerCandidates serves GET /api/ledger/candidates.
func (s *Server) ledgerCandidates(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.PG() == nil {
		writeErr(w, http.StatusServiceUnavailable, "the ledger needs a database")
		return
	}
	view, err := s.m.PG().ListLedgerByRootCause(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}
