package server

// FR-014 end-to-end proof, no GUI and no real Chrome binary:
// a fake local CDP page target (in-process httptest + websocket upgrade) is
// driven by the concrete HeadlessCaller through the SAME Caller/CallerFunc
// contract the desktop uses. All 12 browser_* tools run against it.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/intercept"
	"github.com/abdelrhmansilem/virusai/server/tools_browser"
	"github.com/gorilla/websocket"
)

type fakeCDPServer struct {
	t          *testing.T
	srv        *httptest.Server
	mu         sync.Mutex
	methods    []string
	noRespond  map[string]bool
	sendEvents bool
}

func newFakeCDP(t *testing.T, opts ...func(*fakeCDPServer)) *fakeCDPServer {
	t.Helper()
	f := &fakeCDPServer{t: t, noRespond: map[string]bool{}}
	for _, o := range opts {
		o(f)
	}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				return
			}
			var msg struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			f.mu.Lock()
			f.methods = append(f.methods, msg.Method)
			f.mu.Unlock()

			if f.noRespond[msg.Method] {
				continue // simulate a hung CDP command for the timeout test
			}
			if f.sendEvents && (msg.Method == "Runtime.enable" || msg.Method == "Network.enable") {
				_ = c.WriteJSON(map[string]any{"method": "Runtime.consoleAPICalled",
					"params": map[string]any{"type": "log", "args": []map[string]any{{"value": "hello"}}}})
				_ = c.WriteJSON(map[string]any{"method": "Network.requestWillBeSent",
					"params": map[string]any{"requestId": "r1", "request": map[string]any{
						"method": "GET", "url": "https://ok.example/"}, "type": "Document"}})
			}
			_ = c.WriteJSON(map[string]any{"id": msg.ID, "result": fakeCDPResult(msg.Method, msg.Params)})
		}
	}))
	return f
}

func (f *fakeCDPServer) wsURL() string {
	return "ws" + strings.TrimPrefix(f.srv.URL, "http") + "/devtools/page/fake-tab-1"
}

func (f *fakeCDPServer) close() { f.srv.Close() }

func (f *fakeCDPServer) seen(method string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.methods {
		if m == method {
			return true
		}
	}
	return false
}

func rawJSON(s string) json.RawMessage { return json.RawMessage(s) }

func fakeCDPResult(method string, params json.RawMessage) json.RawMessage {
	switch method {
	case "Page.navigate":
		return rawJSON(`{"frameId":"f1","loaderId":"l1"}`)
	case "Runtime.evaluate":
		var p struct {
			Expression string `json:"expression"`
		}
		_ = json.Unmarshal(params, &p)
		switch {
		case strings.Contains(p.Expression, "document.title"):
			return rawJSON(`{"result":{"type":"string","value":"Fake Title"}}`)
		case strings.Contains(p.Expression, "getBoundingClientRect"):
			return rawJSON(`{"result":{"type":"object","value":{"x":10,"y":20}}}`)
		case strings.Contains(p.Expression, "!!document.querySelector"):
			return rawJSON(`{"result":{"type":"boolean","value":true}}`)
		case strings.Contains(p.Expression, "outerHTML"):
			return rawJSON(`{"result":{"type":"object","value":{"html":"<body>hi</body>","truncated":false,"total":13}}}`)
		case strings.Contains(p.Expression, "innerText"):
			return rawJSON(`{"result":{"type":"object","value":{"text":"hi","truncated":false,"total":2}}}`)
		case strings.Contains(p.Expression, "location.href"):
			return rawJSON(`{"result":{"type":"string","value":"https://ok.example/"}}`)
		default:
			return rawJSON(`{"result":{"type":"undefined"}}`)
		}
	case "Page.getLayoutMetrics":
		return rawJSON(`{"cssContentSize":{"width":1280,"height":720}}`)
	case "Page.captureScreenshot":
		return rawJSON(`{"data":"AA=="}`)
	case "Target.getTargets":
		return rawJSON(`{"targetInfos":[{"targetId":"fake-tab-1","type":"page","url":"https://ok.example/","title":"Fake Title"}]}`)
	default:
		return rawJSON(`{}`)
	}
}

