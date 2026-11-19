package tools_browser

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// Tool names exactly match the seeds in agent/toolcatalog.go. Each maps 1:1 to
// the desktop bridge op of the same suffix.
var toolNames = []string{
	"browser_navigate", "browser_click", "browser_type", "browser_key",
	"browser_scroll", "browser_wait", "browser_dom", "browser_text",
	"browser_console", "browser_network", "browser_screenshot", "browser_tabs",
}

// Tools returns the twelve browser_* CoreTools. It is the family constructor
// used by server/assembly.go, named to match the other 014 tool families. The
// host wraps each returned tool with toolaudit.Wrap (FR-010).
func Tools(d Deps) []actool.CoreTool {
	return []actool.CoreTool{
		newNavigate(d), newClick(d), newType(d), newKey(d),
		newScroll(d), newWait(d), newDOM(d), newText(d),
		newConsole(d), newNetwork(d), newScreenshot(d), newTabs(d),
	}
}

// All is an alias of Tools.
func All(d Deps) []actool.CoreTool { return Tools(d) }

// Names returns the exact seed names this family registers.
func Names() []string {
	out := make([]string, len(toolNames))
	copy(out, toolNames)
	return out
}

// --- schema helpers (local: the server package's helpers are unexported) ---

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func intParam(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func boolParam(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func schema(props map[string]any, required ...string) map[string]any {
	req := make([]any, 0, len(required))
	for _, r := range required {
		req = append(req, r)
	}
	return map[string]any{"type": "object", "properties": props, "required": req}
}

func build(name, desc string, readOnly bool, s map[string]any, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: s,
		ReadOnly:   func(json.RawMessage) bool { return readOnly },
		Concurrent: func(json.RawMessage) bool { return false }, // one shared live tab: serialise
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

func fields(in json.RawMessage) (map[string]json.RawMessage, error) {
	if len(in) == 0 || string(in) == "null" {
		return map[string]json.RawMessage{}, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(in, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func sfield(m map[string]json.RawMessage, key string) string {
	raw, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.Trim(string(raw), `"`)
}

func ifield(m map[string]json.RawMessage, key string, def int) int {
	raw, ok := m[key]
	if !ok {
		return def
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	return def
}

func bfield(m map[string]json.RawMessage, key string, def bool) bool {
	raw, ok := m[key]
	if !ok {
		return def
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	return def
}

func invoke(d Deps, ctx context.Context, op string, args any) (actool.Result, error) {
	res, err := d.call(ctx, op, args)
	return asResult(res, err)
}

// --- navigate: the one target-touching browser op; gated before any op is sent ---

func newNavigate(d Deps) actool.CoreTool {
	return build("browser_navigate",
		"Navigate the operator-visible browser tab to a URL. The target-scope gate runs before the request leaves the machine. Returns the final URL and title.",
		false,
		schema(map[string]any{"url": strParam("absolute http(s) URL or about:blank")}, "url"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_navigate: bad input: %v", err)
			}
			rawURL := strings.TrimSpace(sfield(m, "url"))
			if rawURL == "" {
				return fail("browser_navigate: url is required")
			}

			// FR-005 / SC-005: THE gate. It is not model-controlled and it runs
			// BEFORE the op reaches the desktop. A refusal sends no op at all.
			if res := d.gate(ctx, "browser_navigate", rawURL); res.Code != "" {
				return blockResult("browser_navigate", res)
			}

			args := map[string]any{"url": rawURL}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "navigate", args)
		})
}

// --- interaction ops ---

func newClick(d Deps) actool.CoreTool {
	return build("browser_click",
		"Click in the live tab. Provide a CSS selector (element centre) or x/y viewport coordinates, optionally with a button and click count.",
		false,
		schema(map[string]any{
			"selector":    strParam("CSS selector of the element to click"),
			"x":           intParam("viewport x coordinate (alternative to selector)"),
			"y":           intParam("viewport y coordinate (alternative to selector)"),
			"button":      strParam("left | right | middle (default left)"),
			"click_count": intParam("number of clicks (default 1)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_click: bad input: %v", err)
			}
			args := map[string]any{}
			if v := sfield(m, "selector"); v != "" {
				args["selector"] = v
			}
			args["x"] = ifield(m, "x", 0)
			args["y"] = ifield(m, "y", 0)
			if v := sfield(m, "button"); v != "" {
				args["button"] = v
			}
			args["click_count"] = ifield(m, "click_count", 1)
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "click", args)
		})
}

func newType(d Deps) actool.CoreTool {
	return build("browser_type",
		"Insert text into the focused element of the live tab using Input.insertText (not per-key events). Clears the field first when clear is true.",
		false,
		schema(map[string]any{
			"text":  strParam("text to insert"),
			"clear": boolParam("clear the focused field before typing"),
		}, "text"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_type: bad input: %v", err)
			}
			text := sfield(m, "text")
			if text == "" {
				return fail("browser_type: text is required")
			}
			args := map[string]any{"text": text, "clear": bfield(m, "clear", false)}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "type", args)
		})
}

func newKey(d Deps) actool.CoreTool {
	return build("browser_key",
		"Dispatch a keyboard key to the live tab (Input.dispatchKeyEvent). Common keys: Enter, Tab, Escape, Backspace, ArrowDown, Control+A.",
		false,
		schema(map[string]any{
			"key":        strParam("key name, e.g. Enter, Tab, a, Control+A"),
			"code":       strParam("optional DOM code, e.g. KeyA, Enter"),
			"modifiers":  intParam("CDP modifier bitmask: Alt=1, Ctrl=2, Meta=4, Shift=8"),
			"text":       strParam("optional character to emit with the key"),
			"key_code":   intParam("optional Windows virtual key code"),
		}, "key"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_key: bad input: %v", err)
			}
			key := sfield(m, "key")
			if key == "" {
				return fail("browser_key: key is required")
			}
			args := map[string]any{
				"key": key,
			}
			if v := sfield(m, "code"); v != "" {
				args["code"] = v
			}
			args["modifiers"] = ifield(m, "modifiers", 0)
			if v := sfield(m, "text"); v != "" {
				args["text"] = v
			}
			if n := ifield(m, "key_code", 0); n != 0 {
				args["windows_virtual_key_code"] = n
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "key", args)
		})
}

func newScroll(d Deps) actool.CoreTool {
	return build("browser_scroll",
		"Scroll the live tab with a mouse wheel event. deltaY>0 scrolls down. Optional x/y place the wheel over the page.",
		false,
		schema(map[string]any{
			"delta_x": intParam("horizontal scroll delta"),
			"delta_y": intParam("vertical scroll delta (positive = down)"),
			"x":       intParam("viewport x coordinate"),
			"y":       intParam("viewport y coordinate"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_scroll: bad input: %v", err)
			}
			args := map[string]any{
				"delta_x": ifield(m, "delta_x", 0),
				"delta_y": ifield(m, "delta_y", 0),
				"x":       ifield(m, "x", 0),
				"y":       ifield(m, "y", 0),
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "scroll", args)
		})
}

func newWait(d Deps) actool.CoreTool {
	return build("browser_wait",
		"Wait for a bounded delay or until a CSS selector appears in the live tab. Always capped by the desktop timeout.",
		false,
		schema(map[string]any{
			"ms":       intParam("milliseconds to wait (default 500, cap 30000)"),
			"selector": strParam("optional CSS selector to wait for"),
			"timeout":  intParam("overall bound in milliseconds (default 10000, cap 30000)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_wait: bad input: %v", err)
			}
			args := map[string]any{
				"ms":      ifield(m, "ms", 500),
				"timeout": ifield(m, "timeout", 10000),
			}
			if v := sfield(m, "selector"); v != "" {
				args["selector"] = v
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "wait", args)
		})
}

// --- read ops ---

func newDOM(d Deps) actool.CoreTool {
	return build("browser_dom",
		"Read a bounded serialisation of the live tab's DOM (outerHTML), optionally for one CSS selector. Output is capped before it enters the model.",
		true,
		schema(map[string]any{
			"selector":   strParam("optional CSS selector (default document.body)"),
			"max_chars":  intParam("max characters to return (default 65536, cap 200000)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_dom: bad input: %v", err)
			}
			args := map[string]any{"max_chars": ifield(m, "max_chars", 65536)}
			if v := sfield(m, "selector"); v != "" {
				args["selector"] = v
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "dom", args)
		})
}

func newText(d Deps) actool.CoreTool {
	return build("browser_text",
		"Read document.body.innerText of the live tab, capped before it enters the model.",
		true,
		schema(map[string]any{
			"max_chars": intParam("max characters to return (default 65536, cap 200000)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_text: bad input: %v", err)
			}
			args := map[string]any{"max_chars": ifield(m, "max_chars", 65536)}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "text", args)
		})
}

func newConsole(d Deps) actool.CoreTool {
	return build("browser_console",
		"Read the buffered console output of the live tab (ring buffer of 500), with source URL and line for each entry.",
		true,
		schema(map[string]any{
			"clear": boolParam("clear the buffer after reading"),
			"since": intParam("return only entries after this sequence number"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_console: bad input: %v", err)
			}
			args := map[string]any{
				"clear": bfield(m, "clear", false),
				"since": ifield(m, "since", 0),
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "console", args)
		})
}

func newNetwork(d Deps) actool.CoreTool {
	return build("browser_network",
		"Read the buffered network requests and responses of the live tab (ring buffer of 500), with URL, method and status.",
		true,
		schema(map[string]any{
			"clear": boolParam("clear the buffer after reading"),
			"since": intParam("return only entries after this sequence number"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_network: bad input: %v", err)
			}
			args := map[string]any{
				"clear": bfield(m, "clear", false),
				"since": ifield(m, "since", 0),
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "network", args)
		})
}

func newScreenshot(d Deps) actool.CoreTool {
	return build("browser_screenshot",
		"Capture a downscaled JPEG screenshot of the active tab (long edge capped at 1568px, quality 80). The image is written locally; the result returns its path and dimensions. Include base64 data only when explicitly requested.",
		true,
		schema(map[string]any{
			"max_edge":     intParam("long-edge cap in pixels (default 1568)"),
			"quality":      intParam("JPEG quality 1-100 (default 80)"),
			"include_data": boolParam("include downscaled base64 in the result (default false)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_screenshot: bad input: %v", err)
			}
			args := map[string]any{
				"max_edge":     ifield(m, "max_edge", 1568),
				"quality":      ifield(m, "quality", 80),
				"include_data": bfield(m, "include_data", false),
			}
			if d.ScreenshotDir != "" {
				args["screenshot_dir"] = d.ScreenshotDir
			}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			return invoke(d, ctx, "screenshot", args)
		})
}

func newTabs(d Deps) actool.CoreTool {
	return build("browser_tabs",
		"List, create, close or select the operator-visible browser tabs. Actions: list, create, close, select.",
		false,
		schema(map[string]any{
			"action": strParam("list | create | close | select"),
			"tab_id": strParam("tab id for close/select"),
			"url":    strParam("URL for create (http(s) or about:blank)"),
		}, "action"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := fields(in)
			if err != nil {
				return fail("browser_tabs: bad input: %v", err)
			}
			action := strings.ToLower(strings.TrimSpace(sfield(m, "action")))
			switch action {
			case "list", "create", "close", "select":
			default:
				return fail("browser_tabs: action must be list, create, close or select")
			}
			args := map[string]any{"action": action}
			if v := sfield(m, "tab_id"); v != "" {
				args["tab_id"] = v
			}
			if v := sfield(m, "url"); v != "" {
				args["url"] = v
			}
			return invoke(d, ctx, "tabs", args)
		})
}
