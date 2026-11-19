package agent

import (
	"testing"

	"github.com/abdelrhmansilem/virusai/intercept"
)

// The domain tools read and write the platform's own records (the exploration
// graph, assets, findings, goals). The target gate must find no target in
// their input: an intent or a finding that mentions a URL is not a connection.
// The gate scans every tool it does not know, so a domain tool added here has
// to be added to the gate's list of tools without a target.
func TestDomainToolsDeclareNoTarget(t *testing.T) {
	seeds := BuiltinToolSeeds()
	if len(seeds) < 20 {
		t.Fatalf("only %d domain tools found", len(seeds))
	}
	input := []byte(`{"summary":"probe https://app.example.com/login","items":[{"url":"https://app.example.com:8443/","ip":"203.0.113.7"}],` +
		`"poc":"curl -sk https://app.example.com/ -x http://127.0.0.1:8080","scope":"203.0.113.0/24"}`)
	if targets := intercept.ExtractTargets("a_tool_the_gate_does_not_know", input); len(targets) == 0 {
		t.Fatal("control: the input names targets, and an unknown tool is scanned")
	}
	// Phase 014 tools that declare a target in their input by design. They are
	// deliberately NOT in the gate's noTargetTools set: proxy_send/proxy_replay
	// dial a raw HTTP request, browser_navigate opens the URL it is given, and
	// term_run's command string can carry a URL (like Bash). Their own handlers
	// call CheckTargets. Requiring a target here proves the gate stays armed.
	scanned := map[string]bool{
		"proxy_send":       true, // raw request names a host/URL
		"proxy_replay":     true, // replayed exchange carries a URL/Host
		"browser_navigate": true, // navigates to the URL in its input
		"term_run":         true, // command string can contain a URL (like Bash)
	}
	for _, seed := range seeds {
		targets := intercept.ExtractTargets(seed.Key, input)
		if scanned[seed.Key] {
			if len(targets) == 0 {
				t.Errorf("%s: the gate no longer reads a target — it has been disarmed", seed.Key)
			}
			delete(scanned, seed.Key)
		} else if len(targets) != 0 {
			t.Errorf("%s: the gate reads targets %+v from a domain tool", seed.Key, targets)
		}
	}
	if len(scanned) != 0 {
		t.Errorf("target-declaring seeds no longer in the catalog: %v", scanned)
	}
}

// The phase-014 classification, focused: a path/selector argument is never a
// connection, while the four target-declaring tools must keep the gate armed.
func TestTargetGate014Classification(t *testing.T) {
	// (a) fs_read's "path" is a file path, not a connection — even when the
	// string looks like a URL. It is in noTargetTools, so the gate ignores it.
	fsInput := []byte(`{"path":"https://app.example.com/"}`)
	if targets := intercept.ExtractTargets("fs_read", fsInput); len(targets) != 0 {
		t.Errorf("fs_read: a URL-looking path yielded targets %+v; a path is not a connection", targets)
	}

	// (b) proxy_send and browser_navigate really dial the target named in their
	// input; the gate must still extract it.
	urlInput := []byte(`{"url":"https://app.example.com/admin"}`)
	for _, tool := range []string{"proxy_send", "browser_navigate"} {
		if targets := intercept.ExtractTargets(tool, urlInput); len(targets) == 0 {
			t.Errorf("%s: the gate is disarmed — no target read from %s", tool, urlInput)
		}
	}

	// (c) term_run's command string can contain a URL (like Bash); it must stay
	// gated.
	cmdInput := []byte(`{"command":"curl -sk https://app.example.com/login"}`)
	if targets := intercept.ExtractTargets("term_run", cmdInput); len(targets) == 0 {
		t.Errorf("term_run: the gate is disarmed — no target read from %s", cmdInput)
	}
}