func codeOf(err error) string {
	var c interface{ Code() string }
	if errors.As(err, &c) {
		return c.Code()
	}
	return ""
}

// --- concrete CDP dispatch proofs ------------------------------------------

func TestHeadlessCallerDispatchNavigateDOMClick(t *testing.T) {
	f := newFakeCDP(t)
	defer f.close()
	ctx := context.Background()
	h, err := tools_browser.NewHeadlessCaller(f.wsURL(), ctx, tools_browser.WithCallTimeout(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	nav, err := h.Call(ctx, "navigate", json.RawMessage(`{"url":"https://ok.example/"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nav), `"title":"Fake Title"`) || !strings.Contains(string(nav), `"tab_id":"fake-tab-1"`) {
		t.Errorf("navigate result = %s", nav)
	}
	if !f.seen("Page.navigate") {
		t.Errorf("navigate did not issue Page.navigate; methods seen: prove dispatch")
	}

	dom, err := h.Call(ctx, "dom", json.RawMessage(`{"selector":"body","max_chars":100}`))
	if err != nil {
		t.Fatal(err)
	}
	var domObj map[string]any
	if json.Unmarshal(dom, &domObj) != nil || domObj["html"] != "<body>hi</body>" {
		t.Errorf("dom result = %s", dom)
	}
	if !f.seen("Runtime.evaluate") {
		t.Errorf("dom did not issue Runtime.evaluate")
	}

	clk, err := h.Call(ctx, "click", json.RawMessage(`{"selector":"#go"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(clk), `"clicked":true`) || !strings.Contains(string(clk), `"x":10`) {
		t.Errorf("click result = %s", clk)
	}
	if !f.seen("Input.dispatchMouseEvent") {
		t.Errorf("click did not issue Input.dispatchMouseEvent")
	}
}

// --- fail-closed guards -----------------------------------------------------

func TestHeadlessCallerRefusesNonLoopback(t *testing.T) {
	cases := []struct {
		url      string
		mustHide string
	}{
		{"ws://example.com:9222/devtools/page/x", "example.com"},
		{"ws://192.168.1.5:9222/devtools/page/x", "192.168"},
		{"http://127.0.0.1:9222/devtools/page/x", ""}, // wrong scheme
	}
	for _, tc := range cases {
		_, err := tools_browser.NewHeadlessCaller(tc.url, context.Background())
		if err == nil {
			t.Errorf("expected refusal for %q", tc.url)
			continue
		}
		if got := codeOf(err); got != tools_browser.CodeInvalidCDPURL {
			t.Errorf("%q: code = %q, want %q (err=%v)", tc.url, got, tools_browser.CodeInvalidCDPURL, err)
		}
		if tc.mustHide != "" && strings.Contains(err.Error(), tc.mustHide) {
			t.Errorf("%q: error leaks the target host: %s", tc.url, err)
		}
	}
}

func TestHeadlessCallerPerCallTimeout(t *testing.T) {
	f := newFakeCDP(t, func(s *fakeCDPServer) { s.noRespond["Runtime.evaluate"] = true })
	defer f.close()
	h, err := tools_browser.NewHeadlessCaller(f.wsURL(), context.Background(),
		tools_browser.WithCallTimeout(120*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	start := time.Now()
	_, err = h.Call(context.Background(), "dom", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected a typed timeout error")
	}
	if got := codeOf(err); got != tools_browser.CodeCDPTimeout {
		t.Errorf("code = %q, want %q (err=%v)", got, tools_browser.CodeCDPTimeout, err)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("timeout fired after %s, expected ~120ms", elapsed)
	}
	if strings.Contains(err.Error(), f.wsURL()) {
		t.Errorf("timeout error leaks the ws URL: %s", err)
	}
}

func TestHeadlessCallerTabsLifecycleUnsupported(t *testing.T) {
	f := newFakeCDP(t)
	defer f.close()
	h, err := tools_browser.NewHeadlessCaller(f.wsURL(), context.Background(),
		tools_browser.WithCallTimeout(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	for _, action := range []string{"create", "close", "select"} {
		_, err := h.Call(context.Background(), "tabs", json.RawMessage(`{"action":"`+action+`"}`))
		if got := codeOf(err); got != tools_browser.CodeUnsupportedOp {
			t.Errorf("tabs %s: code = %q, want %q (err=%v)", action, got, tools_browser.CodeUnsupportedOp, err)
		}
	}
}

func TestHeadlessCallerConsoleNetworkEvents(t *testing.T) {
	f := newFakeCDP(t, func(s *fakeCDPServer) { s.sendEvents = true })
	defer f.close()
	h, err := tools_browser.NewHeadlessCaller(f.wsURL(), context.Background(),
		tools_browser.WithCallTimeout(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	cres, err := h.Call(context.Background(), "console", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cres), "hello") {
		t.Errorf("console did not buffer Runtime.consoleAPICalled: %s", cres)
	}
	nres, err := h.Call(context.Background(), "network", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nres), "r1") {
		t.Errorf("network did not buffer Network.requestWillBeSent: %s", nres)
	}
}

// --- FR-014 end-to-end: all 12 tools over the concrete headless Caller -----

func TestBrowserToolsOverHeadlessCallerFR014(t *testing.T) {
	f := newFakeCDP(t)
	defer f.close()
	h, err := tools_browser.NewHeadlessCaller(f.wsURL(), context.Background(),
		tools_browser.WithCallTimeout(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	// THE wiring line for headless mode: adapt the concrete Caller through
	// the existing CallerFunc seam. No desktop runtime, no GUI, no Chrome.
	caller := tools_browser.CallerFunc(h.Call)
	d := tools_browser.Deps{
		Caller: caller,
		Gate:   func(context.Context, string, string) intercept.TargetResult { return intercept.TargetResult{} },
	}

	inputs := map[string]any{
		"browser_navigate":   map[string]any{"url": "https://ok.example/"},
		"browser_click":      map[string]any{"selector": "#go"},
		"browser_type":       map[string]any{"text": "hello", "clear": true},
		"browser_key":        map[string]any{"key": "Enter"},
		"browser_scroll":     map[string]any{"delta_y": 300},
		"browser_wait":       map[string]any{"ms": 1},
		"browser_dom":        map[string]any{},
		"browser_text":       map[string]any{},
		"browser_console":    map[string]any{},
		"browser_network":    map[string]any{},
		"browser_screenshot": map[string]any{},
		"browser_tabs":       map[string]any{"action": "list"},
	}

	tools := tools_browser.Tools(d)
	if len(tools) != 12 {
		t.Fatalf("built %d tools, want 12", len(tools))
	}
	for _, tool := range tools {
		in, ok := inputs[tool.Name()]
		if !ok {
			t.Fatalf("no input defined for %s", tool.Name())
		}
		b, _ := json.Marshal(in)
		res, err := tool.Call(context.Background(), b, nil)
		if err != nil {
			t.Errorf("%s: unexpected Go error: %v", tool.Name(), err)
			continue
		}
		if res.IsError {
			t.Errorf("%s: tool error: %s", tool.Name(), res.Flatten())
		}
	}

	// Real CDP methods must have left the process for every dispatch class.
	for _, method := range []string{
		"Page.navigate", "Input.dispatchMouseEvent", "Input.insertText",
		"Input.dispatchKeyEvent", "Runtime.evaluate", "Page.getLayoutMetrics",
		"Page.captureScreenshot", "Target.getTargets",
	} {
		if !f.seen(method) {
			t.Errorf("fake CDP never received %s", method)
		}
	}
}
