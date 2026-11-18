package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/identities"
)

type apiMockProvider struct{ seq atomic.Int64 }

func (p *apiMockProvider) Name() string                                     { return "guerrilla" }
func (p *apiMockProvider) Privacy() identities.Privacy                      { return identities.PrivacySession }
func (p *apiMockProvider) Available(context.Context, string) (bool, string) { return true, "" }
func (p *apiMockProvider) Create(_ context.Context, username, _ string) (identities.Account, error) {
	addr := fmt.Sprintf("mock%d@guerrillamailblock.com", p.seq.Add(1))
	if username != "" {
		addr = username + "@guerrillamailblock.com"
	}
	return identities.Account{Address: addr, Session: `{"sid_token":"sid","seq":"0"}`}, nil
}
func (p *apiMockProvider) List(context.Context, *identities.Account, string) ([]identities.MessageRef, error) {
	return nil, nil
}
func (p *apiMockProvider) Fetch(_ context.Context, _ identities.Account, ref identities.MessageRef, _ string) (identities.Message, error) {
	return identities.Message{ProviderID: ref.ID, From: "noreply@target.example", Subject: "Verify", Text: "code 4821"}, nil
}
func (p *apiMockProvider) Release(context.Context, identities.Account, string) error { return nil }

func TestIdentitiesAPI(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer m.Close()
	td := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, td, td, td)
	defer stopTestServer(t, s, cancel)
	mock := &apiMockProvider{}
	s.identityProviderFor = func(string) (identities.Provider, error) { return mock, nil }
	h := s.Handler()
	tok, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		var req *http.Request
		if body != nil {
			b, _ := json.Marshal(body)
			req = httptest.NewRequest(method, path, bytes.NewReader(b))
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := do("POST", "/api/tasks", map[string]string{
		"description": "identities api", "goal": "Fetch a disposable mailbox for the lab target at http://127.0.0.1:9/v1, read one verification code from it, record the code as evidence and stop when one code has been captured.",
	})
	if code != 201 {
		t.Fatalf("create task: %d %v", code, out)
	}
	taskID, err := strconv.ParseInt(fmt.Sprint(out["id"]), 10, 64)
	if err != nil {
		t.Fatalf("task id %v: %v", out["id"], err)
	}
	if t, ok := s.m.Task(strconv.FormatInt(taskID, 10)); ok {
		t.Status = "running"
	}
	base := "/api/tasks/" + strconv.FormatInt(taskID, 10)
	code, out = do("GET", base+"/identities", nil)
	if code != 200 || len(out["identities"].([]any)) != 0 {
		t.Fatalf("initial list: %d %v", code, out)
	}

	code, out = do("POST", base+"/identities", map[string]any{"provider": "guerrilla", "label": "victim-b"})
	if code != 201 {
		t.Fatalf("create identity: %d %v", code, out)
	}
	it := out["identity"].(map[string]any)
	identityID := int64(it["id"].(float64))
	if it["address"] == nil || it["privacy"] != "session" || it["state"] != "active" {
		t.Fatalf("identity DTO: %v", it)
	}
	if _, leaked := it["session_ref"]; leaked {
		t.Fatal("session_ref leaked through the API")
	}

	code, out = do("POST", "/api/tasks/999999999/identities", map[string]any{})
	if code != 409 {
		t.Fatalf("unknown task: want 409, got %d %v", code, out)
	}

	// Deliver one message directly, as a provider would.
	_, _, err = m.PG().IngestIdentityMessage(identityID, db.NewIdentityMessage{
		ProviderMsgID: "api-1", From: "noreply@target.example", Subject: "Verify",
		BodyText: "Your code is 4821", OTP: "4821", OTPConfidence: "high",
		Link: "https://target.example/verify?code=4821", BodySHA256: "api-sha-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	code, out = do("GET", "/api/identities/"+strconv.FormatInt(identityID, 10)+"/messages", nil)
	if code != 200 || len(out["messages"].([]any)) != 1 {
		t.Fatalf("messages: %d %v", code, out)
	}
	meta := out["messages"].([]any)[0].(map[string]any)
	if meta["otp_present"] != true || meta["otp_confidence"] != "high" {
		t.Fatalf("message metadata: %v", meta)
	}
	if _, leaked := meta["body_text"]; leaked {
		t.Fatal("body leaked in metadata endpoint")
	}
	msgID := int64(meta["id"].(float64))
	code, out = do("GET", "/api/identity-messages/"+strconv.FormatInt(msgID, 10), nil)
	if code != 200 || out["message"].(map[string]any)["otp"] != "4821" {
		t.Fatalf("message detail: %d %v", code, out)
	}

	// The wait returns the message that arrived before the wait (the otpkit bug).
	code, out = do("POST", "/api/identities/"+strconv.FormatInt(identityID, 10)+"/wait", map[string]any{"timeout_seconds": 10})
	if code != 200 || out["status"] != "received" {
		t.Fatalf("wait: %d %v", code, out)
	}

	// Binding a message never changes findings.status.
	var expID int64
	if err := m.PG().QueryRow(`SELECT exploration_id FROM tasks WHERE id=$1`, taskID).Scan(&expID); err != nil {
		t.Fatal(err)
	}
	f, err := m.PG().Exploration(expID).RecordFinding(ctx, db.RecordFindingInput{
		TaskID: taskID, ExplorationID: expID, Summary: "identity evidence", Severity: "low",
	})
	if err != nil {
		t.Fatal(err)
	}

	code, out = do("POST", "/api/findings/"+strconv.FormatInt(f.FindingID, 10)+"/identity-evidence", map[string]any{
		"message_id": msgID, "role": "code", "note": "reset code",
	})
	if code != 201 {
		t.Fatalf("bind evidence: %d %v", code, out)
	}
	var status string
	if err := m.PG().QueryRow(`SELECT status FROM findings WHERE id=$1`, f.FindingID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("finding status = %q, %v", status, err)
	}

	code, out = do("DELETE", "/api/identities/"+strconv.FormatInt(identityID, 10), nil)
	if code != 200 || out["released"] != true {
		t.Fatalf("release: %d %v", code, out)
	}

	code, out = do("GET", "/api/identity-providers", nil)
	if code != 200 {
		t.Fatalf("providers: %d %v", code, out)
	}
}
