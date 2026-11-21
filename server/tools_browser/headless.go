// FR-014: a concrete headless/e2e Caller. It drives a LOCAL Chrome/Playwright
// CDP page target over a websocket, behind the exact same Caller contract the
// desktop uses. No Electron, no GUI, no Playwright binary is needed to test the
// browser_* family: inject HeadlessCaller through Deps.Caller (or CallerFunc).
//
// Fail-closed discipline (mirrors desktop/src/main/browser-bridge.ts):
//   - the constructor refuses any non-loopback host before dialing;
//   - navigate only allows http:, https: and about:blank;
//   - the websocket URL / userinfo token is NEVER echoed into a tool result,
//     an error string, or anything the audit layer can see.
//
// Commands are correlated by integer id; a read pump also collects the Runtime
// and Network events the console/network tools read. Every failure is a
// TypedError with a stable machine code so the engine's typed-error path works
// unchanged.
package tools_browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// callTimeout is the hard per-call bound. WithCallTimeout overrides it
	// (used by the timeout test so the suite never waits the full 8s).
	callTimeout = 8 * time.Second

	// Typed error codes introduced by this adapter. They travel through the
	// existing TypedError/Coder path in deps.go unchanged.
	CodeInvalidCDPURL = "invalid_cdp_url"
	CodeCDPClosed     = "cdp_closed"
	CodeCDPTimeout    = "cdp_timeout"
	CodeCDPError      = "cdp_error"
	CodeUnsupportedOp = "unsupported_op"
)

// Option customises a HeadlessCaller. Only the timeout is configurable; the
// loopback guard and the URL redaction are not optional.
type Option func(*HeadlessCaller)

// WithCallTimeout sets the per-CDP-command timeout. Values <= 0 are ignored.
func WithCallTimeout(d time.Duration) Option {
	return func(h *HeadlessCaller) {
		if d > 0 {
			h.callTimeout = d
		}
	}
}

// HeadlessCaller implements Caller over one local CDP page websocket.
type HeadlessCaller struct {
	wsURL       string
	id          string // page target id from the ws path; used as tab_id
	conn        *websocket.Conn
	ctx         context.Context
	cancel      context.CancelFunc
	callTimeout time.Duration

	writeMu sync.Mutex // websocket writes must be serialised
	mu      sync.Mutex // guards nextID/pending
	nextID  int64
	pending map[int64]chan cdpResponse

	consoleBuf *eventRing
	networkBuf *eventRing

	closeOnce sync.Once
}

// cdpResponse is what the read pump hands back to the waiting Call.
type cdpResponse struct {
	Result json.RawMessage
	Err    error
}

// cdpMessage is the envelope of both CDP responses (id present) and events
// (method present).
type cdpMessage struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// NewHeadlessCaller connects to a local CDP page websocket. A non-loopback
// host is refused before any dial, so a tool can never be pointed off-box.
func NewHeadlessCaller(wsURL string, ctx context.Context, opts ...Option) (*HeadlessCaller, error) {
	u, err := url.Parse(wsURL)
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") {
		return nil, NewTypedError(CodeInvalidCDPURL, "invalid CDP websocket URL: expected ws:// or wss://")
	}
	host := u.Hostname()
	if host == "" || !(strings.EqualFold(host, "localhost") || isLoopbackIP(host)) {
		// Deliberately do NOT include the host/URL in the message: it could
		// carry a token and end up in a tool result or an activity row.
		return nil, NewTypedError(CodeInvalidCDPURL, "refusing non-loopback CDP host (local instances only)")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	h := &HeadlessCaller{
		wsURL:       wsURL,
		id:          pageID(u.Path),
		callTimeout: callTimeout,
		pending:     make(map[int64]chan cdpResponse),
		consoleBuf:  newEventRing(500),
		networkBuf:  newEventRing(500),
	}
	for _, o := range opts {
		o(h)
	}
	cctx, cancel := context.WithCancel(ctx)
	h.ctx, h.cancel = cctx, cancel

	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = h.callTimeout
	dialer.Proxy = nil // never route a local CDP connection through a proxy
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		cancel()
		return nil, NewTypedError(CodeCDPClosed, "CDP websocket dial failed")
	}
	h.conn = conn
	go h.readPump()

	// Enable the domains whose events back console/network. Best effort: a
	// Chrome that refuses one domain simply yields an empty buffer.
	_, _ = h.send("Runtime.enable", map[string]any{})
	_, _ = h.send("Network.enable", map[string]any{})
	_, _ = h.send("Page.enable", map[string]any{})
	return h, nil
}

