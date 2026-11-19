package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/intercept"
	"github.com/abdelrhmansilem/virusai/server/toolaudit"
	"github.com/abdelrhmansilem/virusai/server/tools_browser"
	"github.com/abdelrhmansilem/virusai/server/tools_proxy"
)

// Phase 014 T-05 tests (headless — no GUI, no live desktop required).
//
// The Caller is the FR-014 seam: a fake stands in for the desktop CDP client.
// The critical invariant is FR-005/SC-005: browser_navigate reaches the ONE
// target gate before any op is sent, and a refusal uses the same error code as
// proxy_send/proxy_replay. FR-012: with no desktop, every tool is a typed
// desktop_unavailable result and the agent loop can continue.

type browserFakeCaller struct {
	calls []browserCallRecord
	res   json.RawMessage
	err   error
}

type browserCallRecord struct {
	op   string
	args json.RawMessage
}

func (f *browserFakeCaller) Call(_ context.Context, op string, args json.RawMessage) (json.RawMessage, error) {
	f.calls = append(f.calls, browserCallRecord{op: op, args: args})
	if f.err != nil {
		return nil, f.err
	}
	if f.res == nil {
		return json.RawMessage(`{"ok":true}`), nil
	}
	return f.res, nil
}

type browserCodeError struct{ code string }

func (e browserCodeError) Error() string { return e.code + ": simulated bridge failure" }
func (e browserCodeError) Code() string  { return e.code }

type browserAuditSink struct{ rows []toolaudit.Record }

func (s *browserAuditSink) WriteAudit(_ context.Context, r toolaudit.Record) error {
	s.rows = append(s.rows, r)
	return nil
}

func browserDeps(c tools_browser.Caller) tools_browser.Deps {
	return tools_browser.Deps{Caller: c, TaskID: func(context.Context) string { return "014-t05-task" }}
}

func browserToolByName(t *testing.T, name string, d tools_browser.Deps) actool.CoreTool {
	t.Helper()
	for _, tool := range tools_browser.Tools(d) {
		if tool.Name() == name {
			return tool
		}
	}
	t.Fatalf("browser tool %s not found", name)
	return nil
}

func browserCall(t *testing.T, tool actool.CoreTool, ctx context.Context, in any) actool.Result {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tool.Call(ctx, b, nil)
	if err != nil {
		t.Fatalf("%s: unexpected Go error (FR-012 requires a typed result): %v", tool.Name(), err)
	}
	return res
}

func browserGateOnNoInterceptor(taskID string) context.Context {
	return intercept.WithTargetScope(context.Background(), intercept.TargetScope{
		TaskID: taskID, Enabled: func() bool { return true }, Interceptor: nil,
	})
}

// TestBrowserToolNamesMatchSeeds proves all 12 op/tool names match the exact
// keys already seeded in agent/toolcatalog.go (no drift, no missing tool).
func TestBrowserToolNamesMatchSeeds(t *testing.T) {
	var seeds []string
	for _, s := range agent.BuiltinToolSeeds() {
		if strings.HasPrefix(s.Key, "browser_") {
			seeds = append(seeds, s.Key)
		}
	}
	got := tools_browser.Names()
	sort.Strings(seeds)
	sort.Strings(got)
	if fmt.Sprint(seeds) != fmt.Sprint(got) {
		t.Fatalf("browser tool names %v do not match catalog seeds %v", got, seeds)
	}
	// The constructor must actually build every name.
	built := map[string]bool{}
	for _, tool := range tools_browser.Tools(browserDeps(nil)) {
		built[tool.Name()] = true
	}
	for _, name := range seeds {
		if !built[name] {
			t.Errorf("constructor missing tool %s", name)
		}
	}
}

