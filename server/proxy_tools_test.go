package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/intercept"
	"github.com/abdelrhmansilem/virusai/server/tools_proxy"
	"github.com/abdelrhmansilem/virusai/traffic"
)

// Phase 014 T-03 tests.
//
// The critical invariant is the "one gate": proxy_send and proxy_replay must
// reach intercept/target_gate.go before any packet leaves. The tools call
// intercept.GateRenderedURL by default (Deps.Gate == nil), so the first test
// leaves Gate nil and gives the context a gate-on scope with no Interceptor.
// The REAL gate function then refuses with TARGET_GATE_UNAVAILABLE — proving
// the default path really enters the intercept gate, not a second host check.
// SC-005's stronger proof is asserted: zero capture rows and zero sends.

// countingRecorder records external exchanges without a live traffic dir.
type countingRecorder struct {
	mu   sync.Mutex
	rows []traffic.ExternalExchange
}

func (r *countingRecorder) Record(_ context.Context, e traffic.ExternalExchange) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows = append(r.rows, e)
	return nil
}
func (r *countingRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.rows)
}
func (r *countingRecorder) snapshot() []traffic.ExternalExchange {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.rows)
}

type stubStore struct{ ex tools_proxy.Exchange }

func (s stubStore) Exchange(context.Context, string) (tools_proxy.Exchange, error) { return s.ex, nil }

type stubSend struct {
	mu    sync.Mutex
	calls int
	reqs  []tools_proxy.Request
}

func (s *stubSend) send(_ context.Context, _ string, req *tools_proxy.Request) (*tools_proxy.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	s.reqs = append(s.reqs, *req)
	return &tools_proxy.Response{Status: 200, Header: map[string]string{"Content-Type": "text/plain"}, Body: "ok"}, nil
}
func (s *stubSend) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func proxyToolByName(t *testing.T, name string, deps tools_proxy.Deps) actool.CoreTool {
	t.Helper()
	for _, tool := range tools_proxy.All(deps) {
		if tool.Name() == name {
			return tool
		}
	}
	t.Fatalf("tool %s not found", name)
	return nil
}

func callText(t *testing.T, tool actool.CoreTool, ctx context.Context, in any) string {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tool.Call(ctx, b, nil)
	if err != nil {
		t.Fatalf("%s: unexpected Go error: %v", tool.Name(), err)
	}
	return res.Flatten()
}

// gateOnScopeNoInterceptor is a context whose target gate is ON but whose
// scope carries no Interceptor. The real intercept.GateRenderedURL refuses
// with TARGET_GATE_UNAVAILABLE (see intercept/target_rendered.go:gateRendered),
// so this test needs no database yet still exercises the real gate function.
func gateOnScopeNoInterceptor(taskID string) context.Context {
	return intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID: taskID, Enabled: func() bool { return true }, WaitBound: 0, Interceptor: nil,
	})
}

// TestProxyDefaultGateRefusesBeforeSend is the SC-005 zero-row proof. It uses
// the package DEFAULT gate (Deps.Gate == nil), so a refusal proves the tool
// called the real intercept gate before it touched the network.
func TestProxyDefaultGateRefusesBeforeSend(t *testing.T) {
	ctx := gateOnScopeNoInterceptor("014-gate-task")
	rec := &countingRecorder{}
	sender := &stubSend{}
	const blocked = "out-of-scope-014.example.com"
	deps := tools_proxy.Deps{
		Store: stubStore{ex: tools_proxy.Exchange{
			Method: "GET", URL: "http://" + blocked + "/probe",
			Headers: map[string]string{"Host": blocked},
		}},
		Recorder: rec,
		Send:     sender.send,
	}

	sendOut := callText(t, proxyToolByName(t, "proxy_send", deps), ctx, map[string]any{
		"raw": "GET /probe HTTP/1.1\nHost: " + blocked + "\nAccept: */*\n\n",
	})
	if !strings.Contains(sendOut, "TARGET_GATE_UNAVAILABLE") {
		t.Errorf("proxy_send = %q, want the real gate code TARGET_GATE_UNAVAILABLE", sendOut)
	}

	replayOut := callText(t, proxyToolByName(t, "proxy_replay", deps), ctx, map[string]any{
		"exchange_id": "captured-out-of-scope",
	})
	if !strings.Contains(replayOut, "TARGET_GATE_UNAVAILABLE") {
		t.Errorf("proxy_replay = %q, want the real gate code TARGET_GATE_UNAVAILABLE", replayOut)
	}

	if got := sender.count(); got != 0 {
		t.Errorf("sender called %d times, want 0 (a packet left the machine)", got)
	}
	if got := rec.count(); got != 0 {
		t.Errorf("capture store has %d new rows, want 0 (SC-005 zero-row proof)", got)
	}
}