// Close releases the websocket and unblocks every in-flight Call.
func (h *HeadlessCaller) Close() error {
	var err error
	h.closeOnce.Do(func() {
		h.cancel()
		if h.conn != nil {
			err = h.conn.Close()
		}
	})
	return err
}

// Call implements Caller. op is one of the 12 browser ops.
func (h *HeadlessCaller) Call(ctx context.Context, op string, args json.RawMessage) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, NewTypedError(CodeCDPClosed, "call context cancelled")
	}
	m, err := fields(args) // fields/sfield/ifield/bfield live in tools.go (same package)
	if err != nil {
		return nil, NewTypedError("bad_request", err.Error())
	}
	switch op {
	case "navigate":
		return h.navigate(ctx, m)
	case "click":
		return h.click(ctx, m)
	case "type":
		return h.typeText(ctx, m)
	case "key":
		return h.key(ctx, m)
	case "scroll":
		return h.scroll(ctx, m)
	case "wait":
		return h.wait(ctx, m)
	case "dom":
		return h.dom(ctx, m)
	case "text":
		return h.textOp(ctx, m)
	case "console":
		return h.console(ctx, m)
	case "network":
		return h.network(ctx, m)
	case "screenshot":
		return h.screenshot(ctx, m)
	case "tabs":
		return h.tabs(ctx, m)
	default:
		return nil, NewTypedError(CodeUnsupportedOp, "op not supported by headless CDP adapter: "+op)
	}
}

// --- websocket plumbing -----------------------------------------------------

func (h *HeadlessCaller) readPump() {
	defer h.failPending(NewTypedError(CodeCDPClosed, "CDP websocket closed"))
	for {
		_, data, err := h.conn.ReadMessage()
		if err != nil {
			return
		}
		var m cdpMessage
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if m.ID != 0 {
			h.mu.Lock()
			ch := h.pending[m.ID]
			delete(h.pending, m.ID)
			h.mu.Unlock()
			if ch == nil {
				continue
			}
			r := cdpResponse{Result: m.Result}
			if m.Error != nil {
				r.Err = NewTypedError(CodeCDPError, h.sanitize(m.Error.Message))
			}
			select {
			case ch <- r:
			default:
			}
			continue
		}
		h.handleEvent(m.Method, m.Params)
	}
}

func (h *HeadlessCaller) failPending(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, ch := range h.pending {
		delete(h.pending, id)
		select {
		case ch <- cdpResponse{Err: err}:
		default:
		}
	}
}

