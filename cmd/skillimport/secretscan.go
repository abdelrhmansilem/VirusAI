package main

import (
	"os"
	"regexp"
	"strings"
)

// secretHit is one scan finding: the pattern class and the file it was found
// in. The matched VALUE is deliberately never stored here — FR-011 / SC-005:
// hits are reported as counts and paths only, so importing a bad skill does
// not leak a secret into a log or the manifest.
type secretHit struct {
	Pattern string // pattern class name, e.g. "aws-access-key-id"
	Path    string // path as it will exist under the skill dir (slash-separated)
	Count   int
}

// secretPatterns are the scan classes (plan §3 step 4): AWS key, private key
// block, JWT, bearer token, generic secret assignment, high-entropy hex, and
// the common vendor token shapes. All match against text files only.
var secretPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"aws-access-key-id", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{"private-key-block", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)},
	{"bearer-token", regexp.MustCompile(`(?i)\bauthorization["']?\s*[:=]\s*["']?bearer\s+[A-Za-z0-9._~+/=-]{16,}`)},
	{"secret-assignment", regexp.MustCompile(`(?i)\b(api[_-]?key|apikey|client[_-]?secret|secret|access[_-]?key|password|passwd|auth[_-]?token|token)["']?\s*[:=]\s*["'][A-Za-z0-9+/_\-.]{16,}["']`)},
	{"high-entropy-hex", regexp.MustCompile(`\b[a-fA-F0-9]{64,}\b`)},
	{"slack-token", regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`)},
	{"google-api-key", regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35}\b`)},
	{"github-token", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`)},
	{"private-ip-aws-endpoint", regexp.MustCompile(`(?i)amazonaws\.com/\S*?AKIA[0-9A-Z]{16}`)},
}

// looksTextual reports whether raw is plausibly a text file (no NUL byte in
// the first 8 KB). Binary assets are skipped by the scan.
func looksTextual(raw []byte) bool {
	n := len(raw)
	if n > 8192 {
		n = 8192
	}
	return strings.IndexByte(string(raw[:n]), 0) < 0
}

// scanBytes runs every pattern over one file's content and returns the hits
// with counts. Only counts and paths survive into the result.
func scanBytes(path string, raw []byte) []secretHit {
	if !looksTextual(raw) {
		return nil
	}
	var out []secretHit
	for _, p := range secretPatterns {
		if n := len(p.re.FindAll(raw, -1)); n > 0 {
			out = append(out, secretHit{Pattern: p.name, Path: path, Count: n})
		}
	}
	return out
}

// scanSkillDir walks the skill directory (including nested scripts/ and
// references) and scans every textual file. Paths in the results are relative
// to the skill directory so the same report makes sense before and after the
// copy.
func scanSkillDir(dir string) ([]secretHit, int, error) {
	var hits []secretHit
	files := 0
	err := walkTree("", dir, func(rel string, abs string) error {
		raw, err := os.ReadFile(abs)
		if err != nil {
			return err
		}
		if !looksTextual(raw) {
			return nil // binary asset: skipped, not counted as scanned text
		}
		files++
		hits = append(hits, scanBytes(rel, raw)...)
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return hits, files, nil
}

// walkTree walks dir depth-first calling fn with slash-separated relative
// paths (rel is "" for a top-level call). Deterministic lexical order so
// reports are stable across runs.
func walkTree(relPrefix, dir string, fn func(rel, abs string) error) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		abs := dir + string(os.PathSeparator) + e.Name()
		rel := e.Name()
		if relPrefix != "" {
			rel = relPrefix + "/" + e.Name()
		}
		if e.Type().IsDir() {
			if err := walkTree(rel, abs, fn); err != nil {
				return err
			}
			continue
		}
		if !e.Type().IsRegular() {
			continue // skip symlinks/devices — never follow them during import
		}
		if err := fn(rel, abs); err != nil {
			return err
		}
	}
	return nil
}

// totalSecretHits sums the per-pattern counts.
func totalSecretHits(hits []secretHit) int {
	n := 0
	for _, h := range hits {
		n += h.Count
	}
	return n
}
