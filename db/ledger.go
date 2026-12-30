package db

// Phase 024 T021: the ledger submit path.
//
// Three actors can surface one root cause: recon, the family specialist and the
// code auditor. The ledger's job is that this produces one candidate and three
// submissions, not three candidates. The dedup key is what makes them the same
// candidate, and the UNIQUE constraint from migration 0019 is what makes that
// true under concurrency rather than only when the actors happen to arrive one
// at a time.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Dedup outcomes recorded on a submission row.
const (
	// DedupNew means this submission created the candidate.
	DedupNew = "new"
	// DedupDuplicate means the candidate already existed and this actor
	// submitted the same key.
	DedupDuplicate = "duplicate"
)

// CandidateSubmission is one actor handing the ledger a candidate.
type CandidateSubmission struct {
	Class     string
	Target    string
	RootCause string
	// OwnerRole is the family role that owns Class, empty when no family does
	// (FR-003). The caller derives it from the family manifest.
	OwnerRole string
	Evidence  []string
	Actor     string
	Role      string
	Note      string
}

// SubmittedCandidate is what the ledger decided.
type SubmittedCandidate struct {
	CandidateID int64
	DedupKey    string
	Outcome     string
}

// ErrIncompleteSubmission is returned when a submission could not identify a
// candidate at all. A ledger row with no class or no target is not a duplicate
// risk, it is a broken submission, and treating it as one would hide it.
var ErrIncompleteSubmission = errors.New("candidate submission needs a class, a target and a root cause")

// DedupKey is the stable identity of a candidate: class + target + root cause,
// normalised so the same finding reported twice by two agents produces the same
// key, and hashed so the key is a fixed size whatever the root cause's length.
//
// Normalisation is deliberately narrow for the text parts: lower case, trimmed,
// inner runs of whitespace collapsed. It does not stem words or reorder them,
// because two root causes that differ in a word are two root causes, and a false
// merge is worse than a false split: a split candidate is visible, a merged one
// is a finding silently dropped.
//
// The target goes through normaliseKeyPart, the same normalisation the tool
// finding key uses, so "HTTPS://App.Example/login/" and "app.example/login" are
// one target here too.
//
// The key carries a "cand:" prefix so it is never mistaken for a tool finding
// key ("tool:...") in a log line or a query.
func DedupKey(class, target, rootCause string) string {
	h := sha256.Sum256([]byte(normaliseLedgerText(class) + "\x1f" + normaliseKeyPart(target) + "\x1f" + normaliseLedgerText(rootCause)))
	return "cand:" + hex.EncodeToString(h[:])
}

// normaliseLedgerText is the text normalisation for the class and root cause: it
// keeps words as written apart from case and spacing.
func normaliseLedgerText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// SubmitCandidate records a submission against the ledger and returns which
// candidate it landed on.
//
// The insert and the lookup happen in one transaction. ON CONFLICT DO NOTHING
// makes the candidate insert safe against two actors arriving together: one
// inserts, the other's insert does nothing and reads the row that exists, and
// both then write their own submission row.
func (d *DB) SubmitCandidate(ctx context.Context, in CandidateSubmission) (*SubmittedCandidate, error) {
	if strings.TrimSpace(in.Class) == "" || strings.TrimSpace(in.Target) == "" || strings.TrimSpace(in.RootCause) == "" {
		return nil, ErrIncompleteSubmission
	}
	if strings.TrimSpace(in.Actor) == "" {
		return nil, fmt.Errorf("candidate submission needs an actor")
	}

	key := DedupKey(in.Class, in.Target, in.RootCause)
	evidence, err := json.Marshal(nonNil(in.Evidence))
	if err != nil {
		return nil, fmt.Errorf("encode evidence: %w", err)
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin ledger submission: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	outcome := DedupNew
	err = tx.QueryRowContext(ctx, `
INSERT INTO candidates(dedup_key, class, target, root_cause, owner_role, evidence)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (dedup_key) DO NOTHING
RETURNING id`,
		key, strings.TrimSpace(in.Class), strings.TrimSpace(in.Target), strings.TrimSpace(in.RootCause),
		strings.TrimSpace(in.OwnerRole), evidence).Scan(&id)
	switch {
	case err == nil:
		// A new candidate.
	case errors.Is(err, sql.ErrNoRows):
		outcome = DedupDuplicate
		if err := tx.QueryRowContext(ctx, `SELECT id FROM candidates WHERE dedup_key=$1`, key).Scan(&id); err != nil {
			return nil, fmt.Errorf("read the existing candidate for %s: %w", key, err)
		}
		// A duplicate is still evidence of interest: move updated_at so the
		// ledger's ordering reflects the last time anyone saw it.
		if _, err := tx.ExecContext(ctx, `UPDATE candidates SET updated_at=now() WHERE id=$1`, id); err != nil {
			return nil, fmt.Errorf("touch candidate %d: %w", id, err)
		}
	default:
		return nil, fmt.Errorf("insert candidate: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO ledger_submissions(candidate_id, actor, role, dedup_outcome, note)
VALUES ($1, $2, $3, $4, $5)`,
		id, strings.TrimSpace(in.Actor), strings.TrimSpace(in.Role), outcome, strings.TrimSpace(in.Note)); err != nil {
		return nil, fmt.Errorf("record submission: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit ledger submission: %w", err)
	}
	return &SubmittedCandidate{CandidateID: id, DedupKey: key, Outcome: outcome}, nil
}

// CandidateSubmissions returns every submission attached to one candidate,
// oldest first, so a reviewer can see who surfaced the same root cause.
type CandidateSubmissionRow struct {
	Actor        string
	Role         string
	DedupOutcome string
	Note         string
}

// SubmissionsFor returns the submissions of one candidate.
func (d *DB) SubmissionsFor(ctx context.Context, candidateID int64) ([]CandidateSubmissionRow, error) {
	rows, err := d.QueryContext(ctx, `
SELECT actor, role, dedup_outcome, note FROM ledger_submissions
WHERE candidate_id=$1 ORDER BY created_at, id`, candidateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandidateSubmissionRow
	for rows.Next() {
		var r CandidateSubmissionRow
		if err := rows.Scan(&r.Actor, &r.Role, &r.DedupOutcome, &r.Note); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