// send issues one CDP command and waits for its id-matched response, bounded
// by the per-call timeout and by both contexts.
func (h *HeadlessCaller) send(method string, params any) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	pb, err := json.Marshal(params)
	if err != nil {
		return nil, NewTypedError("bad_request", err.Error())
	}
	id := atomic.AddInt64(&h.nextID, 1)
	ch := make(chan cdpResponse, 1)
	h.mu.Lock()
	h.pending[id] = ch
	h.mu.Unlock()

	msg, _ := json.Marshal(struct {
		ID     int64           `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}{id, method, pb})

	h.writeMu.Lock()
	werr := h.conn.WriteMessage(websocket.TextMessage, msg)
	h.writeMu.Unlock()
	if werr != nil {
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
		return nil, NewTypedError(CodeCDPClosed, "CDP write failed")
	}

	timer := time.NewTimer(h.callTimeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		if r.Err != nil {
			return nil, r.Err
		}
		return r.Result, nil
	case <-timer.C:
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
		return nil, NewTypedError(CodeCDPTimeout, method+" timed out after "+h.callTimeout.String())
	case <-h.ctx.Done():
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
		return nil, NewTypedError(CodeCDPClosed, "CDP caller closed")
	}
}

// sanitize guarantees neither the ws URL nor its userinfo token can escape
// into an error string (and therefore a tool result or audit row).
func (h *HeadlessCaller) sanitize(s string) string {
	if s == "" {
		return "CDP command failed"
	}
	s = strings.ReplaceAll(s, h.wsURL, "[redacted]")
	if u, err := url.Parse(h.wsURL); err == nil && u.User != nil {
		s = strings.ReplaceAll(s, u.User.String(), "[redacted]")
	}
	if len(s) > 500 {
		s = s[:500] + "..."
	}
	return s
}

// --- op implementations -----------------------------------------------------

func (h *HeadlessCaller) navigate(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	raw := strings.TrimSpace(sfield(m, "url"))
	if !safeCDPURL(raw) {
		return nil, NewTypedError("navigation_blocked", "refusing unsafe URL; only http, https and about:blank are allowed")
	}
	res, err := h.send("Page.navigate", map[string]any{"url": raw})
	if err != nil {
		return nil, err
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(res, &nav)
	if nav.ErrorText != "" {
		return nil, NewTypedError("navigation_blocked", h.sanitize(nav.ErrorText))
	}
	title := ""
	if tr, err := h.send("Runtime.evaluate", map[string]any{"expression": "document.title", "returnByValue": true}); err == nil {
		if v, ok := evalValue(tr); ok {
			_ = json.Unmarshal(v, &title)
		}
	}
	return mustJSON(map[string]any{"url": raw, "title": title, "tab_id": h.id})
}

func (h *HeadlessCaller) click(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	sel := sfield(m, "selector")
	x, y := ifield(m, "x", 0), ifield(m, "y", 0)
	if sel != "" {
		expr := "(()=>{const e=document.querySelector(" + jsString(sel) + ");if(!e)return null;" +
			"const r=e.getBoundingClientRect();return {x:r.left+r.width/2,y:r.top+r.height/2};})()"
		r, err := h.send("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
		if err != nil {
			return nil, err
		}
		v, ok := evalValue(r)
		if !ok {
			return nil, NewTypedError("bad_request", "selector matched no element")
		}
		var c struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		}
		if json.Unmarshal(v, &c) != nil {
			return nil, NewTypedError("bad_request", "bad selector geometry")
		}
		x, y = int(c.X), int(c.Y)
	}
	button := sfield(m, "button")
	if button != "right" && button != "middle" {
		button = "left"
	}
	buttons := 1
	if button == "right" {
		buttons = 2
	} else if button == "middle" {
		buttons = 4
	}
	base := map[string]any{"x": x, "y": y, "button": button, "buttons": buttons,
		"clickCount": clamp(ifield(m, "click_count", 1), 1, 5)}
	if _, err := h.send("Input.dispatchMouseEvent", merge(base, map[string]any{"type": "mouseMoved", "button": "none", "buttons": 0})); err != nil {
		return nil, err
	}
	if _, err := h.send("Input.dispatchMouseEvent", merge(base, map[string]any{"type": "mousePressed"})); err != nil {
		return nil, err
	}
	if _, err := h.send("Input.dispatchMouseEvent", merge(base, map[string]any{"type": "mouseReleased"})); err != nil {
		return nil, err
	}
	return mustJSON(map[string]any{"clicked": true, "x": x, "y": y, "selector": sel, "tab_id": h.id})
}

func (h *HeadlessCaller) typeText(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	text := sfield(m, "text")
	if text == "" {
		return nil, NewTypedError("bad_request", "text is required")
	}
	if bfield(m, "clear", false) {
		ctrlA := map[string]any{"key": "a", "code": "KeyA", "modifiers": 2,
			"windowsVirtualKeyCode": 65, "nativeVirtualKeyCode": 65}
		if _, err := h.send("Input.dispatchKeyEvent", merge(ctrlA, map[string]any{"type": "keyDown"})); err != nil {
			return nil, err
		}
		if _, err := h.send("Input.dispatchKeyEvent", merge(ctrlA, map[string]any{"type": "keyUp"})); err != nil {
			return nil, err
		}
	}
	if _, err := h.send("Input.insertText", map[string]any{"text": text}); err != nil {
		return nil, err
	}
	return mustJSON(map[string]any{"inserted": len(text), "tab_id": h.id})
}

func (h *HeadlessCaller) key(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	raw := sfield(m, "key")
	if raw == "" {
		return nil, NewTypedError("bad_request", "key is required")
	}
	mods := clamp(ifield(m, "modifiers", 0), 0, 15)
	name := raw
	if strings.Contains(raw, "+") {
		parts := strings.Split(raw, "+")
		name = parts[len(parts)-1]
		for _, p := range parts[:len(parts)-1] {
			switch strings.ToLower(p) {
			case "ctrl", "control":
				mods |= 2
			case "alt":
				mods |= 1
			case "shift":
				mods |= 8
			case "meta", "cmd":
				mods |= 4
			}
		}
	}
	type specialKey struct {
		code, text string
		vk         int
	}
	special := map[string]specialKey{
		"Enter": {"Enter", "\r", 13}, "Tab": {"Tab", "", 9},
		"Escape": {"Escape", "", 27}, "Esc": {"Escape", "", 27},
		"Backspace": {"Backspace", "", 8}, "Delete": {"Delete", "", 46},
		"ArrowDown": {"ArrowDown", "", 40}, "ArrowUp": {"ArrowUp", "", 38},
		"ArrowLeft": {"ArrowLeft", "", 37}, "ArrowRight": {"ArrowRight", "", 39},
		"Home": {"Home", "", 36}, "End": {"End", "", 35},
	}
	code, vk, text := "", 0, ""
	if s, ok := special[name]; ok {
		code, vk, text = s.code, s.vk, s.text
	} else {
		code = sfield(m, "code")
		if code == "" {
			if len(name) == 1 {
				code = "Key" + strings.ToUpper(name)
			} else {
				code = name
			}
		}
		if len(name) == 1 {
			vk = int(strings.ToUpper(name)[0])
		} else {
			vk = ifield(m, "key_code", 0)
		}
		text = sfield(m, "text")
	}
	vk = clamp(vk, 0, 255)
	base := map[string]any{"key": name, "code": code, "modifiers": mods,
		"windowsVirtualKeyCode": vk, "nativeVirtualKeyCode": vk}
	if text != "" {
		base["text"] = text
	}
	if _, err := h.send("Input.dispatchKeyEvent", merge(base, map[string]any{"type": "keyDown"})); err != nil {
		return nil, err
	}
	up := map[string]any{"key": name, "code": code, "modifiers": mods,
		"windowsVirtualKeyCode": vk, "nativeVirtualKeyCode": vk}
	if _, err := h.send("Input.dispatchKeyEvent", merge(up, map[string]any{"type": "keyUp"})); err != nil {
		return nil, err
	}
	return mustJSON(map[string]any{"key": name, "tab_id": h.id})
}

func (h *HeadlessCaller) scroll(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	_, err := h.send("Input.dispatchMouseEvent", map[string]any{
		"type": "mouseWheel", "x": ifield(m, "x", 0), "y": ifield(m, "y", 0),
		"deltaX": ifield(m, "delta_x", 0), "deltaY": ifield(m, "delta_y", 0),
		"button": "none", "buttons": 0, "pointerType": "mouse",
	})
	if err != nil {
		return nil, err
	}
	return mustJSON(map[string]any{"scrolled": true, "tab_id": h.id})
}

func (h *HeadlessCaller) wait(ctx context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	budget := h.callTimeout
	if t := ifield(m, "timeout", 10000); t > 0 && time.Duration(t)*time.Millisecond < budget {
		budget = time.Duration(t) * time.Millisecond
	}
	sel := sfield(m, "selector")
	if sel == "" {
		ms := clamp(ifield(m, "ms", 500), 0, 30000)
		d := time.Duration(ms) * time.Millisecond
		if d > budget {
			d = budget
		}
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return nil, NewTypedError(CodeCDPClosed, "call cancelled")
		case <-h.ctx.Done():
			return nil, NewTypedError(CodeCDPClosed, "CDP caller closed")
		}
		return mustJSON(map[string]any{"waited_ms": ms, "tab_id": h.id})
	}

	expr := "!!document.querySelector(" + jsString(sel) + ")"
	start := time.Now()
	for {
		r, err := h.send("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
		if err != nil {
			return nil, err
		}
		if v, ok := evalValue(r); ok {
			var found bool
			if json.Unmarshal(v, &found) == nil && found {
				return mustJSON(map[string]any{"selector": sel, "found": true,
					"waited_ms": time.Since(start).Milliseconds(), "tab_id": h.id})
			}
		}
		if elapsed := time.Since(start); elapsed >= budget {
			return nil, NewTypedError("bad_request", "timed out waiting for selector: "+sel)
		}
		d := 100 * time.Millisecond
		if rem := budget - time.Since(start); rem < d {
			d = rem
		}
		if d < time.Millisecond {
			d = time.Millisecond
		}
		t := time.NewTimer(d)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return nil, NewTypedError(CodeCDPClosed, "call cancelled")
		case <-h.ctx.Done():
			t.Stop()
			return nil, NewTypedError(CodeCDPClosed, "CDP caller closed")
		}
		t.Stop()
	}
}

func (h *HeadlessCaller) dom(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	max := clamp(ifield(m, "max_chars", 65536), 1, 200000)
	sel := sfield(m, "selector")
	target := "document.body"
	if sel != "" {
		target = "document.querySelector(" + jsString(sel) + ")"
	}
	expr := fmt.Sprintf(`(()=>{const e=%s;if(!e)return null;const s=e.outerHTML||"";`+
		`return {html:s.length>%[2]d?s.slice(0,%[2]d):s,truncated:s.length>%[2]d,total:s.length};})()`, target, max)
	r, err := h.send("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
	if err != nil {
		return nil, err
	}
	v, ok := evalValue(r)
	if !ok {
		return nil, NewTypedError("bad_request", "selector matched no element")
	}
	var obj map[string]any
	if json.Unmarshal(v, &obj) != nil {
		return nil, NewTypedError("op_failed", "bad dom result")
	}
	obj["tab_id"] = h.id
	return mustJSON(obj)
}

func (h *HeadlessCaller) textOp(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	max := clamp(ifield(m, "max_chars", 65536), 1, 200000)
	expr := fmt.Sprintf(`(()=>{const s=document.body?document.body.innerText:"";`+
		`return {text:s.length>%[1]d?s.slice(0,%[1]d):s,truncated:s.length>%[1]d,total:s.length};})()`, max)
	r, err := h.send("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
	if err != nil {
		return nil, err
	}
	obj := map[string]any{"text": "", "truncated": false, "total": 0}
	if v, ok := evalValue(r); ok {
		if json.Unmarshal(v, &obj) != nil {
			obj = map[string]any{"text": "", "truncated": false, "total": 0}
		}
	}
	obj["tab_id"] = h.id
	return mustJSON(obj)
}

func (h *HeadlessCaller) console(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	since := int64(ifield(m, "since", 0))
	entries := h.consoleBuf.since(since)
	next := h.consoleBuf.last()
	if bfield(m, "clear", false) {
		h.consoleBuf.clear()
	}
	return mustJSON(map[string]any{"entries": entries, "next_seq": next, "buffered": len(entries), "tab_id": h.id})
}

func (h *HeadlessCaller) network(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	since := int64(ifield(m, "since", 0))
	entries := h.networkBuf.since(since)
	next := h.networkBuf.last()
	if bfield(m, "clear", false) {
		h.networkBuf.clear()
	}
	return mustJSON(map[string]any{"entries": entries, "next_seq": next, "buffered": len(entries), "tab_id": h.id})
}

func (h *HeadlessCaller) screenshot(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	maxEdge := clamp(ifield(m, "max_edge", 1568), 320, 4000)
	quality := clamp(ifield(m, "quality", 80), 1, 100)

	metrics, err := h.send("Page.getLayoutMetrics", map[string]any{})
	if err != nil {
		return nil, err
	}
	w, height := 1280.0, 720.0
	var mm struct {
		CSS     map[string]float64 `json:"cssContentSize"`
		Content map[string]float64 `json:"contentSize"`
	}
	if json.Unmarshal(metrics, &mm) == nil {
		if v, ok := mm.CSS["width"]; ok {
			w = v
		}
		if v, ok := mm.CSS["height"]; ok {
			height = v
		}
		if w <= 0 {
			if v, ok := mm.Content["width"]; ok {
				w = v
			}
		}
		if height <= 0 {
			if v, ok := mm.Content["height"]; ok {
				height = v
			}
		}
	}
	if w < 1 {
		w = 1
	}
	if height < 1 {
		height = 1
	}
	scale := math.Min(1, float64(maxEdge)/math.Max(w, height))
	clip := map[string]any{"x": 0, "y": 0, "width": w, "height": height, "scale": scale}

	shot, err := h.send("Page.captureScreenshot", map[string]any{
		"format": "jpeg", "quality": quality, "captureBeyondViewport": false,
		"fromSurface": true, "clip": clip,
	})
	if err != nil {
		return nil, err
	}
	var s struct {
		Data string `json:"data"`
	}
	_ = json.Unmarshal(shot, &s)
	data := s.Data

	filePath := ""
	if dir := sfield(m, "screenshot_dir"); dir != "" && data != "" {
		if raw, e := base64.StdEncoding.DecodeString(data); e == nil {
			if e = os.MkdirAll(dir, 0o755); e == nil {
				fp := filepath.Join(dir, fmt.Sprintf("shot-%d-%s.jpg", time.Now().UnixNano(), sanitizeID(h.id)))
				if e = os.WriteFile(fp, raw, 0o644); e == nil {
					filePath = fp
				}
			}
		}
	}
	out := map[string]any{
		"path": filePath, "format": "jpeg", "quality": quality,
		"width": int(math.Round(w * scale)), "height": int(math.Round(height * scale)),
		"bytes": len(data) * 3 / 4, "tab_id": h.id,
	}
	if bfield(m, "include_data", false) {
		out["data"] = data
	}
	return mustJSON(out)
}

func (h *HeadlessCaller) tabs(_ context.Context, m map[string]json.RawMessage) (json.RawMessage, error) {
	action := strings.ToLower(strings.TrimSpace(sfield(m, "action")))
	switch action {
	case "list":
		if res, err := h.send("Target.getTargets", map[string]any{}); err == nil {
			var tr struct {
				TargetInfos []struct {
					TargetID string `json:"targetId"`
					URL      string `json:"url"`
					Title    string `json:"title"`
					Type     string `json:"type"`
				} `json:"targetInfos"`
			}
			if json.Unmarshal(res, &tr) == nil {
				out := []map[string]any{}
				for _, t := range tr.TargetInfos {
					if t.Type == "" || t.Type == "page" {
						out = append(out, map[string]any{"id": t.TargetID, "url": t.URL,
							"title": t.Title, "active": t.TargetID == h.id})
					}
				}
				if len(out) > 0 {
					return mustJSON(map[string]any{"tabs": out, "active": h.id})
				}
			}
		}
		// Fallback: this page's own location/title, read over CDP. Never fake.
		urlStr, title := "", ""
		if r, e := h.send("Runtime.evaluate", map[string]any{"expression": "location.href", "returnByValue": true}); e == nil {
			if v, ok := evalValue(r); ok {
				_ = json.Unmarshal(v, &urlStr)
			}
		}
		if r, e := h.send("Runtime.evaluate", map[string]any{"expression": "document.title", "returnByValue": true}); e == nil {
			if v, ok := evalValue(r); ok {
				_ = json.Unmarshal(v, &title)
			}
		}
		return mustJSON(map[string]any{
			"tabs":   []map[string]any{{"id": h.id, "url": urlStr, "title": title, "active": true}},
			"active": h.id,
		})
	case "create", "close", "select":
		// These are browser-target lifecycle operations. This adapter is bound
		// to one CDP page target; doing them via browser-domain commands would
		// misroute subsequent ops. Playwright's BrowserContext owns this.
		return nil, NewTypedError(CodeUnsupportedOp,
			"tabs "+action+" requires a browser-level CDP session; this adapter is bound to one page target. Use a Playwright-backed Caller for tab lifecycle")
	default:
		return nil, NewTypedError("bad_request", "action must be list, create, close or select")
	}
}

// --- event collection (backs console/network) ------------------------------

func (h *HeadlessCaller) handleEvent(method string, params json.RawMessage) {
	switch method {
	case "Runtime.consoleAPICalled":
		var p struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
			StackTrace struct {
				CallFrames []struct {
					URL          string `json:"url"`
					LineNumber   int    `json:"lineNumber"`
					ColumnNumber int    `json:"columnNumber"`
				} `json:"callFrames"`
			} `json:"stackTrace"`
			Timestamp float64 `json:"timestamp"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		parts := []string{}
		for _, a := range p.Args {
			if a.Value != nil {
				parts = append(parts, fmt.Sprint(a.Value))
			} else if a.Description != "" {
				parts = append(parts, a.Description)
			}
		}
		frame := struct {
			URL          string
			LineNumber   int
			ColumnNumber int
		}{}
		if len(p.StackTrace.CallFrames) > 0 {
			f := p.StackTrace.CallFrames[0]
			frame.URL, frame.LineNumber, frame.ColumnNumber = f.URL, f.LineNumber, f.ColumnNumber
		}
		h.consoleBuf.push(map[string]any{
			"type": p.Type, "text": strings.Join(parts, " "), "url": frame.URL,
			"line": frame.LineNumber + 1, "column": frame.ColumnNumber + 1,
			"timestamp": p.Timestamp,
		})
	case "Network.requestWillBeSent":
		var p struct {
			RequestID string `json:"requestId"`
			Request   struct {
				Method string `json:"method"`
				URL    string `json:"url"`
			} `json:"request"`
			Type      string  `json:"type"`
			Timestamp float64 `json:"timestamp"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		h.networkBuf.push(map[string]any{"requestId": p.RequestID, "phase": "request",
			"method": p.Request.Method, "url": p.Request.URL, "status": 0, "statusText": "",
			"mimeType": "", "resourceType": p.Type, "timestamp": p.Timestamp})
	case "Network.responseReceived":
		var p struct {
			RequestID string `json:"requestId"`
			Response  struct {
				URL        string `json:"url"`
				Status     int    `json:"status"`
				StatusText string `json:"statusText"`
				MimeType   string `json:"mimeType"`
			} `json:"response"`
			Type      string  `json:"type"`
			Timestamp float64 `json:"timestamp"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		h.networkBuf.push(map[string]any{"requestId": p.RequestID, "phase": "response",
			"method": "", "url": p.Response.URL, "status": p.Response.Status,
			"statusText": p.Response.StatusText, "mimeType": p.Response.MimeType,
			"resourceType": p.Type, "timestamp": p.Timestamp})
	}
}

// eventRing is a bounded, seq-numbered buffer identical in shape to the
// desktop bridge's Ring (cap 500, since(n), lastSeq, clear).
type eventRing struct {
	mu    sync.Mutex
	cap   int
	items []map[string]any
	next  int64
}

func newEventRing(cap int) *eventRing { return &eventRing{cap: cap} }

func (r *eventRing) push(v map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next++
	v["seq"] = r.next
	r.items = append(r.items, v)
	if len(r.items) > r.cap {
		r.items = append([]map[string]any(nil), r.items[len(r.items)-r.cap:]...)
	}
}

func (r *eventRing) since(n int64) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []map[string]any{}
	for _, it := range r.items {
		if v, ok := it["seq"].(int64); ok && v > n {
			out = append(out, it)
		}
	}
	return out
}

func (r *eventRing) last() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.next
}

func (r *eventRing) clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = nil
}

// --- small helpers ----------------------------------------------------------

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func pageID(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 && i < len(p)-1 {
		return p[i+1:]
	}
	return "page"
}

func safeCDPURL(raw string) bool {
	if strings.EqualFold(strings.TrimSpace(raw), "about:blank") {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func merge(base, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

func clamp(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

func mustJSON(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, NewTypedError("bad_request", err.Error())
	}
	return b, nil
}

// evalValue extracts Runtime.evaluate's `.result.value` from a raw CDP result.
func evalValue(raw json.RawMessage) (json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var env map[string]json.RawMessage
	if json.Unmarshal(raw, &env) != nil {
		return nil, false
	}
	r, ok := env["result"]
	if !ok {
		return nil, false
	}
	var rm map[string]json.RawMessage
	if json.Unmarshal(r, &rm) != nil {
		return nil, false
	}
	v, ok := rm["value"]
	if !ok || string(v) == "null" {
		return nil, false
	}
	return v, true
}

func sanitizeID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
