package report

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteArtifactsLandsEveryFile(t *testing.T) {
	dir := t.TempDir()
	written, err := WriteArtifacts(dir, []Artifact{
		{Path: "penetration_test_report.md", Body: []byte("# report\n")},
		{Path: "vulnerabilities/7.md", Body: []byte("# finding 7\n")},
		{Path: "vulnerabilities.json", Body: []byte("[]")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 3 {
		t.Fatalf("wrote %d artifacts, want 3", len(written))
	}
	for _, w := range written {
		body, err := os.ReadFile(filepath.Join(dir, w.Path))
		if err != nil {
			t.Fatalf("%s: %v", w.Path, err)
		}
		sum := sha256.Sum256(body)
		if int64(len(body)) != w.Bytes || hex.EncodeToString(sum[:]) != w.SHA256 {
			t.Fatalf("%s: manifest (%d, %s) does not match the file", w.Path, w.Bytes, w.SHA256)
		}
	}
	// The set is ordered so a checksum list is stable.
	for i := 1; i < len(written); i++ {
		if written[i-1].Path > written[i].Path {
			t.Fatalf("manifest is not sorted: %+v", written)
		}
	}
	// No staging files survive a successful write.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".export-") {
			t.Fatalf("staging file left behind: %s", e.Name())
		}
	}
}

// Redaction happens on the way out, so a caller cannot forget it.
func TestWriteArtifactsRedactsSecrets(t *testing.T) {
	dir := t.TempDir()
	body := "provider key sk-abcdefghijklmnopqrstuvwxyz012345 and token ghp_0123456789abcdefghijABCDEF\n"
	if _, err := WriteArtifacts(dir, []Artifact{{Path: "run.json", Body: []byte(body)}}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "sk-abcdefghijklmnopqrstuvwxyz012345") || strings.Contains(string(got), "ghp_0123456789abcdefghijABCDEF") {
		t.Fatalf("a secret reached the artifact: %s", got)
	}
	if !strings.Contains(string(got), "[REDACTED:") {
		t.Fatalf("nothing was redacted: %s", got)
	}
}

func TestWriteArtifactsRefusesEscapes(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"../outside.md", "/etc/passwd", "C:\\Windows\\x", "", "."} {
		if _, err := WriteArtifacts(dir, []Artifact{{Path: path, Body: []byte("x")}}); err == nil {
			t.Fatalf("%q was accepted as an artifact path", path)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "outside.md")); err == nil {
		t.Fatal("an artifact escaped the export directory")
	}
}

func TestWriteArtifactsRefusesDuplicates(t *testing.T) {
	if _, err := WriteArtifacts(t.TempDir(), []Artifact{
		{Path: "findings.sarif", Body: []byte("a")},
		{Path: "./findings.sarif", Body: []byte("b")},
	}); err == nil {
		t.Fatal("the same artifact path was written twice")
	}
}

// A failure leaves no partial file and no staging debris.
func TestWriteArtifactsLeavesNothingOnFailure(t *testing.T) {
	dir := t.TempDir()
	// A directory where a file must go makes the publish step fail.
	if err := os.MkdirAll(filepath.Join(dir, "coverage.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := WriteArtifacts(dir, []Artifact{
		{Path: "run.json", Body: []byte("{}")},
		{Path: "coverage.json", Body: []byte("{}")},
	})
	if err == nil {
		t.Fatal("writing over a directory succeeded")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".export-") {
			t.Fatalf("staging file left behind after a failure: %s", e.Name())
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, "run.json")); statErr != nil {
		t.Fatal("the artifact written before the failure disappeared")
	}
}

func TestRedactCoversKnownShapes(t *testing.T) {
	cases := []struct{ name, in, mustNotContain string }{
		{"openai", "key=sk-abcdefghijklmnopqrstuvwxyz0123", "sk-abcdefghijklmnopqrstuvwxyz0123"},
		{"anthropic", "key=sk-ant-abcdefghijklmnopqrstuvwxyz", "sk-ant-abcdefghijklmnopqrstuvwxyz"},
		{"github", "token ghp_0123456789abcdefghijABCDEF", "ghp_0123456789abcdefghijABCDEF"},
		{"github pat", "token github_pat_11ABCDEFG0123456789X", "github_pat_11ABCDEFG0123456789X"},
		{"aws", "AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
		{"slack", "xoxb-1234567890-abcdefghij", "xoxb-1234567890-abcdefghij"},
		{"google", "AIzaSyA1234567890abcdefghijklmnopqrstuv", "AIzaSyA1234567890abcdefghijklmnopqrstuv"},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U", "eyJhbGciOiJIUzI1NiJ9"},
		{"bearer", "Authorization: Bearer abcdefghijklmnopqrstuvwxyz", "abcdefghijklmnopqrstuvwxyz"},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----\nMIIEow\n-----END RSA PRIVATE KEY-----", "MIIEow"},
		{"pair", `api_key = "0123456789abcdef0123"`, "0123456789abcdef0123"},
	}
	for _, tc := range cases {
		got := RedactString(tc.in)
		if strings.Contains(got, tc.mustNotContain) {
			t.Fatalf("%s: secret survived redaction: %s", tc.name, got)
		}
		if !strings.Contains(got, "[REDACTED:") {
			t.Fatalf("%s: nothing was redacted: %s", tc.name, got)
		}
	}
}

// Ordinary text has to survive: a report that mangles its own prose is useless.
func TestRedactLeavesOrdinaryTextAlone(t *testing.T) {
	in := "The id parameter reaches the query string. 3 of 20 payloads returned rows; 17 were rejected. CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N is 7.5."
	if got := RedactString(in); got != in {
		t.Fatalf("ordinary text was changed:\n%s\n%s", in, got)
	}
}
