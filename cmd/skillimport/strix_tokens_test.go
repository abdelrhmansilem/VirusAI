package main

import (
	"strings"
	"testing"
)

// TestToolRewrite is the conversion contract: no sandbox token survives, the
// mapped ones become VirusAI tool names, a subcommand with no equivalent is
// reported (so the skill degrades) rather than silently dropped, and the Python
// httpx library is not turned into the ProjectDiscovery CLI.
func TestToolRewrite(t *testing.T) {
	body := "Use `agent-browser open https://x` then agent-browser snapshot.\n" +
		"Run agent-browser eval '1+1' for a value.\n" +
		"Drive Caido with caido_api.list_requests(), then view_request.\n" +
		"Shell out: exec_command('id').\n" +
		"Then python script.py and httpx.Client() stays a library.\n"

	out, binaries, unmapped := convertStrixBody([]byte(body))

	for _, banned := range []string{"agent-browser open", "caido_api", "Caido", "exec_command"} {
		if strings.Contains(out, banned) {
			t.Errorf("converted body still contains %q:\n%s", banned, out)
		}
	}
	if !strings.Contains(out, "browser_navigate") || !strings.Contains(out, "browser_dom") {
		t.Errorf("agent-browser was not mapped to the browser tools:\n%s", out)
	}
	if !strings.Contains(out, "proxy_inspect") {
		t.Errorf("caido_api helpers were not mapped to the proxy tools:\n%s", out)
	}
	if !strings.Contains(out, "python3 script.py") {
		t.Errorf("bare python was not rewritten to python3:\n%s", out)
	}
	if !strings.Contains(out, "httpx.Client()") {
		t.Errorf("the Python httpx library must be left alone:\n%s", out)
	}
	if len(unmapped) != 1 || unmapped[0] != "eval" {
		t.Errorf("unmapped = %v, want [eval]", unmapped)
	}
	if len(binaries) != 0 {
		t.Errorf("binaries = %v, want none (httpx here is the library)", binaries)
	}
}

// TestBinaryScanFindsNamedTools is the requirement half: the binaries a body
// names are what the PATH (or committed-list) check is run against.
func TestBinaryScanFindsNamedTools(t *testing.T) {
	got := strixBinariesIn("run nmap -sV then nuclei -u https://x\npip install httpx\n")
	want := []string{"nmap", "nuclei"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("binaries = %v, want %v", got, want)
	}
}
