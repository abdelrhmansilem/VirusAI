package main

// Token conversion (specs/005B T003/T007): the sandbox-only names a Strix skill
// uses, and what they become in a VirusAI skill.
//
// The rules are the ones docs/strix-skill-conversion.md states in prose, kept in
// step with it. The shape that matters: a token with a VirusAI equivalent is
// rewritten to the real tool name; a token with no equivalent is REPORTED so the
// skill can be marked degraded (005A FR-005), never silently dropped and never
// left as a command that answers "command not found".
//
// Code fences are rewritten like prose: a command inside a fence is exactly what
// an agent will run.

import (
	"regexp"
	"sort"
	"strings"
)

// agentBrowserMap maps an agent-browser subcommand to the VirusAI browser tool
// that does the same thing. An empty value means there is no equivalent here.
var agentBrowserMap = map[string]string{
	"open":       "browser_navigate",
	"get":        "browser_text",
	"snapshot":   "browser_dom",
	"click":      "browser_click",
	"fill":       "browser_type",
	"type":       "browser_type",
	"press":      "browser_key",
	"keyboard":   "browser_key",
	"scroll":     "browser_scroll",
	"wait":       "browser_wait",
	"tab":        "browser_tabs",
	"screenshot": "browser_screenshot",
	"network":    "browser_network",
	"console":    "browser_console",
	"find":       "browser_dom",
	"select":     "browser_click",
	"eval":       "",
	"dialog":     "",
	"record":     "",
	"doctor":     "",
	"react":      "",
}

// strixBinaries are the sandbox binaries a skill may name. The importer records
// which ones it actually saw so FR-005 can degrade the skill when PATH lacks
// one. Whether a binary is present is decided at import time, never from a list
// in a document.
var strixBinaries = []string{
	"nmap", "sqlmap", "nuclei", "ffuf", "katana", "subfinder", "naabu",
	"opengrep", "trivy", "hurl", "interactsh-client", "ripgrep",
	"trufflehog", "gitleaks",
	// Not installed, and each has a rule in docs/strix-skill-conversion.md saying so:
	// a token that is named by the pack and has no rule is a skill that reaches an
	// agent with a command this image cannot run. tool_rules_test.go enforces that.
	"aws", "terraform", "kubectl", "gcloud", "az", "docker",
	"jwt_tool", "smbclient", "impacket", "hashcat", "enum4linux", "dirsearch", "arjun",
	"nxc", "certipy", "pipx", "uv",
	// Installed through apt rather than a release, but named by the pack all the same.
	"ps", "nslookup", "xargs",
}

// strixContextTokens are decided by context, not by PATH: `httpx` is either the
// installed CLI or the Python library, and `python` becomes `python3`. They have
// rules in docs/strix-skill-conversion.md but are not part of the degraded-on-
// missing-binary list, because their meaning depends on the line they appear in.
var strixContextTokens = []string{"httpx", "python"}

var (
	reAgentBrowser = regexp.MustCompile(`agent-browser\s+([a-z][a-z-]*)`)
	reCaidoAPI     = regexp.MustCompile(`\bcaido_api\b`)
	reCaidoName    = regexp.MustCompile(`\bCaido\b`)
	reExecCommand  = regexp.MustCompile("`?exec_command`?")
	rePythonCmd    = regexp.MustCompile(`(^|[\s;&|(])python(\s)`)
	reHTTPXLib     = regexp.MustCompile(`(import httpx|httpx\.(Client|AsyncClient|get|post|HTTPError))`)
	reHTTPXCLI     = regexp.MustCompile(`(^|[\s;&|(])httpx(\s+-|$)`)
	reCaidoHelpers = []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`\blist_requests\b`), "proxy_inspect"},
		{regexp.MustCompile(`\bview_request\b`), "proxy_inspect"},
		{regexp.MustCompile(`\blist_sitemap\b`), "proxy_inspect"},
		{regexp.MustCompile(`\bscope_rules\b`), "proxy_rules_add / proxy_rules_list"},
	}
)

// convertStrixBody rewrites the sandbox-only tokens in one body. It returns the
// converted text, the binaries the text still names (for the PATH check) and
// the agent-browser subcommands with no VirusAI equivalent (which degrade the
// skill rather than being silently dropped).
//
// Code fences are rewritten like prose: the spec's edge case is explicit, and a
// command inside a fence is exactly what an agent will run.
func convertStrixBody(body []byte) (string, []string, []string) {
	text := string(body)
	var unmapped []string

	// agent-browser subcommands first: the mapping is per subcommand, and a
	// later blanket replace would erase the information.
	text = reAgentBrowser.ReplaceAllStringFunc(text, func(m string) string {
		sub := reAgentBrowser.FindStringSubmatch(m)[1]
		if tool, ok := agentBrowserMap[sub]; ok {
			if tool == "" {
				unmapped = append(unmapped, sub)
				return "agent-browser " + sub
			}
			return tool
		}
		unmapped = append(unmapped, sub)
		return "agent-browser " + sub
	})

	// httpx means two different things. The Python library stays as it is; the
	// CLI is the installed binary. Mapping both to the CLI would turn a Python
	// snippet into a shell command.
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if reHTTPXLib.MatchString(line) {
			continue
		}
		if reHTTPXCLI.MatchString(line) {
			lines[i] = line // the CLI name is already correct
		}
	}
	text = strings.Join(lines, "\n")

	text = reCaidoAPI.ReplaceAllString(text, "the intercept proxy tools")
	for _, h := range reCaidoHelpers {
		text = h.re.ReplaceAllString(text, h.repl)
	}
	text = reCaidoName.ReplaceAllString(text, "the intercept proxy")
	text = reExecCommand.ReplaceAllString(text, "bash")
	text = rePythonCmd.ReplaceAllString(text, "${1}python3${2}")

	seen := map[string]bool{}
	var binaries []string
	for _, b := range strixBinaries {
		if seen[b] {
			continue
		}
		re := regexp.MustCompile(`(^|[\s;&|(/` + "`" + `])` + regexp.QuoteMeta(b) + `($|[\s;&|)` + "`" + `])`)
		if re.MatchString(text) {
			seen[b] = true
			binaries = append(binaries, b)
		}
	}
	sort.Strings(binaries)
	sort.Strings(unmapped)
	return text, binaries, dedupe(unmapped)
}

// strixBinariesIn returns the binaries a body names, sorted and deduplicated.
func strixBinariesIn(body string) []string {
	var out []string
	for _, b := range strixBinaries {
		re := regexp.MustCompile("(^|[\\s;&|(/`])" + regexp.QuoteMeta(b) + "($|[\\s;&|)`])")
		if re.MatchString(body) {
			out = append(out, b)
		}
	}
	sort.Strings(out)
	return out
}
