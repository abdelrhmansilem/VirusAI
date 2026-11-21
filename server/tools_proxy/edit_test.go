package tools_proxy

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

func decideTool(t *testing.T, d Deps) actool.CoreTool {
	t.Helper()
	for _, c := range Tools(d) {
		if c.Name() == "proxy_decide" {
			return c
		}
	}
	t.Fatal("proxy_decide not found")
	return nil
}

// TestProxyDecideEditReturnsTypedError proves action=edit is refused before any
// handler runs. It must never be silently converted into an "allow": that would
// release a pending request the model merely asked to edit.
func TestProxyDecideEditReturnsTypedError(t *testing.T) {
	called := false
	d := Deps{
		Callers: Callers{
			Decide: func(_ context.Context, _ int64, action string, _ json.RawMessage) (json.RawMessage, error) {
				called = true
				t.Fatalf("Decide called with action=%q; edit must be refused before the handler", action)
				return nil, nil
			},
		},
	}

	res, err := decideTool(t, d).Call(context.Background(),
		json.RawMessage(`{"id":7,"action":"edit","edited_request":"GET / HTTP/1.1\r\nHost: x\r\n\r\n"}`), nil)
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected a typed tool error, got result %+v", res)
	}
	if out := res.Flatten(); !strings.Contains(out, "unsupported: editing a pending request is not available") {
		t.Fatalf("error %q does not carry the typed unsupported message", out)
	}
	if called {
		t.Fatal("Decide handler was invoked for action=edit")
	}
}

// TestProxyDecideAllowStillForwards guards the normal path: allow keeps working
// and reaches the injected caller unchanged.
func TestProxyDecideAllowStillForwards(t *testing.T) {
	var gotAction string
	d := Deps{
		Callers: Callers{
			Decide: func(_ context.Context, id int64, action string, _ json.RawMessage) (json.RawMessage, error) {
				if id != 7 {
					t.Errorf("id = %d, want 7", id)
				}
				gotAction = action
				return json.RawMessage(`{"ok":true}`), nil
			},
		},
	}

	res, err := decideTool(t, d).Call(context.Background(), json.RawMessage(`{"id":7,"action":"allow"}`), nil)
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if res.IsError {
		t.Fatalf("allow returned an error result: %s", res.Flatten())
	}
	if gotAction != "allow" {
		t.Fatalf("Decide action = %q, want allow", gotAction)
	}
}
