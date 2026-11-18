package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/identities"
)

// Create-rate limiter home: this in-process map lives in server/identities.go,
// keyed by task id, 5 creates per 10 minutes. It resets on process restart.
var identityCreates = struct {
	sync.Mutex
	m map[int64][]time.Time
}{m: make(map[int64][]time.Time)}

func allowIdentityCreate(taskID int64) bool {
	now := time.Now()
	identityCreates.Lock()
	defer identityCreates.Unlock()
	cut := now.Add(-10 * time.Minute)
	times := identityCreates.m[taskID][:0]
	for _, t := range identityCreates.m[taskID] {
		if t.After(cut) {
			times = append(times, t)
		}
	}
	if len(times) >= 5 {
		identityCreates.m[taskID] = times
		return false
	}
	identityCreates.m[taskID] = append(times, now)
	return true
}

func defaultIdentityProvider(name string) (identities.Provider, error) {
	switch name {
	case "", "guerrilla":
		return identities.NewGuerrilla(), nil
	case "maildrop":
		return identities.NewMaildrop(), nil
	default:
		return nil, fmt.Errorf("unknown identity provider %q", name)
	}
}

func (s *Server) identityPoller() *identities.Poller {
	factory := s.identityProviderFor
	if factory == nil {
		factory = defaultIdentityProvider
	}
	return &identities.Poller{Store: s.m.PG(), ProviderFor: factory}
}

func identityPrivacy(provider string) string {
	if provider == "maildrop" {
		return "public"
	}
	return "session"
}

func identityDTO(it db.Identity) map[string]any {
	return map[string]any{
		"id": it.ID, "task_id": it.TaskID, "provider": it.Provider, "address": it.Address,
		"label": it.Label, "purpose": it.Purpose, "privacy": identityPrivacy(it.Provider),
		"state": it.State, "created_at": it.CreatedAt, "expires_at": it.ExpiresAt,
		"message_count": it.MessageCount, "undelivered": it.Undelivered,
	}
}

func identityMessageDTO(m db.IdentityMessage, withBody bool) map[string]any {
	out := map[string]any{
		"id": m.ID, "identity_id": m.IdentityID, "provider_msg_id": m.ProviderMsgID,
		"from": m.From, "subject": m.Subject, "received_at": m.ReceivedAt,
		"otp_present": m.OTP != "", "otp_confidence": m.OTPConfidence,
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
		out["score"] = m.Score
	}
	return out
}

func identityPathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid "+key)
		return 0, false
	}
	return id, true
}