// TestBrowserNavigateGateBeforeOp is the SC-005 zero-op proof. A spy gate
// refuses; the fake caller must see ZERO ops. The refusal text uses the exact
// same format and gate code as proxy_send/proxy_replay.
func TestBrowserNavigateGateBeforeOp(t *testing.T) {
	const hostile = "out-of-scope-014.example.com"
	caller := &browserFakeCaller{}
	gateCalls := 0
	d := browserDeps(caller)
	d.Gate = func(_ context.Context, toolName, rawURL string) intercept.TargetResult {
		gateCalls++
		if toolName != "browser_navigate" || !strings.Contains(rawURL, hostile) {
			t.Errorf("gate called with tool=%q url=%q", toolName, rawURL)
		}
		return intercept.TargetResult{Code: intercept.TargetRuleBlocked, Host: hostile, Port: 443}
	}
	out := browserCall(t, browserToolByName(t, "browser_navigate", d), context.Background(), map[string]any{
		"url": "https://" + hostile + "/login",
	})
	want := "browser_navigate blocked by target gate: TARGET_RULE_BLOCKED (" + hostile + ":443)"
	if !out.IsError || out.Flatten() != want {
		t.Fatalf("navigate result = %q (isError=%v), want %q", out.Flatten(), out.IsError, want)
	}
	if gateCalls != 1 {
		t.Fatalf("gate called %d times, want 1", gateCalls)
	}
	if len(caller.calls) != 0 {
		t.Fatalf("caller got %d ops, want 0 (an op left the machine before the gate)", len(caller.calls))
	}
}

// TestBrowserNavigateSameCodeAsProxySend proves the shared error contract:
// with the real default gate and a gate-on scope carrying no interceptor, both
// browser_navigate and proxy_send refuse with TARGET_GATE_UNAVAILABLE.
func TestBrowserNavigateSameCodeAsProxySend(t *testing.T) {
	ctx := browserGateOnNoInterceptor("014-shared-gate")
	const hostile = "https://out-of-scope-014.example.com/probe"

	navCaller := &browserFakeCaller{}
	navOut := browserCall(t, browserToolByName(t, "browser_navigate", browserDeps(navCaller)), ctx, map[string]any{"url": hostile})
	sendOut := browserCall(t, proxyToolByName(t, "proxy_send", tools_proxy.Deps{}), ctx, map[string]any{
		"raw": "GET /probe HTTP/1.1\nHost: out-of-scope-014.example.com\n\n",
	})

	const code = "TARGET_GATE_UNAVAILABLE"
	if !strings.Contains(navOut.Flatten(), code) {
		t.Errorf("browser_navigate = %q, want %s", navOut.Flatten(), code)
	}
	if !strings.Contains(sendOut.Flatten(), code) {
		t.Errorf("proxy_send = %q, want %s", sendOut.Flatten(), code)
	}
	if len(navCaller.calls) != 0 {
		t.Errorf("navigate sent %d ops on a gate refusal, want 0", len(navCaller.calls))
	}
}

// TestBrowserDesktopUnavailableTyped is FR-012: with no desktop every one of
// the 12 tools returns a typed desktop_unavailable error Result, never a Go
// error and never a hang. Coder-typed and bridgeError-shaped caller errors map
// to the same code.
func TestBrowserDesktopUnavailableTyped(t *testing.T) {
	ctx := context.Background()
	tools := tools_browser.Tools(browserDeps(nil)) // Caller == nil
	if len(tools) != 12 {
		t.Fatalf("built %d tools, want 12", len(tools))
	}
	for _, tool := range tools {
		res := browserCall(t, tool, ctx, map[string]any{"url": "https://example.com", "action": "list", "text": "x", "key": "Enter"})
		if !res.IsError || !strings.Contains(res.Flatten(), "desktop_unavailable") {
			t.Errorf("%s = %q (isError=%v), want typed desktop_unavailable", tool.Name(), res.Flatten(), res.IsError)
		}
	}

	// A wired caller whose bridge reports the typed error (two shapes).
	res := browserCall(t, browserToolByName(t, "browser_text", browserDeps(&browserFakeCaller{
		err: browserCodeError{code: "desktop_unavailable"},
	})), ctx, map[string]any{})
	if !res.IsError || !strings.Contains(res.Flatten(), "desktop_unavailable") {
		t.Fatalf("Coder error = %q, want desktop_unavailable", res.Flatten())
	}

	res = browserCall(t, browserToolByName(t, "browser_click", browserDeps(&browserFakeCaller{
		err: errors.New("desktop_unavailable: desktop runtime is not connected"),
	})), ctx, map[string]any{"selector": "#go"})
	if !res.IsError || !strings.Contains(res.Flatten(), "desktop_unavailable") {
		t.Fatalf("bridgeError-shaped error = %q, want desktop_unavailable", res.Flatten())
	}
}

