package db

// 020b T018 / FR-014: the candidates a duplicate check is made against.
//
// The lookup is by root-cause key, which is cheap and explainable, and it never
// spans a project boundary: a finding in another project is not the same defect
// even when it reads the same, because the reader of this report cannot act on
// that one.

import (
	"context"
	"fmt"
)

// DedupeCandidate is one existing finding a new one might duplicate.
type DedupeCandidate struct {
	ID        int64
	VulnClass string
	Name      string
	Severity  string
	Summary   string
}

// FindDedupeCandidates returns the findings that share a root-cause key, newest
// first, excluding the finding being written.
func (d *DB) FindDedupeCandidates(ctx context.Context, key string, taskID, excludeID int64, limit int) ([]DedupeCandidate, error) {
	if key == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 20 {
		limit = 5
	}
	q := `SELECT id, vulnclass, COALESCE(name,''), severity, COALESCE(summary,'')
	      FROM findings WHERE root_cause_key=$1 AND id <> $2`
	args := []any{key, excludeID}
	if taskID > 0 {
		q += fmt.Sprintf(" AND task_id=$%d", len(args)+1)
		args = append(args, taskID)
	}
	q += fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args)+1)
	args = append(args, limit)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DedupeCandidate
	for rows.Next() {
		var c DedupeCandidate
		if err := rows.Scan(&c.ID, &c.VulnClass, &c.Name, &c.Severity, &c.Summary); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
