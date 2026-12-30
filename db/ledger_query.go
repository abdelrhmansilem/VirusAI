package db

// Phase 024 T022: reading the ledger back, grouped by root cause.
//
// The manager's question is not "what candidates exist" but "what did we find,
// and who found it twice". Grouping by root cause answers that directly: one
// group per cause, and inside it every candidate that shares the wording, with
// the actors who submitted it attached. Two candidates in one group are usually
// the same cause reported against two targets, which is a decision for a human
// rather than something this query should merge.

import (
	"context"
	"encoding/json"
	"sort"
	"time"
)

// LedgerActor is one submission of a candidate.
type LedgerActor struct {
	Actor        string    `json:"actor"`
	Role         string    `json:"role"`
	DedupOutcome string    `json:"dedup_outcome"`
	Note         string    `json:"note,omitempty"`
	At           time.Time `json:"at"`
}

// LedgerCandidate is one candidate with everyone who submitted it.
type LedgerCandidate struct {
	ID          int64         `json:"id"`
	DedupKey    string        `json:"dedup_key"`
	Class       string        `json:"class"`
	Target      string        `json:"target"`
	OwnerRole   string        `json:"owner_role"`
	State       string        `json:"state"`
	Evidence    []string      `json:"evidence"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Submissions []LedgerActor `json:"submissions"`
}

// LedgerGroup is one root cause and every candidate that shares it.
type LedgerGroup struct {
	RootCause  string            `json:"root_cause"`
	Candidates []LedgerCandidate `json:"candidates"`
}

// LedgerView is the whole grouped ledger.
type LedgerView struct {
	Groups             []LedgerGroup `json:"groups"`
	TotalCandidates    int           `json:"total_candidates"`
	TotalSubmissions   int           `json:"total_submissions"`
	UngroupedRootCause string        `json:"-"` // internal: candidates with no root cause
}

// ListLedgerByRootCause returns every candidate, grouped by its root cause, with
// its submissions attached. Candidates with an empty root cause are grouped
// together under an empty key and are counted in TotalCandidates like the rest:
// dropping them would make the ledger's totals disagree with the table.
func (d *DB) ListLedgerByRootCause(ctx context.Context) (*LedgerView, error) {
	rows, err := d.QueryContext(ctx, `
SELECT id, dedup_key, class, target, root_cause, owner_role, state, evidence, created_at, updated_at
FROM candidates ORDER BY root_cause, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type row struct {
		candidate LedgerCandidate
		rootCause string
	}
	var ordered []row
	byID := make(map[int64]int, 64)
	for rows.Next() {
		var r row
		var evidence []byte
		if err := rows.Scan(&r.candidate.ID, &r.candidate.DedupKey, &r.candidate.Class, &r.candidate.Target,
			&r.rootCause, &r.candidate.OwnerRole, &r.candidate.State, &evidence,
			&r.candidate.CreatedAt, &r.candidate.UpdatedAt); err != nil {
			return nil, err
		}
		r.candidate.Evidence = []string{}
		if len(evidence) > 0 {
			_ = json.Unmarshal(evidence, &r.candidate.Evidence)
		}
		r.candidate.Submissions = []LedgerActor{}
		byID[r.candidate.ID] = len(ordered)
		ordered = append(ordered, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	subRows, err := d.QueryContext(ctx, `
SELECT candidate_id, actor, role, dedup_outcome, note, created_at
FROM ledger_submissions ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer subRows.Close()

	totalSubmissions := 0
	for subRows.Next() {
		var candidateID int64
		var a LedgerActor
		if err := subRows.Scan(&candidateID, &a.Actor, &a.Role, &a.DedupOutcome, &a.Note, &a.At); err != nil {
			return nil, err
		}
		idx, ok := byID[candidateID]
		if !ok {
			// A submission whose candidate is gone cannot exist: the foreign key
			// cascades. Skip rather than invent a candidate for it.
			continue
		}
		ordered[idx].candidate.Submissions = append(ordered[idx].candidate.Submissions, a)
		totalSubmissions++
	}
	if err := subRows.Err(); err != nil {
		return nil, err
	}

	view := &LedgerView{
		Groups:           []LedgerGroup{},
		TotalCandidates:  len(ordered),
		TotalSubmissions: totalSubmissions,
	}
	index := make(map[string]int, 8)
	for _, r := range ordered {
		idx, ok := index[r.rootCause]
		if !ok {
			index[r.rootCause] = len(view.Groups)
			view.Groups = append(view.Groups, LedgerGroup{RootCause: r.rootCause, Candidates: []LedgerCandidate{}})
			idx = len(view.Groups) - 1
		}
		view.Groups[idx].Candidates = append(view.Groups[idx].Candidates, r.candidate)
	}
	// The SQL orders by root cause already; sort defensively so the response is
	// stable even if a later change drops that ORDER BY.
	sort.SliceStable(view.Groups, func(i, j int) bool { return view.Groups[i].RootCause < view.Groups[j].RootCause })
	return view, nil
}
