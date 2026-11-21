package tools_proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// Tools returns the eight proxy_* tools. It is the family constructor used by
// server/assembly.go, named to match the other 014 tool families.
func Tools(d Deps) []actool.CoreTool {
	return []actool.CoreTool{
		newPending(d), newInspect(d), newDecide(d),
		newRulesList(d), newRulesAdd(d), newRulesRemove(d),
		newReplay(d), newSend(d),
	}
}

// All is an alias of Tools.
func All(d Deps) []actool.CoreTool { return Tools(d) }

// --- schema helpers (local: the server package's helpers are unexported) ---

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func intParam(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func objSchema(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		req := make([]any, len(required))
		for i, r := range required {
			req[i] = r
		}
		m["required"] = req
	}
	return m
}

func build(name, desc string, schema map[string]any, readOnly bool, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: schema,
		ReadOnly:   func(json.RawMessage) bool { return readOnly },
		Concurrent: func(json.RawMessage) bool { return true },
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

// parseID accepts a number or a numeric string, as the other VirusAI tools do.
func parseID(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v
	}
	return 0
}

func idField(in map[string]json.RawMessage, keys ...string) int64 {
	for _, k := range keys {
		if raw, ok := in[k]; ok {
			if id := parseID(raw); id != 0 {
				return id
			}
		}
	}
	return 0
}

func rawFields(in json.RawMessage) (map[string]json.RawMessage, error) {
	if len(in) == 0 || string(in) == "null" {
		return map[string]json.RawMessage{}, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(in, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func stringField(m map[string]json.RawMessage, key string) string {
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

func overridesField(m map[string]json.RawMessage) *overrides {
	raw, ok := m["overrides"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var o overrides
	if json.Unmarshal(raw, &o) != nil {
		return nil
	}
	return &o
}

// attributionTask prefers the scope's task id (authoritative) over a model
// supplied one, so a tool call cannot attribute its exchange to another task.
func attributionTask(ctx context.Context, m map[string]json.RawMessage) string {
	if id := taskIDFrom(ctx); id != "" {
		return id
	}
	if v := stringField(m, "task_id"); v != "" {
		return v
	}
	return ""
}

// --- read / decide / rules: thin wrappers over the existing handlers ---

func newPending(d Deps) actool.CoreTool {
	return build("proxy_pending",
		"List the requests currently paused for a human decision in the intercept queue. Maps to the existing GET /api/intercept/pending handler.",
		objSchema(map[string]any{}), true,
		func(ctx context.Context, _ json.RawMessage) (actool.Result, error) {
			if d.Callers.Pending == nil {
				return fail("proxy_pending is not wired in this session")
			}
			out, err := d.Callers.Pending(ctx)
			if err != nil {
				return fail("%v", err)
			}
			return actool.Text(string(out)), nil
		})
}

func newInspect(d Deps) actool.CoreTool {
	return build("proxy_inspect",
		"Inspect one paused request by its pending id. Maps to the existing GET /api/intercept/pending/{id} handler.",
		objSchema(map[string]any{"id": intParam("pending request id")}, "id"), true,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			id := idField(m, "id")
			if id == 0 {
				return fail("id is required")
			}
			if d.Callers.Inspect == nil {
				return fail("proxy_inspect is not wired in this session")
			}
			out, err := d.Callers.Inspect(ctx, id)
			if err != nil {
				return fail("%v", err)
			}
			return actool.Text(string(out)), nil
		})
}

func newDecide(d Deps) actool.CoreTool {
	return build("proxy_decide",
		"Decide a paused request: action allow or deny. allow/deny map to the existing POST /api/intercept/pending/{id}/decide handler. action=edit is not available and returns a typed error (never an implicit allow). The decision is recorded with actor model.",
		objSchema(map[string]any{
			"id":             intParam("pending request id"),
			"action":         strParam("allow | deny (edit is unsupported and returns a typed error)"),
			"edited_request": strParam("accepted for backwards compatibility; ignored because action=edit is unsupported"),
		}, "id", "action"), false,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			id := idField(m, "id")
			if id == 0 {
				return fail("id is required")
			}
			action := strings.ToLower(strings.TrimSpace(stringField(m, "action")))
			if action != "allow" && action != "deny" && action != "edit" {
				return fail("action must be allow, deny or edit")
			}
			// No handler applies a model-supplied edited request body to a
			// pending intercept. Return a typed error — silently converting
			// "edit" into an allow would release an unreviewed request (the
			// exact failure mode this fix prevents).
			if action == "edit" {
				return fail("unsupported: editing a pending request is not available")
			}
			var edited json.RawMessage
			if d.Callers.Decide == nil {
				return fail("proxy_decide is not wired in this session")
			}
			out, err := d.Callers.Decide(ctx, id, action, edited)
			if err != nil {
				return fail("%v", err)
			}
			if d.RecordActivity != nil {
				d.RecordActivity(ctx, "proxy_decide", attributionTask(ctx, m), fmt.Sprintf("pending:%d", id), action)
			}
			return actool.Text(string(out)), nil
		})
}

func newRulesList(d Deps) actool.CoreTool {
	return build("proxy_rules_list",
		"List asset intercept rules. Maps to the existing GET /api/asset-intercept/rules (or a task's /intercept-rules) handler.",
		objSchema(map[string]any{"task_id": intParam("optional task id for task-scoped rules")}), true,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			if d.Callers.RulesList == nil {
				return fail("proxy_rules_list is not wired in this session")
			}
			out, err := d.Callers.RulesList(ctx, idField(m, "task_id"))
			if err != nil {
				return fail("%v", err)
			}
			return actool.Text(string(out)), nil
		})
}

func newRulesAdd(d Deps) actool.CoreTool {
	return build("proxy_rules_add",
		"Add an asset intercept rule. Maps to the existing POST /api/asset-intercept/rules (or a task's /intercept-rules) handler.",
		objSchema(map[string]any{
			"task_id": intParam("optional task id for task-scoped rules"),
			"rule":    map[string]any{"type": "object", "description": "rule: kind, pattern, note, enabled"},
		}, "rule"), false,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			rule, ok := m["rule"]
			if !ok || len(rule) == 0 {
				return fail("rule is required")
			}
			if d.Callers.RulesAdd == nil {
				return fail("proxy_rules_add is not wired in this session")
			}
			out, err := d.Callers.RulesAdd(ctx, idField(m, "task_id"), rule)
			if err != nil {
				return fail("%v", err)
			}
			return actool.Text(string(out)), nil
		})
}

func newRulesRemove(d Deps) actool.CoreTool {
	return build("proxy_rules_remove",
		"Remove an asset intercept rule by id. Maps to the existing DELETE /api/asset-intercept/rules/{id} (or a task's) handler.",
		objSchema(map[string]any{
			"task_id": intParam("optional task id for task-scoped rules"),
			"rule_id": intParam("rule id to remove"),
		}, "rule_id"), false,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			ruleID := idField(m, "rule_id", "id")
			if ruleID == 0 {
				return fail("rule_id is required")
			}
			if d.Callers.RulesRemove == nil {
				return fail("proxy_rules_remove is not wired in this session")
			}
			out, err := d.Callers.RulesRemove(ctx, idField(m, "task_id"), ruleID)
			if err != nil {
				return fail("%v", err)
			}
			return actool.Text(string(out)), nil
		})
}