// TestProxyOutOfScopeZeroRowsPG is the same proof with a LIVE interceptor and
// a real asset block rule: the gate refuses with TARGET_RULE_BLOCKED. Skipped
// when no PostgreSQL is reachable in this environment.
func TestProxyOutOfScopeZeroRowsPG(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("live PG unavailable: %v", err)
	}
	t.Cleanup(func() { m.Close() })

	const blocked = "out-of-scope-014.example.com"
	rule, err := m.pg.CreateAssetInterceptRule("exact_domain", blocked, "014 gate test", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.pg.DeleteAssetInterceptRule(rule.ID) })

	// The rule created above is GLOBAL (CreateAssetInterceptRule), so the gate
	// must be given a global scope. A non-numeric TaskID would make scope.ref()
	// fail with TARGET_GATE_UNAVAILABLE before any rule is read
	// (intercept/target_request.go:66), which would not exercise the rule path.
	ctx := intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		Enabled: func() bool { return true }, WaitBound: 0, Interceptor: m.interceptor,
	})
	rec := &countingRecorder{}
	sender := &stubSend{}
	deps := tools_proxy.Deps{
		Store: stubStore{ex: tools_proxy.Exchange{
			Method: "GET", URL: "http://" + blocked + "/probe",
			Headers: map[string]string{"Host": blocked},
		}},
		Recorder: rec,
		Send:     sender.send,
	}
	for _, want := range []struct {
		name string
		in   map[string]any
	}{
		{"proxy_send", map[string]any{"raw": "GET /probe HTTP/1.1\nHost: " + blocked + "\n\n"}},
		{"proxy_replay", map[string]any{"exchange_id": "e1"}},
	} {
		out := callText(t, proxyToolByName(t, want.name, deps), ctx, want.in)
		if !strings.Contains(out, "TARGET_RULE_BLOCKED") {
			t.Errorf("%s = %q, want TARGET_RULE_BLOCKED", want.name, out)
		}
	}
	if sender.count() != 0 || rec.count() != 0 {
		t.Errorf("send=%d rows=%d, want 0/0", sender.count(), rec.count())
	}
}

// TestProxyReplayOneHeaderDiff proves SC-003: replaying with one changed
// header yields a new exchange whose only differing request field is that
// header. A spy gate counts invocations to prove the gate runs before send.
func TestProxyReplayOneHeaderDiff(t *testing.T) {
	const host = "replay-014.example.com"
	ctx := intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID: "014-diff-task", Enabled: func() bool { return true }, WaitBound: 0,
	})
	original := tools_proxy.Exchange{
		Method: "GET", URL: "http://" + host + "/probe",
		Headers: map[string]string{"Host": host, "X-Test": "original", "User-Agent": "UA"},
		Body:    "",
	}
	rec := &countingRecorder{}
	sender := &stubSend{}

	gateCalls := 0
	deps := tools_proxy.Deps{
		Store:    stubStore{ex: original},
		Recorder: rec,
		Send:     sender.send,
		Gate: func(context.Context, string, string) intercept.TargetResult {
			gateCalls++
			return intercept.TargetResult{} // allow
		},
	}
	res := callText(t, proxyToolByName(t, "proxy_replay", deps), ctx, map[string]any{
		"exchange_id": "captured-in-scope",
		"overrides":   map[string]any{"headers": map[string]string{"X-Test": "changed"}},
	})
	if strings.Contains(strings.ToLower(res), "blocked") {
		t.Fatalf("in-scope replay was blocked: %s", res)
	}
	if gateCalls != 1 {
		t.Fatalf("gate called %d times, want 1 (gate must run before every send)", gateCalls)
	}
	if sender.count() != 1 || rec.count() != 1 {
		t.Fatalf("send=%d rows=%d, want 1/1", sender.count(), rec.count())
	}

	newEx := rec.snapshot()[0]
	if newEx.Method != original.Method || newEx.URL != original.URL || newEx.RequestBody != original.Body {
		t.Errorf("replay changed method/url/body: %+v", newEx)
	}
	if newEx.RequestHeaders["X-VirusAI-Actor"] != "model" ||
		newEx.RequestHeaders["X-VirusAI-Tool"] != "proxy_replay" ||
		newEx.RequestHeaders["X-VirusAI-Task"] != "014-diff-task" {
		t.Errorf("missing attribution headers: %+v", newEx.RequestHeaders)
	}

	diff := []string{}
	for k, v := range newEx.RequestHeaders {
		if is014Attribution(k) {
			continue
		}
		want, ok := original.Headers[k]
		if !ok {
			diff = append(diff, "added:"+k)
			continue
		}
		if want != v {
			diff = append(diff, k+":"+want+"->"+v)
		}
	}
	for k := range original.Headers {
		if _, ok := newEx.RequestHeaders[k]; !ok {
			diff = append(diff, "removed:"+k)
		}
	}
	slices.Sort(diff)
	if !slices.Equal(diff, []string{"X-Test:original->changed"}) {
		t.Errorf("replay diff = %v, want only [X-Test:original->changed]", diff)
	}
}

func is014Attribution(h string) bool {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "x-virusai-actor", "x-virusai-tool", "x-virusai-task":
		return true
	}
	return false
}
