package tools_fs

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

// TestAllHandlersUseInjectedResolver proves none of the six fs_* handlers touches
// a raw path: a resolver that always refuses is the only way any of them can get
// a path, so each must return the single canonical escape body and call it once.
func TestAllHandlersUseInjectedResolver(t *testing.T) {
	calls := 0
	deps := Deps{Resolve: func(_, _ string) (string, error) {
		calls++
		return "", errors.New(EscapeMessage)
	}}
	tools := Tools(deps)
	cases := []struct{ name, in string }{
		{"fs_list", `{"path":"notes"}`},
		{"fs_read", `{"path":"notes/scope.md"}`},
		{"fs_grep", `{"path":".","pattern":"needle"}`},
		{"fs_glob", `{"path":".","pattern":"*.md"}`},
		{"fs_write", `{"path":"notes/new.md","content":"x"}`},
		{"fs_edit", `{"path":"notes/scope.md","old_string":"a","new_string":"b"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var target actool.CoreTool
			for _, tool := range tools {
				if tool.Name() == tc.name {
					target = tool
					break
				}
			}
			if target == nil {
				t.Fatalf("%s not registered", tc.name)
			}
			calls = 0
			res, err := target.Call(context.Background(), json.RawMessage(tc.in), nil)
			if err != nil {
				t.Fatalf("unexpected Go error: %v", err)
			}
			if !res.IsError || !strings.Contains(res.Flatten(), EscapeMessage) {
				t.Fatalf("res.IsError=%v body=%q", res.IsError, res.Flatten())
			}
			if calls != 1 {
				t.Fatalf("resolver called %d times, want exactly 1", calls)
			}
		})
	}
}
