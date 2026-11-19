package db

import (
	"fmt"
	"time"
)

// Coverage states (FR-009). "untested" is an honest gap, never a pass; a
// "blocked" row is likewise not a pass. Unknown states are rejected here, at
// the server boundary, before a row can be written or counted.
const (
	CoverageTested        = "tested"
	CoverageNotApplicable = "not_applicable"
	CoverageBlocked       = "blocked"
	CoverageUntested      = "untested"
)

var coverageStates = [...]string{CoverageTested, CoverageNotApplicable, CoverageBlocked, CoverageUntested}

// ValidCoverageState reports whether s is a known coverage state.
func ValidCoverageState(s string) bool {
	for _, state := range coverageStates {
		if s == state {
			return true
		}
	}
	return false
}

// CoverageRow is one (task, asset, class) cell of the coverage matrix.
type CoverageRow struct {
	TaskID    int64
	Asset     string
	Class     string
	State     string
	Reason    string
	UpdatedAt time.Time
}

// CoverageCounts is a per-class or per-asset tally.
type CoverageCounts struct {
	Tested        int
	NotApplicable int
	Blocked       int
	Untested      int
	Total         int
}

func (c *CoverageCounts) add(state string) {
	c.Total++
	switch state {
	case CoverageTested:
		c.Tested++
	case CoverageNotApplicable:
		c.NotApplicable++
	case CoverageBlocked:
		c.Blocked++
	case CoverageUntested:
		c.Untested++
	}
}

// CoverageSummary is the manager view (plan.md section 7): overall totals plus
// a sum per class and per asset. No bucket is unattributed: every row lands in
// exactly one state counter of both its class and its asset.
type CoverageSummary struct {
	Tested        int
	NotApplicable int
	Blocked       int
	Untested      int
	Total         int
	ByClass       map[string]CoverageCounts
	ByAsset       map[string]CoverageCounts
}

func (s *CoverageSummary) add(state string) {
	s.Total++
	switch state {
	case CoverageTested:
		s.Tested++
	case CoverageNotApplicable:
		s.NotApplicable++
	case CoverageBlocked:
		s.Blocked++
	case CoverageUntested:
		s.Untested++
	}
}

// UpsertCoverage sets one cell. Unknown states are refused server-side.
func (d *DB) UpsertCoverage(taskID int64, asset, class, state, reason string) error {
	if !ValidCoverageState(state) {
		return fmt.Errorf("unknown coverage state %q (want one of %v)", state, coverageStates)
	}
	_, err := d.Exec(`
INSERT INTO coverage(task_id, asset, class, state, reason)
VALUES ($1, $2, $3, $4, NULLIF($5, ''))
ON CONFLICT (task_id, asset, class) DO UPDATE
SET state = EXCLUDED.state, reason = EXCLUDED.reason, updated_at = now()`,
		taskID, asset, class, state, reason)
	return err
}

// SeedCoverageMatrix inserts one "untested" row per asset x class. Existing
// cells are never overwritten, so a tester's result survives re-planning.
func (d *DB) SeedCoverageMatrix(taskID int64, assets, classes []string) error {
	for _, asset := range assets {
		for _, class := range classes {
			_, err := d.Exec(`
INSERT INTO coverage(task_id, asset, class, state)
VALUES ($1, $2, $3, $4)
ON CONFLICT (task_id, asset, class) DO NOTHING`, taskID, asset, class, CoverageUntested)
			if err != nil {
				return fmt.Errorf("seed coverage %q/%q: %w", asset, class, err)
			}
		}
	}
	return nil
}

// ListCoverage returns every cell of one task's matrix, ordered by asset/class.
func (d *DB) ListCoverage(taskID int64) ([]CoverageRow, error) {
	rows, err := d.Query(`
SELECT task_id, asset, class, state, COALESCE(reason, ''), updated_at
FROM coverage WHERE task_id=$1 ORDER BY asset, class`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CoverageRow
	for rows.Next() {
		var r CoverageRow
		if err := rows.Scan(&r.TaskID, &r.Asset, &r.Class, &r.State, &r.Reason, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CoverageSummary sums one task's matrix per class and per asset. A row whose
// stored state is outside the whitelist is a hard error (no silent bucket).
func (d *DB) CoverageSummary(taskID int64) (*CoverageSummary, error) {
	rows, err := d.Query(`SELECT asset, class, state FROM coverage WHERE task_id=$1`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &CoverageSummary{ByClass: map[string]CoverageCounts{}, ByAsset: map[string]CoverageCounts{}}
	for rows.Next() {
		var asset, class, state string
		if err := rows.Scan(&asset, &class, &state); err != nil {
			return nil, err
		}
		if !ValidCoverageState(state) {
			return nil, fmt.Errorf("coverage row task=%d asset=%q class=%q has unknown state %q", taskID, asset, class, state)
		}
		out.add(state)
		bc := out.ByClass[class]
		bc.add(state)
		out.ByClass[class] = bc
		ba := out.ByAsset[asset]
		ba.add(state)
		out.ByAsset[asset] = ba
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