func randomUsername() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "u" + hex.EncodeToString(b) // lower hex matches ^[a-z0-9][a-z0-9._-]{2,23}$
} // createIdentity is POST /api/tasks/{id}/identities. A task is eligible only
// while running (schema has no 'active' status); every other state is a 409.
func (s *Server) createIdentity(w http.ResponseWriter, r *http.Request) {
	taskID, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	t, exists := s.m.Task(strconv.FormatInt(taskID, 10))
	if !exists || (t.Status != "" && t.Status != "running") {
		writeErr(w, 409, "no active task")
		return
	}
	if !allowIdentityCreate(taskID) {
		writeErr(w, 429, "identity create rate limit exceeded")
		return
	}
	var req struct {
		Provider string `json:"provider"`
		Label    string `json:"label"`
		Purpose  string `json:"purpose"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	provider := strings.TrimSpace(req.Provider)
	if provider == "" {
		provider = "guerrilla"
	}
	factory := s.identityProviderFor
	if factory == nil {
		factory = defaultIdentityProvider
	}
	adapter, err := factory(provider)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	username := strings.TrimSpace(req.Username)
	if provider == "maildrop" && username == "" {
		username = randomUsername()
	}
	if username != "" && !identities.ValidUsername(username) {
		writeErr(w, 400, "invalid username")
		return
	}
	acct, err := adapter.Create(r.Context(), username, "")
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	it, err := s.m.PG().CreateIdentity(taskID, db.IdentityInput{
		Provider: provider, Address: acct.Address, Label: req.Label, Purpose: req.Purpose,
		Session: acct.Session, ExpiresAt: func() *time.Time {
			if acct.ExpiresAt.IsZero() {
				return nil
			}
			return &acct.ExpiresAt
		}(),
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"identity": identityDTO(it)})
}

func (s *Server) listTaskIdentities(w http.ResponseWriter, r *http.Request) {
	taskID, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	list, err := s.m.PG().ListTaskIdentities(taskID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, it := range list {
		out = append(out, identityDTO(it))
	}
	writeJSON(w, 200, map[string]any{"identities": out})
}

func (s *Server) getIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	it, err := s.m.PG().GetIdentity(id)
	if errors.Is(err, db.ErrIdentityNotFound) {
		writeErr(w, 404, "identity not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"identity": identityDTO(it)})
}

func (s *Server) releaseIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	it, err := s.m.PG().GetIdentity(id)
	if err != nil {
		writeErr(w, 404, "identity not found")
		return
	}
	// Best effort provider call; local state is authoritative.
	if factory := s.identityProviderFor; factory != nil {
		if adapter, err := factory(it.Provider); err == nil {
			_ = adapter.Release(r.Context(), identities.Account{Address: it.Address, Session: it.SessionRef}, "")
		}
	}
	if err := s.m.PG().ReleaseIdentity(it.TaskID, id); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"released": true})
}

func (s *Server) listIdentityMessages(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	undelivered := r.URL.Query().Get("undelivered") == "1"
	msgs, err := s.m.PG().IdentityMessages(id, undelivered)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, identityMessageDTO(m, false))
	}
	writeJSON(w, 200, map[string]any{"messages": out})
}

func (s *Server) checkIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	res, err := s.identityPoller().Check(r.Context(), id, "ui")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(res.Messages))
	for _, m := range res.Messages {
		out = append(out, identityMessageDTO(m, false))
	}
	writeJSON(w, 200, map[string]any{
		"new": res.New, "messages": out, "provider_state": res.ProviderState,
	})
}

func (s *Server) waitIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		TimeoutSeconds int    `json:"timeout_seconds"`
		Match          string `json:"match"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	opts := identities.WaitOptions{Want: req.Match}
	if req.TimeoutSeconds > 0 {
		opts.Timeout = time.Duration(req.TimeoutSeconds) * time.Second
	}
	res, err := s.identityPoller().Wait(r.Context(), id, "agent", opts)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := map[string]any{
		"status": res.Status, "waited_seconds": res.WaitedSeconds, "polls": res.Polls,
	}
	if res.Message != nil {
		out["message"] = identityMessageDTO(*res.Message, true)
	} else {
		out["reason"] = res.Reason
	}
	writeJSON(w, 200, out)
}

func (s *Server) getIdentityMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	m, err := s.m.PG().GetIdentityMessage(id)
	if errors.Is(err, db.ErrIdentityMessageNotFound) {
		writeErr(w, 404, "message not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"message": identityMessageDTO(m, true)})
}

func (s *Server) getIdentityMessageRaw(w http.ResponseWriter, r *http.Request) {
	id, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	m, err := s.m.PG().GetIdentityMessage(id)
	if err != nil {
		writeErr(w, 404, "message not found")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%d.eml", m.ID))
	_, _ = w.Write([]byte("From: " + m.From + "\r\nSubject: " + m.Subject + "\r\n\r\n" + m.BodyText))
}

func (s *Server) bindIdentityEvidence(w http.ResponseWriter, r *http.Request) {
	findingID, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		MessageID int64  `json:"message_id"`
		Role      string `json:"role"`
		Note      string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	b, err := s.m.PG().BindFindingMessage(findingID, req.MessageID, req.Role, req.Note)
	if errors.Is(err, db.ErrIdentityEvidenceDup) {
		writeErr(w, 409, "message already bound")
		return
	}
	if errors.Is(err, db.ErrIdentityEvidenceRole) {
		writeErr(w, 400, err.Error())
		return
	}
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	// Deliberately no write to findings.status.
	writeJSON(w, 201, map[string]any{"binding": b})
}

func (s *Server) unbindIdentityEvidence(w http.ResponseWriter, r *http.Request) {
	findingID, ok := identityPathID(w, r, "id")
	if !ok {
		return
	}
	bid, ok := identityPathID(w, r, "bid")
	if !ok {
		return
	}
	if err := s.m.PG().UnbindFindingEvidence(findingID, bid); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}

func (s *Server) listIdentityProviders(w http.ResponseWriter, r *http.Request) {
	list, err := s.m.PG().ListIdentityProviders()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	enabled := map[string]bool{}
	for _, p := range list {
		enabled[p.Name] = p.Enabled
	}
	out := make([]map[string]any, 0, 2)
	for _, name := range []string{"guerrilla", "maildrop"} {
		available, reason := true, ""
		if adapter, err := defaultIdentityProvider(name); err != nil {
			available, reason = false, err.Error()
		} else {
			available, reason = adapter.Available(r.Context(), "")
		}
		keySet := false
		for _, p := range list {
			if p.Name == name {
				keySet = p.KeySet
			}
		}
		out = append(out, map[string]any{
			"name": name, "enabled": enabled[name] || !rowExists(list, name),
			"available": available, "reason": reason,
			"privacy": identityPrivacy(name), "key_set": keySet,
		})
	}
	writeJSON(w, 200, out)
}

func rowExists(list []db.IdentityProvider, name string) bool {
	for _, p := range list {
		if p.Name == name {
			return true
		}
	}
	return false
}

func (s *Server) putIdentityProvider(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != "guerrilla" && name != "maildrop" {
		writeErr(w, 404, "provider not found")
		return
	}
	var req struct {
		Enabled *bool   `json:"enabled"`
		APIKey  *string `json:"api_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "bad json: "+err.Error())
		return
	}
	p, err := s.m.PG().UpsertIdentityProvider(name, req.Enabled, req.APIKey)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"provider": p})
}

func (s *Server) deleteIdentityProviderKey(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.m.PG().ClearIdentityProviderKey(name); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"key_set": false})
}