// TestBrowserOpDispatch proves every tool sends the right op with a valid
// args envelope through the injected Caller (the headless CDP seam, FR-014).
func TestBrowserOpDispatch(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, op, argKey string
		in               map[string]any
	}{
		{"browser_navigate", "navigate", "url", map[string]any{"url": "https://allow.example.com/"}},
		{"browser_click", "click", "selector", map[string]any{"selector": "#submit"}},
		{"browser_type", "type", "text", map[string]any{"text": "hello"}},
		{"browser_key", "key", "key", map[string]any{"key": "Enter"}},
		{"browser_scroll", "scroll", "delta_y", map[string]any{"delta_y": 300}},
		{"browser_wait", "wait", "ms", map[string]any{"ms": 10}},
		{"browser_dom", "dom", "max_chars", map[string]any{"selector": "body"}},
		{"browser_text", "text", "max_chars", map[string]any{}},
		{"browser_console", "console", "since", map[string]any{}},
		{"browser_network", "network", "since", map[string]any{}},
		{"browser_screenshot", "screenshot", "quality", map[string]any{}},
		{"browser_tabs", "tabs", "action", map[string]any{"action": "list"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caller := &browserFakeCaller{res: json.RawMessage(`{"ok":true}`)}
			// navigate needs an allowing gate for the op to be sent.
			d := browserDeps(caller)
			d.Gate = func(context.Context, string, string) intercept.TargetResult { return intercept.TargetResult{} }
			out := browserCall(t, browserToolByName(t, tc.name, d), ctx, tc.in)
			if out.IsError {
				t.Fatalf("unexpected error: %s", out.Flatten())
			}
			if len(caller.calls) != 1 {
				t.Fatalf("caller got %d ops, want 1", len(caller.calls))
			}
			got := caller.calls[0]
			if got.op != tc.op {
				t.Errorf("op = %q, want %q", got.op, tc.op)
			}
			var m map[string]json.RawMessage
			if json.Unmarshal(got.args, &m) != nil {
				t.Fatalf("args not a JSON object: %s", got.args)
			}
			if _, ok := m[tc.argKey]; !ok {
				t.Errorf("args %s missing expected key %q", got.args, tc.argKey)
			}
			if !strings.Contains(out.Flatten(), `"ok":true`) {
				t.Errorf("result not forwarded: %s", out.Flatten())
			}
		})
	}
}

// TestBrowserAuditWrapFR010 proves one activity row per call with actor
// model, the task id and the URL target, when wrapped exactly as the host
// wraps every family.
func TestBrowserAuditWrapFR010(t *testing.T) {
	sink := &browserAuditSink{}
	base := browserToolByName(t, "browser_navigate", browserDeps(&browserFakeCaller{res: json.RawMessage(`{"url":"https://ok.example/","title":"OK"}`)}))
	deps := toolaudit.Deps{
		Actor:  "model",
		TaskID: func(context.Context) string { return "014-audit-task" },
		Writer: sink,
	}
	tool := toolaudit.Wrap(base, deps)
	out := browserCall(t, tool, context.Background(), map[string]any{"url": "https://ok.example/"})
	if out.IsError {
		t.Fatalf("navigate failed: %s", out.Flatten())
	}
	if len(sink.rows) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(sink.rows))
	}
	r := sink.rows[0]
	if r.Tool != "browser_navigate" || r.Actor != "model" || r.TaskID != "014-audit-task" ||
		r.Target != "https://ok.example/" || r.Outcome != "success" {
		t.Errorf("audit row = %+v", r)
	}
}
