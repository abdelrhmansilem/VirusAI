package strix

// 021 T019: what the engine's exit code means, and what an error carries.
//
// 0 clean, 1 error with the stderr tail, 2 findings. The fake engine below exits
// with the code under test, so the mapping is checked against a real child rather
// than against a table.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exitedEngine starts a scan whose engine exits at once with code, after writing
// to stderr, and returns the scan_status payload.
func exitedEngine(t *testing.T, code int, stderrText string) map[string]any {
	t.Helper()
	root := t.TempDir()
	binDir := t.TempDir()
	script := "#!/bin/sh\n" +
		"echo \"to stdout\"\n" +
		"echo \"" + stderrText + "\" >&2\n" +
		"exit " + itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "strix"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	allow := writeAllowlist(t, "lab.example.test")
	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	if text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	}); isErr {
		t.Fatalf("scan_start refused: %s", text)
	}
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	return got
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}

func TestBridgeExitCodeMapping(t *testing.T) {
	cases := []struct {
		code     int
		outcome  string
		wantTail bool
	}{
		{0, "clean", false},
		{1, "error", true},
		{2, "findings", false},
		{7, "unknown(7)", false},
	}
	for _, c := range cases {
		t.Run(c.outcome, func(t *testing.T) {
			got := exitedEngine(t, c.code, "engine said no")
			if got["outcome"] != c.outcome {
				t.Fatalf("outcome = %v, want %q (payload %v)", got["outcome"], c.outcome, got)
			}
			if code, ok := got["exit_code"].(float64); !ok || int(code) != c.code {
				t.Fatalf("exit_code = %v, want %d", got["exit_code"], c.code)
			}
			tail, hasTail := got["stderr_tail"]
			if hasTail != c.wantTail {
				t.Fatalf("stderr_tail present = %v, want %v (payload %v)", hasTail, c.wantTail, got)
			}
			if c.wantTail {
				joined := ""
				for _, line := range tail.([]any) {
					joined += line.(string)
				}
				if !strings.Contains(joined, "engine said no") {
					t.Fatalf("the tail does not carry the engine's stderr: %v", tail)
				}
				if strings.Contains(joined, "to stdout") {
					t.Fatalf("the tail mixes stdout into the error: %v", tail)
				}
			}
		})
	}
}

// An error's tail is bounded: a chatty engine must not turn a status call into a
// copy of its log.
func TestBridgeErrorTailIsBounded(t *testing.T) {
	root := t.TempDir()
	binDir := t.TempDir()
	script := "#!/bin/sh\n" +
		"i=0\n" +
		"while [ $i -lt 200 ]; do echo \"line $i\" >&2; i=$((i+1)); done\n" +
		"exit 1\n"
	if err := os.WriteFile(filepath.Join(binDir, "strix"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	allow := writeAllowlist(t, "lab.example.test")
	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	if text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	}); isErr {
		t.Fatalf("scan_start refused: %s", text)
	}
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	var got struct {
		Outcome    string   `json:"outcome"`
		StderrTail []string `json:"stderr_tail"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if got.Outcome != "error" {
		t.Fatalf("outcome = %q, want error", got.Outcome)
	}
	if len(got.StderrTail) == 0 || len(got.StderrTail) > 20 {
		t.Fatalf("%d tail lines, want 1..20", len(got.StderrTail))
	}
	if !strings.Contains(got.StderrTail[len(got.StderrTail)-1], "line 199") {
		t.Fatalf("the tail does not end at the last line: %v", got.StderrTail[len(got.StderrTail)-1])
	}
}
