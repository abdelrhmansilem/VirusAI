package db

// 020b T018 / FR-014: the candidates a duplicate check is made against.
//
// The lookup is by root-cause key, which is cheap and explainable, and it never
// spans a project boundary: a finding in another project is not the same defect
// even when it reads the same, because the reader of this report cannot act on
// that one.

import (
	"context"
	"database/sql"
	"errors"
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

// LinkRootCause records the 020 root-cause key on a candidate and points it at
// the earliest finding in the same task that already carries it (021 T025).
//
// This is the same key the review path uses, so an imported finding and a
// reported one meet in the same place: the importer does not get its own notion
// of "the same defect". A task id of 0 has nothing to compare against and only
// stores the key.
func (d *DB) LinkRootCause(ctx context.Context, findingID, taskID int64, key string) (int64, error) {
	if key == "" || findingID <= 0 {
		return 0, nil
	}
	if _, err := d.Exec(
		`UPDATE findings SET root_cause_key=$2 WHERE id=$1 AND COALESCE(root_cause_key,'')=''`,
		findingID, key); err != nil {
		return 0, err
	}
	if taskID <= 0 {
		return 0, nil
	}
	var canonical int64
	err := d.QueryRow(
		`SELECT id FROM findings WHERE task_id=$1 AND root_cause_key=$2 AND id <> $3 ORDER BY id LIMIT 1`,
		taskID, key, findingID).Scan(&canonical)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	if _, err := d.Exec(
		`UPDATE findings SET canonical_finding_id=$2, dedupe_model='exact-root-cause', dedupe_reason=$3 WHERE id=$1`,
		findingID, canonical, fmt.Sprintf("same root-cause key as finding %d", canonical)); err != nil {
		return 0, err
	}
	return canonical, nil
}
