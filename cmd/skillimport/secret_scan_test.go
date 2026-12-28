package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every secret class fires on its own synthetic sample and the report carries
// only counts and paths — never the matched value (FR-011).
func TestSecretPatternsDetectSyntheticSamples(t *testing.T) {
	samples := map[string]string{
		"aws-access-key-id":       "key = AKIAIOSFODNN7EXAMPLE here",
		"private-key-block":       "-----BEGIN RSA PRIVATE KEY-----\nMIIB\n-----END RSA PRIVATE KEY-----",
		"jwt":                     "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U",
		"bearer-token":            `Authorization: Bearer abcdefghijklmnopqrstuvwxyz123456`,
		"secret-assignment":       `api_key = "abcdefghijklmnopqrstuvwxyz012345"`,
		"slack-token":             "xoxb-" + "123456789012-" + "abcdefghijklmnop", // split: public-repo secret scanning flags the whole literal
		"google-api-key":          "AIza" + "SyABCDEFGHIJKLMNOPQRSTUVWXYZ1234567", // split for the same reason
		"github-token":            "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghij",
		"high-entropy-hex":        "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
		"private-ip-aws-endpoint": "https://bucket.s3.amazonaws.com/path/AKIAIOSFODNN7EXAMPLE",
	}
	// The jwt sample must also trigger bearer-token? No: "Bearer eyJ..." has
	// "Bearer" + token → bearer-token fires too. Just require the primary
	// pattern class is present.
	for class, sample := range samples {
		hits := scanBytes("SKILL.md", []byte(sample))
		found := false
		for _, h := range hits {
			if h.Pattern == class {
				found = true
			}
		}
		if !found {
			t.Errorf("pattern %s did not fire on its sample (hits: %+v)", class, hits)
		}
	}
}

// The scanner must not fire on ordinary skill prose: payload documentation,
// the word "token" alone, hashes that are actually CVE/git references, and
// the skill corpus's own teaching text.
func TestSecretPatternsIgnoreProse(t *testing.T) {
	prose := []string{
		"Extract the JWT claims from the Authorization header.",
		"base64url segments beginning with eyJ in headers, cookies, or local storage",
		"set the api key in the config file",           // no literal assignment
		"password: <enter the password interactively>", // placeholder, not a literal
		"Send the request with curl and read the response.",
		"The token in step 3 must be replayed twice.",
		"Use JWT.decode with the public key.",
		"sha256 hash of the file", // not a 64+ hex literal
	}
	for _, p := range prose {
		if hits := scanBytes("SKILL.md", []byte(p)); len(hits) > 0 {
			t.Errorf("prose %q triggered %+v", p, hits)
		}
	}
}

// Binary content is skipped, and walking a skill dir reports paths relative
// to the skill dir (so the same report works before and after the copy).
func TestScanSkillDirPathsAreRelative(t *testing.T) {
	dir := t.TempDir()
	scripts := filepath.Join(dir, "scripts")
	if err := os.MkdirAll(scripts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("AKIAIOSFODNN7EXAMPLE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scripts, "helper.sh"), []byte("token = \"abcdefghijklmnopqrstuvwxyz012345\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := []byte{0, 1, 2, 0, 3, 4}
	if err := os.WriteFile(filepath.Join(dir, "blob.bin"), bin, 0o644); err != nil {
		t.Fatal(err)
	}
	hits, files, err := scanSkillDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if files != 2 { // blob.bin skipped as binary, still not counted as scanned text
		t.Errorf("files=%d, want 2 textual files scanned", files)
	}
	if len(hits) != 2 {
		t.Fatalf("hits=%+v, want 2", hits)
	}
	paths := map[string]bool{}
	for _, h := range hits {
		paths[h.Path] = true
	}
	if !paths["SKILL.md"] || !paths["scripts/helper.sh"] {
		t.Errorf("paths=%v, want relative SKILL.md and scripts/helper.sh", paths)
	}
}

// The counts in a directory scan add up (SC-005's "counts and paths only").
func TestTotalSecretHitsSumsCounts(t *testing.T) {
	hits := []secretHit{
		{Pattern: "jwt", Path: "a.md", Count: 3},
		{Pattern: "jwt", Path: "b.md", Count: 2},
	}
	if totalSecretHits(hits) != 5 {
		t.Errorf("total=%d, want 5", totalSecretHits(hits))
	}
}

// The secret value never appears in a rendered hit line — the exact property
// FR-011 demands from the importer's summary path.
func TestHitStructNeverCarriesValue(t *testing.T) {
	secret := "AKIAIOSFODNN7EXAMPLE"
	raw := []byte("prefix " + secret + " suffix")
	hits := scanBytes("SKILL.md", raw)
	if len(hits) == 0 {
		t.Fatal("no hit")
	}
	blob, err := json.Marshal(hits)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), secret) {
		t.Errorf("serialized hits contain the secret value: %s", blob)
	}
}