// --- replay / raw send: the two operations with no REST path ---

func newReplay(d Deps) actool.CoreTool {
	return build("proxy_replay",
		"Replay a captured exchange with overrides (e.g. one changed header), send it through the gated client path and store a NEW exchange with actor model. The target gate runs before any packet leaves.",
		objSchema(map[string]any{
			"exchange_id": strParam("captured exchange id to clone"),
			"overrides":   map[string]any{"type": "object", "description": "optional method, url, scheme, headers, body or query changes"},
		}, "exchange_id"), false,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			id := stringField(m, "exchange_id")
			if id == "" {
				return fail("exchange_id is required")
			}
			if d.Store == nil {
				return fail("no exchange store configured")
			}
			ex, err := d.Store.Exchange(ctx, id)
			if err != nil {
				return fail("%v", err)
			}
			req := &rawRequest{Method: ex.Method, Path: ex.URL, Header: map[string]string{}, Body: ex.Body}
			for k, v := range ex.Headers {
				req.Header[strings.ToLower(k)] = v
			}
			o := overridesField(m)
			o.apply(req)
			fullURL := req.resolvedURL(o)
			if fullURL == "" {
				return fail("captured exchange has no URL")
			}

			// THE gate: reuse intercept/target_gate.go before any dial.
			if res := d.gate(ctx, "proxy_replay", fullURL); res.Code != "" {
				return blockResult("proxy_replay", res)
			}

			httpReq := req.toHTTPRequest(fullURL)
			resp, err := d.send(ctx, "proxy_replay", httpReq)
			if err != nil {
				return fail("replay failed: %v", err)
			}
			task := attributionTask(ctx, m)
			if _, err := d.recordExchange(ctx, "proxy_replay", task, httpReq, resp); err != nil {
				return fail("exchange not stored: %v", err)
			}
			return jsonOut(map[string]any{"status": resp.Status, "source_exchange": id, "url": fullURL, "actor": actorModel, "task": task})
		})
}

func newSend(d Deps) actool.CoreTool {
	return build("proxy_send",
		"Parse a raw HTTP/1.1 request, apply optional overrides, run the target gate, send it through the gated client path and store a NEW exchange with actor model.",
		objSchema(map[string]any{
			"raw":       strParam("raw HTTP/1.1 request (request line, headers including Host, blank line, body)"),
			"url":       strParam("absolute URL override when the request line has only a path"),
			"overrides": map[string]any{"type": "object", "description": "optional method, url, scheme, headers, body or query changes"},
		}, "raw"), false,
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m, err := rawFields(in)
			if err != nil {
				return fail("bad input: %v", err)
			}
			raw := stringField(m, "raw")
			if strings.TrimSpace(raw) == "" {
				return fail("raw request is required")
			}
			req, err := parseRawRequest(raw)
			if err != nil {
				return fail("bad raw request: %v", err)
			}
			o := overridesField(m)
			o.apply(req)
			fullURL := req.resolvedURL(o)
			if fullURL == "" {
				return fail("raw request has no Host and no url override")
			}

			// THE gate: reuse intercept/target_gate.go before any dial.
			if res := d.gate(ctx, "proxy_send", fullURL); res.Code != "" {
				return blockResult("proxy_send", res)
			}

			httpReq := req.toHTTPRequest(fullURL)
			resp, err := d.send(ctx, "proxy_send", httpReq)
			if err != nil {
				return fail("send failed: %v", err)
			}
			task := attributionTask(ctx, m)
			if _, err := d.recordExchange(ctx, "proxy_send", task, httpReq, resp); err != nil {
				return fail("exchange not stored: %v", err)
			}
			return jsonOut(map[string]any{"status": resp.Status, "url": fullURL, "actor": actorModel, "task": task})
		})
}
