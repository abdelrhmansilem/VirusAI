package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeStrixSource builds a throwaway Strix-shaped source tree: flat
// <category>/<name>.md files, which is what a1ccf77 actually has.
func writeStrixSource(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func skillFile(name, desc, body string) string {
	return "---\nname: " + name + "\ndescription: " + desc + "\n---\n\n" + body
}

// TestToolRewrite covers the conversion rules: no sandbox token survives, the
// mapped ones become VirusAI tools, and a subcommand with no equivalent is
// reported rather than silently dropped.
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

// TestFrontmatterConversion asserts the manifest row 005B FR-002 requires and
// the namespaced directory shape.
func TestFrontmatterConversion(t *testing.T) {
	src := writeStrixSource(t, map[string]string{
		"vulnerabilities/sql_injection.md": skillFile("sql-injection", "SQL injection testing", "# SQLi\n\nUse nuclei.\n"),
	})
	dest := t.TempDir()
	res, err := runImportStrixPack(strixOptions{
		source:       src,
		dest:         dest,
		manifestPath: filepath.Join(dest, "library.json"),
		sourceRef:    "a1ccf77",
		binaries:     []string{"nuclei"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Imported) != 1 {
		t.Fatalf("imported = %v, want one", res.Imported)
	}
	manifest, err := loadManifest(filepath.Join(dest, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Skills) != 1 {
		t.Fatalf("manifest rows = %d, want 1", len(manifest.Skills))
	}
	e := manifest.Skills[0]
	if e.Name != "vulnerabilities-sql_injection" {
		t.Errorf("name = %q, want namespaced id", e.Name)
	}
	if e.Pack != "strix" || e.Source != "usestrix/strix" || e.SourceRef != "a1ccf77" || e.License != "Apache-2.0" {
		t.Errorf("provenance wrong: %+v", e)
	}
	if len(e.SHA256) != 64 {
		t.Errorf("sha256 = %q", e.SHA256)
	}
	if e.Status != "ok" {
		t.Errorf("status = %q, want ok", e.Status)
	}
	md, err := os.ReadFile(filepath.Join(dest, "strix", "vulnerabilities", "sql_injection", "SKILL.md"))
	if err != nil {
		t.Fatalf("namespaced SKILL.md missing: %v", err)
	}
	if !strings.Contains(string(md), "name: vulnerabilities-sql_injection") {
		t.Errorf("SKILL.md frontmatter not converted:\n%s", md)
	}
}

// TestImportIdempotent is T010's assertion: the second run writes nothing.
func TestImportIdempotent(t *testing.T) {
	src := writeStrixSource(t, map[string]string{
		"tooling/nmap.md": skillFile("nmap", "Port scanning", "# nmap\n\nnmap -sV target\n"),
	})
	dest := t.TempDir()
	opts := strixOptions{source: src, dest: dest, manifestPath: filepath.Join(dest, "library.json"), binaries: []string{"nmap"}}
	if _, err := runImportStrixPack(opts); err != nil {
		t.Fatal(err)
	}
	skillMD := filepath.Join(dest, "strix", "tooling", "nmap", "SKILL.md")
	first, err := os.Stat(skillMD)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dest, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runImportStrixPack(opts); err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(skillMD)
	if err != nil {
		t.Fatal(err)
	}
	if !second.ModTime().Equal(first.ModTime()) {
		t.Errorf("SKILL.md was rewritten on the second run (%v -> %v)", first.ModTime(), second.ModTime())
	}
	after, err := os.ReadFile(filepath.Join(dest, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("manifest changed on the second run")
	}
}

// TestSecretScan asserts the count is reported and the value is not stored in
// the manifest (FR-008).
func TestSecretScan(t *testing.T) {
	const secret = "AKIAIOSFODNN7EXAMPLE"
	src := writeStrixSource(t, map[string]string{
		"custom/leaky.md": skillFile("leaky", "A skill with a key", "# Leaky\n\nkey: "+secret+"\n"),
	})
	dest := t.TempDir()
	if _, err := runImportStrixPack(strixOptions{source: src, dest: dest, manifestPath: filepath.Join(dest, "library.json")}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dest, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Errorf("the secret value reached the manifest")
	}
	if !strings.Contains(string(raw), "secret-pattern hits: 1") {
		t.Errorf("the hit count is missing from the manifest notes:\n%s", raw)
	}
}

// TestSizeCap asserts a file over the 64 KB cap is refused with a named reason.
func TestSizeCap(t *testing.T) {
	big := strings.Repeat("A", maxSkillFileBytes+1)
	src := writeStrixSource(t, map[string]string{
		"custom/huge.md": skillFile("huge", "Too big", big),
	})
	_, err := runImportStrixPack(strixOptions{source: src, dest: t.TempDir(), manifestPath: filepath.Join(t.TempDir(), "library.json")})
	if err == nil || !strings.Contains(err.Error(), "exceeds the") {
		t.Fatalf("err = %v, want a named size refusal", err)
	}
}
