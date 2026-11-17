package db

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func identityFixture(t *testing.T) (*DB, int64, int64) {
	t.Helper()
	d := openTestPG(t)
	task, err := d.CreateTask("identities store "+fmt.Sprint(time.Now().UnixNano()), "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.DeleteTaskCascade(task.ID, false, true)
		_, _ = d.Exec(`DELETE FROM identity_providers WHERE name LIKE $1`, "007-%")
	})
	f, err := d.Exploration(task.ExplorationID).RecordFinding(t.Context(), RecordFindingInput{
		TaskID: task.ID, ExplorationID: task.ExplorationID, Summary: "identity evidence", Severity: "low",
	})
	if err != nil {
		t.Fatal(err)
	}
	return d, task.ID, f.FindingID
}

func newTestIdentity(t *testing.T, d *DB, taskID int64, addr string) Identity {
	t.Helper()
	it, err := d.CreateIdentity(taskID, IdentityInput{
		Provider: "guerrilla", Address: addr, Label: "lbl", Purpose: "reset",
		Session: `{"sid_token":"sid-secret","seq":0}`,
	})
	if err != nil {
		t.Fatalf("create identity %s: %v", addr, err)
	}
	return it
}

func TestIdentities(t *testing.T) {
	d, taskID, findingID := identityFixture(t)
	var msgID1, msgID2 int64

	t.Run("CRUDAndSealing", func(t *testing.T) {
		it := newTestIdentity(t, d, taskID, "crud@guerrillamailblock.com")
		if it.State != "active" || it.TaskID != taskID || it.Address != "crud@guerrillamailblock.com" {
			t.Fatalf("created identity = %+v", it)
		}
		if it.SessionRef != `{"sid_token":"sid-secret","seq":0}` {
			t.Fatalf("session_ref read back plaintext wrong: %q", it.SessionRef)
		}
		var raw string
		if err := d.QueryRow(`SELECT session_ref FROM identities WHERE id=$1`, it.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if !isEncrypted(raw) || strings.Contains(raw, "sid-secret") {
			t.Fatalf("session_ref not sealed at rest: %q", raw)
		}
		got, err := d.GetIdentity(it.ID)
		if err != nil || got.SessionRef != it.SessionRef {
			t.Fatalf("GetIdentity = %+v, %v", got, err)
		}
		list, err := d.ListTaskIdentities(taskID)
		if err != nil || len(list) < 1 {
			t.Fatalf("ListTaskIdentities = %d, %v", len(list), err)
		}
		if _, err := d.CreateIdentity(taskID, IdentityInput{Provider: "guerrilla", Address: it.Address, Session: "x"}); !errors.Is(err, ErrIdentityConflict) {
			t.Fatalf("duplicate address: want ErrIdentityConflict, got %v", err)
		}
		if _, err := d.CreateIdentity(0, IdentityInput{Provider: "x", Address: "y"}); !errors.Is(err, ErrIdentityInvalid) {
			t.Fatalf("bad input: want ErrIdentityInvalid, got %v", err)
		}
		if _, err := d.GetIdentity(999999999); !errors.Is(err, ErrIdentityNotFound) {
			t.Fatalf("missing identity: want ErrIdentityNotFound, got %v", err)
		}
		if err := d.ReleaseIdentity(taskID, it.ID); err != nil {
			t.Fatal(err)
		}
		got, err = d.GetIdentity(it.ID)
		if err != nil || got.State != "released" {
			t.Fatalf("after release = %+v, %v", got, err)
		}
	})
	t.Run("MessagesDedupeAndCursor", func(t *testing.T) {
		acct := newTestIdentity(t, d, taskID, "msgs@guerrillamailblock.com")
		sha := func(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
		base := time.Now().Add(-2 * time.Minute)
		first := NewIdentityMessage{
			ProviderMsgID: "m-1", ReceivedAt: base,
			From: "noreply@target.example", Subject: "Verify your code",
			BodyText: "Your code is 4821", BodyHTML: "<b>48</b>21", OTP: "4821",
			Link: "https://target.example/verify?code=4821", OTPConfidence: "high",
			Score:      IdentityScore{Candidates: []OTPCandidate{{ValueSHA8: "aabbccdd", Score: 95, Reasons: []string{"keyword"}}}},
			BodySHA256: sha("body-one"), RawHead: "X-Secret: head-token",
		}
		m1, isNew, err := d.IngestIdentityMessage(acct.ID, first)
		if err != nil || !isNew {
			t.Fatalf("first ingest: isNew=%v err=%v", isNew, err)
		}
		msgID1 = m1.ID
		if m1.DeliveredAt != nil || m1.OTP != "4821" || m1.Subject != "Verify your code" || m1.RawHead != "X-Secret: head-token" {
			t.Fatalf("first message read back wrong: %+v", m1)
		}
		if len(m1.Score.Candidates) != 1 || m1.Score.Candidates[0].Score != 95 {
			t.Fatalf("score_json not read back: %+v", m1.Score)
		}
		var rs, rt, ro, rh string
		if err := d.QueryRow(`SELECT subject, body_text, otp, raw_head FROM identity_messages WHERE id=$1`, m1.ID).Scan(&rs, &rt, &ro, &rh); err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{rs, rt, ro, rh} {
			if !isEncrypted(v) {
				t.Fatalf("message column not sealed at rest: %q", v)
			}
		}
		for _, plain := range []string{"Verify your code", "4821", "head-token"} {
			if strings.Contains(rs+rt+ro+rh, plain) {
				t.Fatalf("plaintext %q leaked at rest", plain)
			}
		}
		dup, isNew, err := d.IngestIdentityMessage(acct.ID, first)
		if err != nil || isNew || dup.ID != m1.ID {
			t.Fatalf("dedupe by provider_msg_id: isNew=%v dup=%+v err=%v", isNew, dup, err)
		}
		second := first
		second.ProviderMsgID = "m-2"
		second.ReceivedAt = base.Add(time.Second)
		m2, isNew, err := d.IngestIdentityMessage(acct.ID, second)
		if err != nil || !isNew {
			t.Fatalf("second ingest: isNew=%v err=%v", isNew, err)
		}
		msgID2 = m2.ID
		if m2.DeliveredAt == nil || m2.DeliveredTo != "dedupe" {
			t.Fatalf("same body_sha256 should be auto-delivered, got %+v", m2)
		}
		third := first
		third.ProviderMsgID = "m-3"
		third.BodySHA256 = sha("body-three")
		third.ReceivedAt = base.Add(2 * time.Second)
		m3, isNew, err := d.IngestIdentityMessage(acct.ID, third)
		if err != nil || !isNew || m3.DeliveredAt != nil {
			t.Fatalf("third ingest: isNew=%v msg=%+v err=%v", isNew, m3, err)
		}
		all, err := d.IdentityMessages(acct.ID, false)
		if err != nil || len(all) != 3 {
			t.Fatalf("IdentityMessages = %d, %v", len(all), err)
		}
		pending, err := d.IdentityMessages(acct.ID, true)
		if err != nil || len(pending) != 2 {
			t.Fatalf("pending = %d, %v", len(pending), err)
		}
		c1, err := d.ClaimUndelivered(acct.ID, "agent-A")
		if err != nil || c1.ID != m1.ID || c1.DeliveredTo != "agent-A" || c1.DeliveredAt == nil {
			t.Fatalf("first claim = %+v, %v", c1, err)
		}
		c2, err := d.ClaimUndelivered(acct.ID, "agent-B")
		if err != nil || c2.ID != m3.ID {
			t.Fatalf("second claim = %+v, %v", c2, err)
		}
		if _, err := d.ClaimUndelivered(acct.ID, "agent-C"); !errors.Is(err, ErrNoUndeliveredMessage) {
			t.Fatalf("third claim: want ErrNoUndeliveredMessage, got %v", err)
		}
		pending, err = d.IdentityMessages(acct.ID, true)
		if err != nil || len(pending) != 0 {
			t.Fatalf("pending after claims = %d, %v", len(pending), err)
		}
	})
	t.Run("BindingsDoNotTouchStatus", func(t *testing.T) {
		b1, err := d.BindFindingMessage(findingID, msgID1, "code", "reset code")
		if err != nil || b1.Role != "code" || b1.Position != 0 {
			t.Fatalf("bind 1 = %+v, %v", b1, err)
		}
		if _, err := d.BindFindingMessage(findingID, msgID1, "code", ""); !errors.Is(err, ErrIdentityEvidenceDup) {
			t.Fatalf("duplicate bind: want ErrIdentityEvidenceDup, got %v", err)
		}
		b2, err := d.BindFindingMessage(findingID, msgID2, "supporting", "")
		if err != nil || b2.Position != 1 {
			t.Fatalf("bind 2 = %+v, %v", b2, err)
		}
		if _, err := d.BindFindingMessage(findingID, msgID1, "bogus", ""); !errors.Is(err, ErrIdentityEvidenceRole) {
			t.Fatalf("bad role: want ErrIdentityEvidenceRole, got %v", err)
		}
		list, err := d.ListFindingEvidence(findingID)
		if err != nil || len(list) != 2 || list[0].ID != b1.ID || list[1].ID != b2.ID {
			t.Fatalf("ListFindingEvidence = %+v, %v", list, err)
		}
		var status string
		if err := d.QueryRow(`SELECT status FROM findings WHERE id=$1`, findingID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != "pending" {
			t.Fatalf("binding changed findings.status to %q", status)
		}
		if err := d.UnbindFindingEvidence(findingID, b1.ID); err != nil {
			t.Fatal(err)
		}
		list, err = d.ListFindingEvidence(findingID)
		if err != nil || len(list) != 1 {
			t.Fatalf("after unbind = %+v, %v", list, err)
		}
	})

	t.Run("Providers", func(t *testing.T) {
		name := fmt.Sprintf("007-test-%d", time.Now().UnixNano())
		key := "sk-identity-secret"
		p, err := d.UpsertIdentityProvider(name, nil, &key)
		if err != nil || !p.KeySet || !p.Enabled {
			t.Fatalf("upsert = %+v, %v", p, err)
		}
		var raw string
		if err := d.QueryRow(`SELECT api_key FROM identity_providers WHERE name=$1`, name).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if !isEncrypted(raw) || strings.Contains(raw, "sk-identity-secret") {
			t.Fatalf("api_key not sealed at rest: %q", raw)
		}
		off := false
		p, err = d.UpsertIdentityProvider(name, &off, nil)
		if err != nil || p.Enabled || !p.KeySet {
			t.Fatalf("disable = %+v, %v", p, err)
		}
		empty := ""
		p, err = d.UpsertIdentityProvider(name, nil, &empty)
		if err != nil || p.KeySet {
			t.Fatalf("clear via empty = %+v, %v", p, err)
		}
		p, err = d.UpsertIdentityProvider(name, nil, &key)
		if err != nil || !p.KeySet {
			t.Fatalf("re-set key = %+v, %v", p, err)
		}
		if err := d.ClearIdentityProviderKey(name); err != nil {
			t.Fatal(err)
		}
		p, err = d.UpsertIdentityProvider(name, nil, nil)
		if err != nil || p.KeySet {
			t.Fatalf("after ClearIdentityProviderKey = %+v, %v", p, err)
		}
		list, err := d.ListIdentityProviders()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range list {
			if row.Name == name {
				found = true
			}
		}
		if !found {
			t.Fatalf("provider %s missing from list", name)
		}
		if err := d.ClearIdentityProviderKey("no-such-provider"); !errors.Is(err, ErrIdentityProviderNotFound) {
			t.Fatalf("missing provider: want ErrIdentityProviderNotFound, got %v", err)
		}
	})
}
