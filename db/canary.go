package db

// Phase 024 T032: the canary registry.
//
// A canary is an artifact the owner places in their own application and gives us
// a host and a token for. We never create one: planting an artifact in a system
// we do not own is a write outside our authority, and it is the difference
// between a scanner and an intruder. This file only records what the owner
// enrolled; the validation path (T032b) is what refuses poc_verified without it.

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Canary is one owner-enrolled canary. TaskID 0 means it is enrolled for the
// whole engine rather than one engagement.
type Canary struct {
	ID         int64      `json:"id"`
	TaskID     int64      `json:"task_id"`
	Host       string     `json:"host"`
	Path       string     `json:"path"`
	Token      string     `json:"token"`
	Note       string     `json:"note"`
	EnrolledBy string     `json:"enrolled_by"`
	EnrolledAt time.Time  `json:"enrolled_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	RevokedBy  string     `json:"revoked_by,omitempty"`
}

// CanaryEnroll is the input to EnrollCanary. Actor is the operator who enrolled
// it, never a model-supplied name.
type CanaryEnroll struct {
	TaskID int64
	Host   string
	Path   string
	Token  string
	Note   string
	Actor  string
}

// MinCanaryTokenLength is the shortest token worth enrolling. A guessable canary
// proves nothing: if the token can be guessed, reaching it is not evidence that
// the target is exploitable.
const MinCanaryTokenLength = 8

func normalizeCanaryHost(host string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return "", fmt.Errorf("a canary needs a host")
	}
	if strings.Contains(h, "://") || strings.ContainsAny(h, "/ ") {
		return "", fmt.Errorf("host %q must be a bare host name, not a URL", host)
	}
	return h, nil
}

// EnrollCanary records an owner-enrolled canary and returns it. The same live
// host+path+token can only be enrolled once; a revoked one can be enrolled again.
func (d *DB) EnrollCanary(ctx context.Context, in CanaryEnroll) (Canary, error) {
	host, err := normalizeCanaryHost(in.Host)
	if err != nil {
		return Canary{}, err
	}
	token := strings.TrimSpace(in.Token)
	if len(token) < MinCanaryTokenLength {
		return Canary{}, fmt.Errorf("a canary token must be at least %d characters; a guessable canary proves nothing", MinCanaryTokenLength)
	}
	path := strings.TrimSpace(in.Path)
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		return Canary{}, fmt.Errorf("canary path %q must start with /", path)
	}
	actor := strings.TrimSpace(in.Actor)
	if actor == "" {
		return Canary{}, fmt.Errorf("a canary enrolment needs the operator who made it")
	}

	var live bool
	if err := d.QueryRowContext(ctx, `
SELECT EXISTS(SELECT 1 FROM canaries
              WHERE host=$1 AND path=$2 AND token=$3 AND revoked_at IS NULL)`,
		host, path, token).Scan(&live); err != nil {
		return Canary{}, err
	}
	if live {
		return Canary{}, fmt.Errorf("that canary is already enrolled at %s%s", host, path)
	}

	var c Canary
	err = d.QueryRowContext(ctx, `
INSERT INTO canaries(task_id, host, path, token, note, enrolled_by)
VALUES (NULLIF($1, 0), $2, $3, $4, $5, $6)
RETURNING id, COALESCE(task_id, 0), host, path, token, note, enrolled_by, enrolled_at`,
		in.TaskID, host, path, token, strings.TrimSpace(in.Note), actor).
		Scan(&c.ID, &c.TaskID, &c.Host, &c.Path, &c.Token, &c.Note, &c.EnrolledBy, &c.EnrolledAt)
	if err != nil {
		return Canary{}, err
	}
	return c, nil
}

// ListCanaries returns every enrolled canary, newest first, revoked ones
// included: an operator needs to see what was taken down and when.
func (d *DB) ListCanaries(ctx context.Context) ([]Canary, error) {
	rows, err := d.QueryContext(ctx, `
SELECT id, COALESCE(task_id, 0), host, path, token, note, enrolled_by, enrolled_at, revoked_at, revoked_by
FROM canaries ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Canary
	for rows.Next() {
		var c Canary
		var revoked sql.NullTime
		if err := rows.Scan(&c.ID, &c.TaskID, &c.Host, &c.Path, &c.Token, &c.Note,
			&c.EnrolledBy, &c.EnrolledAt, &revoked, &c.RevokedBy); err != nil {
			return nil, err
		}
		if revoked.Valid {
			t := revoked.Time
			c.RevokedAt = &t
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CanaryByID reads one canary, revoked or not. The validation path checks
// RevokedAt itself so it can say why it refused.
func (d *DB) CanaryByID(ctx context.Context, id int64) (Canary, error) {
	var c Canary
	var revoked sql.NullTime
	err := d.QueryRowContext(ctx, `
SELECT id, COALESCE(task_id, 0), host, path, token, note, enrolled_by, enrolled_at, revoked_at, revoked_by
FROM canaries WHERE id=$1`, id).
		Scan(&c.ID, &c.TaskID, &c.Host, &c.Path, &c.Token, &c.Note, &c.EnrolledBy, &c.EnrolledAt, &revoked, &c.RevokedBy)
	if err != nil {
		return Canary{}, err
	}
	if revoked.Valid {
		t := revoked.Time
		c.RevokedAt = &t
	}
	return c, nil
}

// RevokeCanary takes a canary down. It reports whether a live canary was
// revoked, so a second revoke is a refusal rather than a silent no-op.
func (d *DB) RevokeCanary(ctx context.Context, id int64, actor string) (bool, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return false, fmt.Errorf("a revocation needs the operator who made it")
	}
	res, err := d.ExecContext(ctx, `
UPDATE canaries SET revoked_at=now(), revoked_by=$2
WHERE id=$1 AND revoked_at IS NULL`, id, actor)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
