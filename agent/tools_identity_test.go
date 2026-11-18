package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/identities"
)

type agentMockProvider struct{ seq atomic.Int64 }

func (p *agentMockProvider) Name() string                                     { return "guerrilla" }
func (p *agentMockProvider) Privacy() identities.Privacy                      { return identities.PrivacySession }
func (p *agentMockProvider) Available(context.Context, string) (bool, string) { return true, "" }
func (p *agentMockProvider) Create(context.Context, string, string) (identities.Account, error) {
	return identities.Account{
		Address: fmt.Sprintf("agent%d@guerrillamailblock.com", p.seq.Add(1)),
		Session: `{"sid_token":"sid","seq":"0"}`,
	}, nil
}
func (p *agentMockProvider) List(context.Context, *identities.Account, string) ([]identities.MessageRef, error) {
	return nil, nil
}
func (p *agentMockProvider) Fetch(context.Context, identities.Account, identities.MessageRef, string) (identities.Message, error) {
	return identities.Message{}, nil
}
func (p *agentMockProvider) Release(context.Context, identities.Account, string) error { return nil }

func identityTestDB(t *testing.T) *db.DB {
	t.Helper()
	raw := os.Getenv("VIRUSAI_PG_DSN")
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Path == "" {
		t.Skip("no VIRUSAI_PG_DSN configured")
	}
	u.Path = "/virusai_agent_identities_test"
	d, err := db.Open(u.String())
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	t.Setenv("VIRUSAI_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatalf("InitSecrets: %v", err)
	}
	return d
}

func callIdentityTool(t *testing.T, tool actool.CoreTool, payload any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(payload)
	res, err := tool.Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("tool call: %v", err)
	}
	text := res.Flatten()
	var out map[string]any
	if json.Unmarshal([]byte(text), &out) != nil {
		return map[string]any{"_text": text}
	}
	return out
}

func TestIdentityTools(t *testing.T) {
	t.Run("RegisteredAndNilStoreGuards", func(t *testing.T) {
		ts := NewToolSet(nil, "worker")
		want := []string{"identity_create", "identity_wait", "identity_messages", "identity_detail", "identity_release", "identity_bind_finding", "identity_providers"}
		seen := map[string]bool{}
		for _, tool := range ts.WorkerTools() {
			seen[tool.Name()] = true
		}
		for _, name := range want {
			if !seen[name] {
				t.Errorf("tool %s missing from WorkerTools", name)
			}
		}
		for _, tool := range ts.IdentityTools() {
			out := callIdentityTool(t, tool, map[string]any{"identity_id": 1, "message_id": 1, "finding_id": 1})
			if len(out) == 0 {
				t.Errorf("tool %s returned nothing with nil store", tool.Name())
			}
		}
	})

	t.Run("LifecycleWithDB", func(t *testing.T) {
		d := identityTestDB(t)
		task, err := d.CreateTask("identity tools", "goal", nil, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = d.DeleteTaskCascade(task.ID, false, true) })
		ts := NewToolSet(d.Exploration(task.ExplorationID), "worker")
		ts.SetTaskID(task.ID)
		mock := &agentMockProvider{}
		ts.identityProviderFor = func(string) (identities.Provider, error) { return mock, nil }

		out := callIdentityTool(t, ts.identityCreate(), map[string]any{"provider": "guerrilla", "label": "victim-b"})
		if out["error"] != nil || out["address"] == nil {
			t.Fatalf("create: %v", out)
		}
		identityID := int64(out["identity_id"].(float64))
		_, _, err = d.IngestIdentityMessage(identityID, db.NewIdentityMessage{
			ProviderMsgID: "tool-1", From: "noreply@target.example", Subject: "Verify",
			BodyText: "code 4821", OTP: "4821", OTPConfidence: "high",
			Link: "https://target.example/verify", BodySHA256: "tool-sha-1",
		})
		if err != nil {
			t.Fatal(err)
		}
		out = callIdentityTool(t, ts.identityMessages(), map[string]any{"identity_id": identityID})
		list, _ := out["messages"].([]any)
		if len(list) != 1 {
			t.Fatalf("messages: %v", out)
		}
		msgID := int64(list[0].(map[string]any)["id"].(float64))
		if _, leaked := list[0].(map[string]any)["body_text"]; leaked {
			t.Fatal("identity_messages leaked a body")
		}
		out = callIdentityTool(t, ts.identityDetail(), map[string]any{"message_id": msgID})
		if out["message"].(map[string]any)["otp"] != "4821" {
			t.Fatalf("detail: %v", out)
		}
		out = callIdentityTool(t, ts.identityWait(), map[string]any{"identity_id": identityID, "timeout_seconds": 10})
		if out["status"] != "received" {
			t.Fatalf("wait: %v", out)
		}
		out = callIdentityTool(t, ts.identityRelease(), map[string]any{"identity_id": identityID})
		if out["released"] != true {
			t.Fatalf("release: %v", out)
		}
		out = callIdentityTool(t, ts.identityProviders(), map[string]any{})
		providers, _ := out["providers"].([]any)
		if len(providers) != 2 {
			t.Fatalf("providers: %v", out)
		}
	})
}
