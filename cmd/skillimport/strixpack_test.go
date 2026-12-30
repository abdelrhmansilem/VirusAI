package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// stubLookPath is the requirement check for tests: these tools are "installed".
func stubLookPath(tools ...string) func(string) (string, error) {
	have := map[string]bool{}
	for _, t := range tools {
		have[t] = true
	}
	return func(name string) (string, error) {
		if have[name] {
			return name, nil
		}
		return "", errStubMissing
	}
}

var errStubMissing = errors.New("not installed in this stub")

func skillFile(name, desc, body string) string {
	return "---\nname: " + name + "\ndescription: " + desc + "\n---\n\n" + body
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
		lookPath:     stubLookPath("nuclei"),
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
	opts := strixOptions{source: src, dest: dest, manifestPath: filepath.Join(dest, "library.json"), lookPath: stubLookPath("nmap")}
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
	// T010 says "zero writes", which is a property of the file, not of its bytes:
	// an unconditional rewrite leaves identical content and a touched mtime.
	// Filesystem mtime has one-second resolution on many systems, so two runs in
	// the same second would report an unchanged mtime even if the file had been
	// rewritten. Wait past the granularity or the assertion proves nothing.
	time.Sleep(1100 * time.Millisecond)
	manifestPath := filepath.Join(dest, "library.json")
	m1, err := os.Stat(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runImportStrixPack(opts); err != nil {
		t.Fatal(err)
	}
	m2, err := os.Stat(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !m2.ModTime().Equal(m1.ModTime()) {
		t.Errorf("library.json was rewritten on an identical run (%v -> %v)", m1.ModTime(), m2.ModTime())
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

// verify has to be clean immediately after an import. It reported every pack skill
// as MISSING (it looked for <dest>/<name>, not the manifest dir) and then, once that
// was fixed, every one as MODIFIED (the pack wrote trust "third-party", which is
// outside the FR-001 vocabulary). Both are drift that did not exist.
func TestVerifyIsCleanAfterAPackImport(t *testing.T) {
	src := writeStrixSource(t, map[string]string{
		"vulnerabilities/sql_injection.md": skillFile("sql-injection", "SQL injection testing", "# SQLi\n\nUse nuclei.\n"),
		"tooling/python.md":                skillFile("python", "Python tooling", "# Python\n\nUse python3.\n"),
	})
	dest := t.TempDir()
	manifestPath := filepath.Join(dest, "library.json")
	if _, err := runImportStrixPack(strixOptions{
		source:       src,
		dest:         dest,
		manifestPath: manifestPath,
		sourceRef:    "a1ccf77",
		lookPath:     stubLookPath("nuclei", "python3"),
	}); err != nil {
		t.Fatal(err)
	}

	manifest, err := loadManifest(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range manifest.Skills {
		switch e.Trust {
		case "first-party", "reviewed", "unreviewed":
		default:
			t.Errorf("%s: trust %q is outside the FR-001 vocabulary", e.Name, e.Trust)
		}
		if e.Dir == "" {
			t.Errorf("%s: manifest has no dir, so verify cannot find it", e.Name)
		}
	}

	if err := runVerify(manifestPath, dest); err != nil {
		t.Fatalf("verify is not clean straight after an import: %v", err)
	}
}

// The pack says "ripgrep is preinstalled" in its white-box skills; the image ships
// it as `rg`. Without the alias those skills degrade for a tool that is present,
// which is the quiet kind of wrong: the skill simply disappears from the pack.
func TestBinaryAliasResolvesRipgrep(t *testing.T) {
	resolve := strixBinaryResolver(strixOptions{binariesFile: filepath.Join("..", "..", defaultBinariesFile)})
	if got, err := resolve("ripgrep"); err != nil || got != "rg" {
		t.Fatalf("ripgrep should resolve to rg, got %q err=%v", got, err)
	}
	if got, err := resolve("rg"); err != nil || got != "rg" {
		t.Fatalf("rg should resolve to itself, got %q err=%v", got, err)
	}
	if _, err := resolve("opengrep"); err == nil {
		t.Fatal("opengrep is not installed, so it must not resolve")
	}
}

// The reason a skill is degraded has to be readable in one line. One entry per
// agent-browser subcommand turned a single gap into 25 rows, which reads as noise
// and hides how big the gap actually is.
func TestUnmappedToolReasonsAreOneEntryPerTool(t *testing.T) {
	body := "# Browser\n\n" +
		"Run agent-browser open https://x, then agent-browser auth, agent-browser check, " +
		"agent-browser cli, agent-browser core and agent-browser vitals.\n"
	src := writeStrixSource(t, map[string]string{
		"tooling/agent_browser.md": skillFile("agent-browser", "Browser automation", body),
	})
	dest := t.TempDir()
	res, err := runImportStrixPack(strixOptions{
		source:       src,
		dest:         dest,
		manifestPath: filepath.Join(dest, "library.json"),
		sourceRef:    "a1ccf77",
		lookPath:     stubLookPath(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Reasons) != 1 {
		t.Fatalf("reasons = %v, want exactly one line", res.Reasons)
	}
	want := "skipped tooling-agent_browser: degraded: tool agent-browser: 5 subcommands not mapped (auth, check, cli, core, vitals)"
	if res.Reasons[0] != want {
		t.Fatalf("reason = %q, want %q", res.Reasons[0], want)
	}
}
