package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/identities"
)

// Seven identity tools. Invariant FR-003: no parameter of these tools is ever
// dialled. Provider hosts come from a compiled-in allowlist; the verification
// link is returned to the agent and followed only through the scope-gated
// browser/WebFetch. That is why they can be listed in noTargetTools honestly.

var agentIdentityCreates = struct {
	sync.Mutex
	m map[int64][]time.Time
}{m: make(map[int64][]time.Time)}

func allowAgentIdentityCreate(taskID int64) bool {
	now := time.Now()
	agentIdentityCreates.Lock()
	defer agentIdentityCreates.Unlock()
	cut := now.Add(-10 * time.Minute)
	times := agentIdentityCreates.m[taskID][:0]
	for _, t := range agentIdentityCreates.m[taskID] {
		if t.After(cut) {
			times = append(times, t)
		}
	}
	if len(times) >= 5 {
		agentIdentityCreates.m[taskID] = times
		return false
	}
	agentIdentityCreates.m[taskID] = append(times, now)
	return true
}

func defaultAgentProvider(name string) (identities.Provider, error) {
	switch name {
	case "", "guerrilla":
		return identities.NewGuerrilla(), nil
	case "maildrop":
		return identities.NewMaildrop(), nil
	default:
		return nil, fmt.Errorf("unknown identity provider %q", name)
	}
}

func (t *ToolSet) identityFactory() func(string) (identities.Provider, error) {
	if t.identityProviderFor != nil {
		return t.identityProviderFor
	}
	return defaultAgentProvider
}

func (t *ToolSet) identityTaskID() (int64, error) {
	if t.taskID > 0 {
		return t.taskID, nil
	}
	if t.ts == nil {
		return 0, fmt.Errorf("identity tools are not enabled: task store is not initialized")
	}
	id, err := t.ts.TaskID()
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("identity tools are only available inside a task")
	}
	t.taskID = id
	return id, nil
}

func (t *ToolSet) identityStore() (*db.DB, error) {
	if t.ts == nil || t.ts.DB() == nil {
		return nil, fmt.Errorf("identity tools are not enabled: task store is not initialized")
	}
	return t.ts.DB(), nil
}

func (t *ToolSet) identityPoller(store *db.DB) *identities.Poller {
	return &identities.Poller{Store: store, ProviderFor: t.identityFactory()}
}

func identityPrivacy(provider string) string {
	if provider == "maildrop" {
		return "public"
	}
	return "session"
}

func agentMessageDTO(m db.IdentityMessage, withBody bool) map[string]any {
	out := map[string]any{
		"id": m.ID, "identity_id": m.IdentityID, "from": m.From, "subject": m.Subject,
		"received_at": m.ReceivedAt, "otp_present": m.OTP != "", "otp_confidence": m.OTPConfidence,
		"link_present": m.Link != "", "delivered_at": m.DeliveredAt,
	}
	if withBody {
		text := m.BodyText
		if len(text) > 32<<10 {
			text = text[:32<<10]
		}
		out["otp"] = m.OTP
		out["link"] = m.Link
		out["body_text"] = text
	}
	return out
}

