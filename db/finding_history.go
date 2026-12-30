package db

// 020b T016/T017 / FR-012, FR-013: the append-only history of a finding.
//
// findings.status and the finding's columns hold the current value. Neither can
// answer "who closed this as informational, and why" or "what did the severity
// look like before someone revised it", and a report that cannot answer those is
// a report nobody can audit. Two tables carry that: finding_triage_events for
// status moves, finding_update_history for everything else.
//
// Both are written inside the same transaction as the change they describe, so
// there is no window where the current value has moved and the history has not.
// Neither table is ever updated or deleted by this package: a history that can be
// edited is not a history.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// TriageEvent is one status move, as it is stored and as it is read back.
type TriageEvent struct {
	ID         int64  `json:"id"`
	FindingID  int64  `json:"finding_id"`
	FromStatus string `json:"from_status"`
	ToStatus   string `json:"to_status"`
	Actor      string `json:"actor"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"created_at"`
}

// appendTriageEventTx writes one status move. An empty to_status is refused: a
// history row that does not say where the finding went is noise.
func appendTriageEventTx(ctx context.Context, tx *sql.Tx, findingID int64, from, to, actor, reason string) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("a triage event needs a target status")
	}
	if !ValidFindingStatus(to) {
		return fmt.Errorf("%q is not a finding status", to)
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO finding_triage_events(finding_id, from_status, to_status, actor, reason)
VALUES($1,$2,$3,$4,$5)`, findingID, strings.TrimSpace(from), to, strings.TrimSpace(actor), strings.TrimSpace(reason))
	return err
}

// SetFindingStatusBy moves one finding's triage status and records who moved it
// and why. A move to the status it already holds writes no history row: the
// history is a record of changes, not of calls.
func (d *DB) SetFindingStatusBy(ctx context.Context, id int64, status, actor, reason string) (int64, error) {
	status = strings.TrimSpace(status)
	if !ValidFindingStatus(status) {
		return 0, fmt.Errorf("%q is not a finding status", status)
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(status,'') FROM findings WHERE id=$1 FOR UPDATE`, id).Scan(&current); err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	if current == status {
		return 0, nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE findings SET status=$1 WHERE id=$2`, status, id)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := appendTriageEventTx(ctx, tx, id, current, status, actor, reason); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// TriageEvents returns a finding's status history, newest first.
func (d *DB) TriageEvents(ctx context.Context, findingID int64, limit int) ([]TriageEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.QueryContext(ctx, `
SELECT id, finding_id, from_status, to_status, actor, reason, to_char(created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
FROM finding_triage_events WHERE finding_id=$1 ORDER BY id DESC LIMIT $2`, findingID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TriageEvent
	for rows.Next() {
		var e TriageEvent
		if err := rows.Scan(&e.ID, &e.FindingID, &e.FromStatus, &e.ToStatus, &e.Actor, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// reviableColumns is the closed set of fields a revision may change. Anything
// else is refused rather than silently ignored: a caller that thinks it changed
// something has to learn that it did not.
var reviableColumns = map[string]string{
	"name":            "name",
	"severity":        "severity",
	"summary":         "summary",
	"cvss_vector":     "cvss_vector",
	"cvss_score":      "cvss_score",
	"cwe_id":          "cwe_id",
	"confidence":      "confidence",
	"proof_basis":     "proof_basis",
	"counterevidence": "counterevidence",
	"report":          "report",
}

// UpdateHistory is one revision, as it is stored and read back.
type UpdateHistory struct {
	ID        int64          `json:"id"`
	FindingID int64          `json:"finding_id"`
	Changes   map[string]any `json:"changes"`
	Actor     string         `json:"actor"`
	Reason    string         `json:"reason"`
	CreatedAt string         `json:"created_at"`
}

// ReviseFinding applies a set of field changes and appends one history row
// describing exactly what moved (FR-013).
//
// The changes map holds only the fields the caller wants to set; the history row
// records each one as {"from": ..., "to": ...} for the fields that actually
// differed. A revision that changes nothing writes no history row.
func (d *DB) ReviseFinding(ctx context.Context, findingID int64, changes map[string]any, actor, reason string) (map[string]any, error) {
	if len(changes) == 0 {
		return nil, fmt.Errorf("a revision needs at least one change")
	}
	cols := make([]string, 0, len(changes))
	for field := range changes {
		col, ok := reviableColumns[strings.ToLower(strings.TrimSpace(field))]
		if !ok {
			return nil, fmt.Errorf("%q cannot be revised; allowed fields are %s", field, strings.Join(reviableFields(), ", "))
		}
		cols = append(cols, col)
	}
	sort.Strings(cols)

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	current := map[string]any{}
	row := tx.QueryRowContext(ctx, `
SELECT name, severity, summary, cvss_vector, cvss_score, cwe_id, confidence, proof_basis, counterevidence, report
FROM findings WHERE id=$1 FOR UPDATE`, findingID)
	var name, severity, summary, vector, cwe, confidence, proofBasis, counterevidence, report string
	var score sql.NullFloat64
	if err := row.Scan(&name, &severity, &summary, &vector, &score, &cwe, &confidence, &proofBasis, &counterevidence, &report); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("finding %d does not exist", findingID)
		}
		return nil, err
	}
	current["name"], current["severity"], current["summary"] = name, severity, summary
	current["cvss_vector"], current["cwe_id"], current["confidence"] = vector, cwe, confidence
	current["proof_basis"], current["counterevidence"], current["report"] = proofBasis, counterevidence, report
	if score.Valid {
		current["cvss_score"] = score.Float64
	}

	moved := map[string]any{}
	var sets []string
	var args []any
	for _, col := range cols {
		field := col
		newValue := changes[field]
		if newValue == nil {
			// Tolerate the caller's own casing.
			for k, v := range changes {
				if strings.EqualFold(strings.TrimSpace(k), field) {
					newValue = v
				}
			}
		}
		if sameValue(current[field], newValue) {
			continue
		}
		moved[field] = map[string]any{"from": current[field], "to": newValue}
		args = append(args, newValue)
		sets = append(sets, fmt.Sprintf("%s=$%d", col, len(args)))
	}
	if len(moved) == 0 {
		return map[string]any{}, nil
	}
	args = append(args, findingID)
	if _, err := tx.ExecContext(ctx, "UPDATE findings SET "+strings.Join(sets, ", ")+fmt.Sprintf(" WHERE id=$%d", len(args)), args...); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(moved)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO finding_update_history(finding_id, changes, actor, reason) VALUES($1,$2,$3,$4)`,
		findingID, string(payload), strings.TrimSpace(actor), strings.TrimSpace(reason)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return moved, nil
}

// UpdateHistoryFor returns a finding's revision history, newest first.
func (d *DB) UpdateHistoryFor(ctx context.Context, findingID int64, limit int) ([]UpdateHistory, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.QueryContext(ctx, `
SELECT id, finding_id, changes, actor, reason, to_char(created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
FROM finding_update_history WHERE finding_id=$1 ORDER BY id DESC LIMIT $2`, findingID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UpdateHistory
	for rows.Next() {
		var h UpdateHistory
		var raw []byte
		if err := rows.Scan(&h.ID, &h.FindingID, &raw, &h.Actor, &h.Reason, &h.CreatedAt); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &h.Changes); err != nil {
				return nil, err
			}
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func reviableFields() []string {
	out := make([]string, 0, len(reviableColumns))
	for field := range reviableColumns {
		out = append(out, field)
	}
	sort.Strings(out)
	return out
}

// sameValue compares a stored value with the one a caller wants to set, so a
// revision that repeats the current value does not write history.
func sameValue(current, next any) bool {
	a, _ := json.Marshal(current)
	b, _ := json.Marshal(next)
	if string(a) == string(b) {
		return true
	}
	// Numbers arrive as int/float from callers and as float64 from the database.
	var af, bf float64
	if err := json.Unmarshal(a, &af); err == nil {
		if err := json.Unmarshal(b, &bf); err == nil {
			return af == bf
		}
	}
	return false
}
