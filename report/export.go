package report

// 020b T019 / FR-019, FR-020: writing the export set.
//
// A run's artifacts are the only thing a reader keeps. Two properties matter
// more than the formats themselves: a half-written file must never be visible
// (a truncated report reads as a complete one), and a secret that reached the
// engine's config must never reach a file that gets shared. Both are enforced
// here rather than by every caller, so a new artifact cannot be added without
// them.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Artifact is one file of the export set, before it is written.
type Artifact struct {
	// Path is relative to the run directory, using forward slashes. It may
	// contain subdirectories (vulnerabilities/<id>.md).
	Path string
	// Body is the file's content. It is redacted before it is written.
	Body []byte
}

// WrittenArtifact is what actually landed: the path, its size and its hash, so
// a caller can publish a checksum list without re-reading the files.
type WrittenArtifact struct {
	Path   string
	Bytes  int64
	SHA256 string
}

// WriteArtifacts writes every artifact into dir.
//
// Each file is staged in the destination directory, synced, verified by reading
// it back against its own hash and length, and only then renamed into place, so
// a reader sees either the previous file or the complete new one. Redaction is
// applied here, on the way out, because a caller that forgets it is a leak.
//
// The writes are atomic per file, not as a set: if the fourth artifact fails,
// the first three are already in place. That is deliberate - a partial set with
// known contents beats a directory that appears empty after a failure - and the
// returned slice plus the error tell the caller exactly what landed.
func WriteArtifacts(dir string, artifacts []Artifact) ([]WrittenArtifact, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("export directory is required")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve export directory: %w", err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create export directory: %w", err)
	}
	seen := map[string]bool{}
	for _, a := range artifacts {
		rel, err := cleanArtifactPath(a.Path)
		if err != nil {
			return nil, err
		}
		if seen[rel] {
			return nil, fmt.Errorf("artifact %q is listed twice; each file of the set is written once", a.Path)
		}
		seen[rel] = true
	}

	written := make([]WrittenArtifact, 0, len(artifacts))
	for _, a := range artifacts {
		rel, _ := cleanArtifactPath(a.Path)
		w, err := writeArtifact(root, rel, Redact(a.Body))
		if err != nil {
			return written, err
		}
		written = append(written, w)
	}
	sort.Slice(written, func(i, j int) bool { return written[i].Path < written[j].Path })
	return written, nil
}

// cleanArtifactPath refuses anything that could write outside the export
// directory: an absolute path, a parent reference, or an empty name.
func cleanArtifactPath(p string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if trimmed == "" {
		return "", errors.New("an artifact has no path")
	}
	if strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, ":") {
		return "", fmt.Errorf("artifact path %q is absolute; export paths are relative to the run directory", p)
	}
	clean := filepath.Clean(trimmed)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("artifact path %q escapes the export directory", p)
	}
	return clean, nil
}

// writeArtifact stages, verifies and renames one file.
func writeArtifact(root, rel string, body []byte) (WrittenArtifact, error) {
	dest := filepath.Join(root, rel)
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return WrittenArtifact{}, fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".export-*")
	if err != nil {
		return WrittenArtifact{}, fmt.Errorf("stage %s: %w", rel, err)
	}
	tmpName := tmp.Name()
	cleanup := func() { tmp.Close(); os.Remove(tmpName) }
	if _, err := tmp.Write(body); err != nil {
		cleanup()
		return WrittenArtifact{}, fmt.Errorf("write %s: %w", rel, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return WrittenArtifact{}, fmt.Errorf("sync %s: %w", rel, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return WrittenArtifact{}, fmt.Errorf("close %s: %w", rel, err)
	}
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])
	// Read it back before it becomes visible: a write that reported success and
	// produced a short file is exactly the failure this catches.
	readBack, err := os.ReadFile(tmpName)
	if err != nil {
		os.Remove(tmpName)
		return WrittenArtifact{}, fmt.Errorf("verify %s: %w", rel, err)
	}
	readSum := sha256.Sum256(readBack)
	if int64(len(readBack)) != int64(len(body)) || hex.EncodeToString(readSum[:]) != want {
		os.Remove(tmpName)
		return WrittenArtifact{}, fmt.Errorf("verify %s: staged file does not match what was written", rel)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return WrittenArtifact{}, fmt.Errorf("publish %s: %w", rel, err)
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return WrittenArtifact{Path: rel, Bytes: int64(len(body)), SHA256: want}, nil
}