func (t *ToolSet) identityCreate() actool.CoreTool {
	return writeTool(
		"identity_create",
		"Mint a disposable mailbox owned by this task. Use the returned address to register on the target, then call identity_wait for the verification code or link. Never put a provider URL in a tool parameter.",
		obj(map[string]any{
			"provider": str("optional: guerrilla (session-bound) or maildrop (public)"),
			"label":    str("optional short label"),
			"purpose":  str("optional reason for this identity"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Provider string `json:"provider"`
				Label    string `json:"label"`
				Purpose  string `json:"purpose"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			taskID, err := t.identityTaskID()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if !allowAgentIdentityCreate(taskID) {
				return actool.Errorf("identity_create rate limit: at most 5 per 10 minutes per task"), nil
			}
			provider := strings.TrimSpace(a.Provider)
			if provider == "" {
				provider = "guerrilla"
			}
			adapter, err := t.identityFactory()(provider)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			acct, err := adapter.Create(ctx, "", "")
			if err != nil {
				return actool.Errorf("identity_create failed: " + err.Error()), nil
			}
			it, err := store.CreateIdentity(taskID, db.IdentityInput{
				Provider: provider, Address: acct.Address, Label: a.Label, Purpose: a.Purpose,
				Session: acct.Session,
			})
			if err != nil {
				return actool.Errorf("identity_create failed: " + err.Error()), nil
			}
			return jsonResult(map[string]any{
				"identity_id": it.ID, "address": it.Address, "provider": provider,
				"privacy": identityPrivacy(provider), "expires_at": it.ExpiresAt,
			})
		})
}

func (t *ToolSet) identityWait() actool.CoreTool {
	return writeTool(
		"identity_wait",
		"Wait for a message on this task's disposable mailbox. Returns a message that arrived before the wait immediately. timeout_seconds is clamped to 10-180; match is any/code/link.",
		obj(map[string]any{
			"identity_id":     idp("identity id from identity_create"),
			"timeout_seconds": intp("optional, 10-180 (default 90)"),
			"match":           str("optional: any | code | link"),
		}, "identity_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				IdentityID     int64  `json:"identity_id"`
				TimeoutSeconds int    `json:"timeout_seconds"`
				Match          string `json:"match"`
			}
			if err := json.Unmarshal(in, &a); err != nil || a.IdentityID <= 0 {
				return actool.Errorf("identity_wait needs a positive identity_id"), nil
			}
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			opts := identities.WaitOptions{Want: a.Match}
			if a.TimeoutSeconds > 0 {
				opts.Timeout = time.Duration(a.TimeoutSeconds) * time.Second
			}
			res, err := t.identityPoller(store).Wait(ctx, a.IdentityID, "agent", opts)
			if err != nil {
				return actool.Errorf("identity_wait failed: " + err.Error()), nil
			}
			out := map[string]any{"status": res.Status, "waited_seconds": res.WaitedSeconds, "polls": res.Polls}
			if res.Message != nil {
				out["message"] = agentMessageDTO(*res.Message, true)
			} else {
				out["reason"] = res.Reason
			}
			return jsonResult(out)
		})
}

func (t *ToolSet) identityMessages() actool.CoreTool {
	return readTool(
		"identity_messages",
		"List message metadata for a disposable mailbox. No bodies: use identity_detail for one message.",
		obj(map[string]any{"identity_id": idp("identity id")}, "identity_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				IdentityID int64 `json:"identity_id"`
			}
			if err := json.Unmarshal(in, &a); err != nil || a.IdentityID <= 0 {
				return actool.Errorf("identity_messages needs a positive identity_id"), nil
			}
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			msgs, err := store.IdentityMessages(a.IdentityID, false)
			if err != nil {
				return actool.Errorf("identity_messages failed: " + err.Error()), nil
			}
			out := make([]map[string]any, 0, len(msgs))
			for _, m := range msgs {
				out = append(out, agentMessageDTO(m, false))
			}
			return jsonResult(map[string]any{"messages": out})
		})
}

func (t *ToolSet) identityDetail() actool.CoreTool {
	return readTool(
		"identity_detail",
		"Read one identity message, including its extracted code, ranked link and body text (capped at 32 KB).",
		obj(map[string]any{"message_id": idp("message id")}, "message_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				MessageID int64 `json:"message_id"`
			}
			if err := json.Unmarshal(in, &a); err != nil || a.MessageID <= 0 {
				return actool.Errorf("identity_detail needs a positive message_id"), nil
			}
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			m, err := store.GetIdentityMessage(a.MessageID)
			if err != nil {
				return actool.Errorf("identity_detail failed: " + err.Error()), nil
			}
			return jsonResult(map[string]any{"message": agentMessageDTO(m, true)})
		})
}

func (t *ToolSet) identityRelease() actool.CoreTool {
	return writeTool(
		"identity_release",
		"Release a disposable mailbox when finished. Provider call is best-effort; local state is authoritative.",
		obj(map[string]any{"identity_id": idp("identity id")}, "identity_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				IdentityID int64 `json:"identity_id"`
			}
			if err := json.Unmarshal(in, &a); err != nil || a.IdentityID <= 0 {
				return actool.Errorf("identity_release needs a positive identity_id"), nil
			}
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			it, err := store.GetIdentity(a.IdentityID)
			if err != nil {
				return actool.Errorf("identity_release failed: " + err.Error()), nil
			}
			if adapter, aerr := t.identityFactory()(it.Provider); aerr == nil {
				_ = adapter.Release(ctx, identities.Account{Address: it.Address, Session: it.SessionRef}, "")
			}
			if err := store.ReleaseIdentity(it.TaskID, a.IdentityID); err != nil {
				return actool.Errorf("identity_release failed: " + err.Error()), nil
			}
			return jsonResult(map[string]any{"released": true, "provider_state": "released"})
		})
}

func (t *ToolSet) identityBindFinding() actool.CoreTool {
	return writeTool(
		"identity_bind_finding",
		"Attach one identity message to a finding as evidence. This never changes the finding's status.",
		obj(map[string]any{
			"finding_id": idp("finding id"),
			"message_id": idp("message id"),
			"role":       str("optional: registration | code | reset_link | supporting"),
			"note":       str("optional note"),
		}, "finding_id", "message_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				FindingID int64  `json:"finding_id"`
				MessageID int64  `json:"message_id"`
				Role      string `json:"role"`
				Note      string `json:"note"`
			}
			if err := json.Unmarshal(in, &a); err != nil || a.FindingID <= 0 || a.MessageID <= 0 {
				return actool.Errorf("identity_bind_finding needs positive finding_id and message_id"), nil
			}
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			b, err := store.BindFindingMessage(a.FindingID, a.MessageID, a.Role, a.Note)
			if err != nil {
				return actool.Errorf("identity_bind_finding failed: " + err.Error()), nil
			}
			return jsonResult(map[string]any{"binding_id": b.ID, "role": b.Role, "position": b.Position})
		})
}

func (t *ToolSet) identityProviders() actool.CoreTool {
	return readTool(
		"identity_providers",
		"List available disposable-mail providers with their privacy and whether an API key is set. Never returns the key.",
		obj(map[string]any{}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			store, err := t.identityStore()
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			rows, err := store.ListIdentityProviders()
			if err != nil {
				return actool.Errorf("identity_providers failed: " + err.Error()), nil
			}
			out := make([]map[string]any, 0, 2)
			for _, name := range []string{"guerrilla", "maildrop"} {
				available, reason := true, ""
				if adapter, aerr := t.identityFactory()(name); aerr != nil {
					available, reason = false, aerr.Error()
				} else {
					available, reason = adapter.Available(ctx, "")
				}
				keySet := false
				for _, row := range rows {
					if row.Name == name {
						keySet = row.KeySet
					}
				}
				out = append(out, map[string]any{
					"name": name, "privacy": identityPrivacy(name),
					"available": available, "reason": reason, "key_set": keySet,
				})
			}
			return jsonResult(map[string]any{"providers": out})
		})
}

// IdentityTools returns the seven tools in a stable order.
func (t *ToolSet) IdentityTools() []actool.CoreTool {
	return []actool.CoreTool{
		t.identityCreate(), t.identityWait(), t.identityMessages(), t.identityDetail(),
		t.identityRelease(), t.identityBindFinding(), t.identityProviders(),
	}
}
