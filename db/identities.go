package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Phase 007. A disposable identity is always owned by a task. Session material,
// message bodies and subjects are sealed at rest (secrets.go); provider_msg_id,
// body_sha256 and link stay clear so dedupe, ordering and display are SQL-visible.
// Nothing in this file writes findings.status.

var (
	ErrIdentityInvalid          = errors.New("identity provider and address are required")
	ErrIdentityNotFound         = errors.New("identity does not exist")
	ErrIdentityConflict         = errors.New("identity address already exists for this task")
	ErrIdentityMessageNotFound  = errors.New("identity message does not exist")
	ErrNoUndeliveredMessage     = errors.New("no undelivered identity message")
	ErrIdentityEvidenceDup      = errors.New("message already bound to this finding")
	ErrIdentityEvidenceRole     = errors.New("invalid identity evidence role")
	ErrIdentityProviderNotFound = errors.New("identity provider does not exist")
)

type Identity struct {
	ID           int64      `json:"id"`
	TaskID       int64      `json:"task_id"`
	Provider     string     `json:"provider"`
	Address      string     `json:"address"`
	Label        string     `json:"label"`
	Purpose      string     `json:"purpose"`
	SessionRef   string     `json:"-"` // sealed in the DB; plaintext only in memory for the adapter
	State        string     `json:"state"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	MessageCount int64      `json:"message_count"`
	Undelivered  int64      `json:"undelivered"`
}

type IdentityInput struct {
	Provider  string
	Address   string
	Label     string
	Purpose   string
	Session   string // adapter-owned session material (Guerrilla: JSON {sid_token, seq})
	ExpiresAt *time.Time
}

type OTPCandidate struct {
	ValueSHA8 string   `json:"value_sha8"`
	Score     int      `json:"score"`
	Reasons   []string `json:"reasons"`
}

type LinkCandidate struct {
	URL     string   `json:"url"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

// IdentityScore is stored verbatim in score_json. It never contains a plaintext
// OTP value: candidates are keyed by an 8-char hash of the value.
type IdentityScore struct {
	Candidates []OTPCandidate  `json:"candidates,omitempty"`
	Links      []LinkCandidate `json:"links,omitempty"`
}
type IdentityMessage struct {
	ID            int64         `json:"id"`
	IdentityID    int64         `json:"identity_id"`
	ProviderMsgID string        `json:"provider_msg_id"`
	ReceivedAt    time.Time     `json:"received_at"`
	FetchedAt     time.Time     `json:"fetched_at"`
	From          string        `json:"from"`
	Subject       string        `json:"subject"`
	BodyText      string        `json:"body_text"`
	BodyHTML      string        `json:"body_html"`
	OTP           string        `json:"otp"`
	Link          string        `json:"link"`
	OTPConfidence string        `json:"otp_confidence"`
	Score         IdentityScore `json:"score"`
	BodySHA256    string        `json:"body_sha256"`
	BodyBytes     int64         `json:"body_bytes"`
	RawHead       string        `json:"raw_head"`
	DeliveredAt   *time.Time    `json:"delivered_at"`
	DeliveredTo   string        `json:"delivered_to"`
}

type NewIdentityMessage struct {
	ProviderMsgID string
	ReceivedAt    time.Time
	From          string
	Subject       string
	BodyText      string
	BodyHTML      string
	OTP           string
	Link          string
	OTPConfidence string
	Score         IdentityScore
	BodySHA256    string
	BodyBytes     int64
	RawHead       string
}

type IdentityProvider struct {
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	KeySet    bool      `json:"key_set"`
	UpdatedAt time.Time `json:"updated_at"`
}

type IdentityEvidenceBinding struct {
	ID        int64     `json:"id"`
	FindingID int64     `json:"finding_id"`
	MessageID int64     `json:"message_id"`
	Role      string    `json:"role"`
	Note      string    `json:"note"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
}

const (
	identitySelect = `SELECT i.id, i.task_id, i.provider, i.address, i.label, i.purpose, i.session_ref,
		i.state, i.created_at, i.expires_at,
		(SELECT count(*) FROM identity_messages m WHERE m.identity_id = i.id),
		(SELECT count(*) FROM identity_messages m WHERE m.identity_id = i.id AND m.delivered_at IS NULL)
		FROM identities i`

	identityMessageCols = `id, identity_id, provider_msg_id, received_at, fetched_at, from_addr,
		subject, body_text, body_html, otp, link, otp_confidence, score_json, body_sha256,
		body_bytes, raw_head, delivered_at, delivered_to`
	identityMessageSelect = `SELECT ` + identityMessageCols + ` FROM identity_messages`
)

type scanner interface{ Scan(dest ...any) error }

func scanIdentity(s scanner) (Identity, error) {
	var out Identity
	var sealed string
	if err := s.Scan(&out.ID, &out.TaskID, &out.Provider, &out.Address, &out.Label, &out.Purpose,
		&sealed, &out.State, &out.CreatedAt, &out.ExpiresAt, &out.MessageCount, &out.Undelivered); err != nil {
		return Identity{}, err
	}
	var err error
	out.SessionRef, err = openSecret(colIdentitySession, sealed)
	return out, err
}
func scanIdentityMessage(s scanner) (IdentityMessage, error) {
	var out IdentityMessage
	var subj, text, html, otp, head string
	var score []byte
	if err := s.Scan(&out.ID, &out.IdentityID, &out.ProviderMsgID, &out.ReceivedAt, &out.FetchedAt,
		&out.From, &subj, &text, &html, &otp, &out.Link, &out.OTPConfidence, &score,
		&out.BodySHA256, &out.BodyBytes, &head, &out.DeliveredAt, &out.DeliveredTo); err != nil {
		return IdentityMessage{}, err
	}
	for _, step := range []struct {
		col secretColumn
		src string
		dst *string
	}{
		{colIdentitySubject, subj, &out.Subject},
		{colIdentityText, text, &out.BodyText},
		{colIdentityHTML, html, &out.BodyHTML},
		{colIdentityOTP, otp, &out.OTP},
		{colIdentityRawHead, head, &out.RawHead},
	} {
		v, err := openSecret(step.col, step.src)
		if err != nil {
			return IdentityMessage{}, err
		}
		*step.dst = v
	}
	if len(score) > 0 {
		if err := json.Unmarshal(score, &out.Score); err != nil {
			return IdentityMessage{}, fmt.Errorf("identity message %d score_json: %w", out.ID, err)
		}
	}
	return out, nil
}

// CreateIdentity inserts an active identity. A duplicate (task, address) is a
// conflict, not an overwrite: the caller must decide whether to reuse it.
func (d *DB) CreateIdentity(taskID int64, in IdentityInput) (Identity, error) {
	in.Provider = strings.TrimSpace(in.Provider)
	in.Address = strings.TrimSpace(in.Address)
	if taskID <= 0 || in.Provider == "" || in.Address == "" {
		return Identity{}, ErrIdentityInvalid
	}
	sealed, err := sealSecret(colIdentitySession, in.Session)
	if err != nil {
		return Identity{}, err
	}
	var id int64
	err = d.QueryRow(`
		INSERT INTO identities (task_id, provider, address, label, purpose, session_ref, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		taskID, in.Provider, in.Address, in.Label, in.Purpose, sealed, in.ExpiresAt).Scan(&id)
	if isUniqueViolation(err) {
		return Identity{}, ErrIdentityConflict
	}
	if err != nil {
		return Identity{}, err
	}
	return d.GetIdentity(id)
}

func (d *DB) GetIdentity(id int64) (Identity, error) {
	out, err := scanIdentity(d.QueryRow(identitySelect+` WHERE i.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Identity{}, ErrIdentityNotFound
	}
	return out, err
}

func (d *DB) ListTaskIdentities(taskID int64) ([]Identity, error) {
	rows, err := d.Query(identitySelect+` WHERE i.task_id=$1 ORDER BY i.created_at DESC, i.id DESC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Identity
	for rows.Next() {
		it, err := scanIdentity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ReleaseIdentity is local-only and task-scoped. The provider call is the
// server layer's job; local state is authoritative.
func (d *DB) ReleaseIdentity(taskID, id int64) error {
	tag, err := d.Exec(`UPDATE identities SET state='released' WHERE id=$1 AND task_id=$2`, id, taskID)
	if err != nil {
		return err
	}
	if n, _ := tag.RowsAffected(); n == 0 {
		return ErrIdentityNotFound
	}
	return nil
}

// IngestIdentityMessage stores one fetched message. isNew=false means the
// (identity_id, provider_msg_id) pair already existed. A new id with a
// body_sha256 already seen for this identity is stored for provenance but
// marked delivered immediately, so a wait never replays it.
func (d *DB) IngestIdentityMessage(identityID int64, in NewIdentityMessage) (IdentityMessage, bool, error) {
	in.ProviderMsgID = strings.TrimSpace(in.ProviderMsgID)
	if identityID <= 0 || in.ProviderMsgID == "" {
		return IdentityMessage{}, false, ErrIdentityInvalid
	}
	if in.OTPConfidence == "" {
		in.OTPConfidence = "none"
	}
	switch in.OTPConfidence {
	case "none", "low", "medium", "high":
	default:
		return IdentityMessage{}, false, fmt.Errorf("invalid otp confidence %q", in.OTPConfidence)
	}
	if in.BodySHA256 == "" {
		sum := sha256.Sum256([]byte(in.BodyText + "\n" + in.BodyHTML))
		in.BodySHA256 = hex.EncodeToString(sum[:])
	}
	if in.BodyBytes == 0 {
		in.BodyBytes = int64(len(in.BodyText) + len(in.BodyHTML))
	}
	var dup bool
	if err := d.QueryRow(`SELECT EXISTS (SELECT 1 FROM identity_messages WHERE identity_id=$1 AND body_sha256=$2 AND body_sha256 <> '')`,
		identityID, in.BodySHA256).Scan(&dup); err != nil {
		return IdentityMessage{}, false, err
	}
	seals := []struct {
		col secretColumn
		src string
		dst *string
	}{
		{colIdentitySubject, in.Subject, &in.Subject},
		{colIdentityText, in.BodyText, &in.BodyText},
		{colIdentityHTML, in.BodyHTML, &in.BodyHTML},
		{colIdentityOTP, in.OTP, &in.OTP},
		{colIdentityRawHead, in.RawHead, &in.RawHead},
	}
	for _, s := range seals {
		v, err := sealSecret(s.col, s.src)
		if err != nil {
			return IdentityMessage{}, false, err
		}
		*s.dst = v
	}
	score, err := json.Marshal(in.Score)
	if err != nil {
		return IdentityMessage{}, false, err
	}
	msg, err := scanIdentityMessage(d.QueryRow(`
		INSERT INTO identity_messages
			(identity_id, provider_msg_id, received_at, from_addr, subject, body_text, body_html,
			 otp, link, otp_confidence, score_json, body_sha256, body_bytes, raw_head, delivered_at, delivered_to)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		        CASE WHEN $15 THEN now() ELSE NULL END, CASE WHEN $15 THEN 'dedupe' ELSE '' END)
		ON CONFLICT (identity_id, provider_msg_id) DO NOTHING
		RETURNING `+identityMessageCols,
		identityID, in.ProviderMsgID, in.ReceivedAt, in.From, in.Subject, in.BodyText, in.BodyHTML,
		in.OTP, in.Link, in.OTPConfidence, score, in.BodySHA256, in.BodyBytes, in.RawHead, dup))
	if errors.Is(err, sql.ErrNoRows) { // ON CONFLICT DO NOTHING: return the stored row
		msg, err = d.GetIdentityMessageByProviderID(identityID, in.ProviderMsgID)
		return msg, false, err
	}
	if err != nil {
		return IdentityMessage{}, false, err
	}
	return msg, true, nil
}

func (d *DB) GetIdentityMessage(id int64) (IdentityMessage, error) {
	msg, err := scanIdentityMessage(d.QueryRow(identityMessageSelect+` WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return IdentityMessage{}, ErrIdentityMessageNotFound
	}
	return msg, err
}

func (d *DB) GetIdentityMessageByProviderID(identityID int64, providerMsgID string) (IdentityMessage, error) {
	msg, err := scanIdentityMessage(d.QueryRow(identityMessageSelect+` WHERE identity_id=$1 AND provider_msg_id=$2`, identityID, providerMsgID))
	if errors.Is(err, sql.ErrNoRows) {
		return IdentityMessage{}, ErrIdentityMessageNotFound
	}
	return msg, err
}

// ClaimMessageByID takes a specific undelivered row. The poller uses it after
// peeking so a "code"/"link" wait does not consume a message that did not match.
func (d *DB) ClaimMessageByID(identityID, messageID int64, to string) (IdentityMessage, error) {
	msg, err := scanIdentityMessage(d.QueryRow(`
		UPDATE identity_messages SET delivered_at = now(), delivered_to = $3
		WHERE id = $1 AND identity_id = $2 AND delivered_at IS NULL
		RETURNING `+identityMessageCols, messageID, identityID, to))
	if errors.Is(err, sql.ErrNoRows) {
		return IdentityMessage{}, ErrNoUndeliveredMessage
	}
	return msg, err
}

// UpdateIdentitySession persists the adapter's advanced provider cursor. The
// plaintext session is sealed here before it touches the column.
func (d *DB) UpdateIdentitySession(id int64, session string) error {
	sealed, err := sealSecret(colIdentitySession, session)
	if err != nil {
		return err
	}
	tag, err := d.Exec(`UPDATE identities SET session_ref=$2 WHERE id=$1`, id, sealed)
	if err != nil {
		return err
	}
	if n, _ := tag.RowsAffected(); n == 0 {
		return ErrIdentityNotFound
	}
	return nil
}
func (d *DB) IdentityMessages(identityID int64, undeliveredOnly bool) ([]IdentityMessage, error) {
	q := identityMessageSelect + ` WHERE identity_id=$1`
	if undeliveredOnly {
		q += ` AND delivered_at IS NULL`
	}
	q += ` ORDER BY received_at, id`
	rows, err := d.Query(q, identityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IdentityMessage
	for rows.Next() {
		msg, err := scanIdentityMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	return out, rows.Err()
}

// ClaimUndelivered atomically takes the oldest undelivered message. FOR UPDATE
// SKIP LOCKED lets a UI poller and an agent wait run concurrently without one
// stealing the other's message.
func (d *DB) ClaimUndelivered(identityID int64, to string) (IdentityMessage, error) {
	msg, err := scanIdentityMessage(d.QueryRow(`
		UPDATE identity_messages SET delivered_at = now(), delivered_to = $2
		WHERE id = (
			SELECT m.id FROM identity_messages m
			WHERE m.identity_id = $1 AND m.delivered_at IS NULL
			ORDER BY m.received_at, m.id
			FOR UPDATE SKIP LOCKED LIMIT 1
		)
		RETURNING `+identityMessageCols, identityID, to))
	if errors.Is(err, sql.ErrNoRows) {
		return IdentityMessage{}, ErrNoUndeliveredMessage
	}
	return msg, err
}

// ListIdentityProviders reads registry rows. api_key is never decrypted here;
// key_set is derived from the stored value being non-empty.
func (d *DB) ListIdentityProviders() ([]IdentityProvider, error) {
	rows, err := d.Query(`SELECT name, enabled, api_key <> '', updated_at FROM identity_providers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IdentityProvider
	for rows.Next() {
		var p IdentityProvider
		if err := rows.Scan(&p.Name, &p.Enabled, &p.KeySet, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpsertIdentityProvider creates or updates one registry row. A nil enabled or
// apiKey leaves that field untouched; an empty string key clears it.
func (d *DB) UpsertIdentityProvider(name string, enabled *bool, apiKey *string) (IdentityProvider, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return IdentityProvider{}, errors.New("identity provider name is required")
	}
	var sealedKey any
	if apiKey != nil {
		v, err := sealSecret(colIdentityKey, *apiKey)
		if err != nil {
			return IdentityProvider{}, err
		}
		sealedKey = v
	}
	var p IdentityProvider
	err := d.QueryRow(`
		INSERT INTO identity_providers (name, enabled, api_key)
		VALUES ($1, COALESCE($2::boolean, true), COALESCE($3::text, ''))
		ON CONFLICT (name) DO UPDATE SET
			enabled = COALESCE($2::boolean, identity_providers.enabled),
			api_key = COALESCE($3::text, identity_providers.api_key),
			updated_at = now()
		RETURNING name, enabled, api_key <> '', updated_at`,
		name, enabled, sealedKey).Scan(&p.Name, &p.Enabled, &p.KeySet, &p.UpdatedAt)
	return p, err
}

func (d *DB) ClearIdentityProviderKey(name string) error {
	tag, err := d.Exec(`UPDATE identity_providers SET api_key='' WHERE name=$1`, name)
	if err != nil {
		return err
	}
	if n, _ := tag.RowsAffected(); n == 0 {
		return ErrIdentityProviderNotFound
	}
	return nil
}

func validIdentityRole(role string) bool {
	switch role {
	case "registration", "code", "reset_link", "supporting":
		return true
	}
	return false
}

// BindFindingMessage links a message to a finding. It writes only the binding
// row and never findings.status.
func (d *DB) BindFindingMessage(findingID, messageID int64, role, note string) (IdentityEvidenceBinding, error) {
	role = strings.TrimSpace(role)
	if role == "" {
		role = "supporting"
	}
	if !validIdentityRole(role) {
		return IdentityEvidenceBinding{}, ErrIdentityEvidenceRole
	}
	var pos int
	if err := d.QueryRow(`SELECT COALESCE(max(position)+1, 0) FROM identity_evidence_bindings WHERE finding_id=$1`, findingID).Scan(&pos); err != nil {
		return IdentityEvidenceBinding{}, err
	}
	var b IdentityEvidenceBinding
	err := d.QueryRow(`
		INSERT INTO identity_evidence_bindings (finding_id, message_id, role, note, position)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, finding_id, message_id, role, note, position, created_at`,
		findingID, messageID, role, note, pos).
		Scan(&b.ID, &b.FindingID, &b.MessageID, &b.Role, &b.Note, &b.Position, &b.CreatedAt)
	if isUniqueViolation(err) {
		return IdentityEvidenceBinding{}, ErrIdentityEvidenceDup
	}
	return b, err
}

func (d *DB) ListFindingEvidence(findingID int64) ([]IdentityEvidenceBinding, error) {
	rows, err := d.Query(`
		SELECT id, finding_id, message_id, role, note, position, created_at
		FROM identity_evidence_bindings WHERE finding_id=$1 ORDER BY position, id`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IdentityEvidenceBinding
	for rows.Next() {
		var b IdentityEvidenceBinding
		if err := rows.Scan(&b.ID, &b.FindingID, &b.MessageID, &b.Role, &b.Note, &b.Position, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (d *DB) UnbindFindingEvidence(findingID, bindingID int64) error {
	tag, err := d.Exec(`DELETE FROM identity_evidence_bindings WHERE finding_id=$1 AND id=$2`, findingID, bindingID)
	if err != nil {
		return err
	}
	if n, _ := tag.RowsAffected(); n == 0 {
		return errors.New("identity evidence binding does not exist")
	}
	return nil
}

// DeleteExpiredIdentities is the GC seam: released/expired identities older
// than the retention window cascade-delete their messages and bindings.
func (d *DB) DeleteExpiredIdentities(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := d.ExecContext(ctx, `
		DELETE FROM identities WHERE state IN ('released','expired') AND created_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected()
}
