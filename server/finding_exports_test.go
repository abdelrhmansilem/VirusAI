package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/db"
)

// T022 backend: the endpoint lists the seven artifacts and each one downloads,
// and the manifest describes the file that is actually on disk.
func TestTaskExportsManifestAndDownload(t *testing.T) {
	s, m, request := p4aHarness(t)
	pg := m.pg
	task, err := m.CreateTaskWithOptions("exports", "goal", db.TaskCreateOptions{Role: "validator"})
	if err != nil {
		t.Fatal(err)
	}
	taskID := delegateTaskID(task.ID)
	t.Cleanup(func() { pg.DeleteFindingsByTask(taskID); _ = pg.DeleteTask(taskID) })
	if _, err := pg.AddFinding(taskID, 0, "SQL Injection", "Union injection in id", "high", "summary", "3 of 20 payloads returned rows", "worker", nil); err != nil {
		t.Fatal(err)
	}
	_ = s

	code, out := request(http.MethodGet, fmt.Sprintf("/api/tasks/%s/exports", task.ID), "")
	if code != http.StatusOK {
		t.Fatalf("manifest refused: code=%d out=%v", code, out)
	}
	list, _ := out["artifacts"].([]any)
	if len(list) < 6 {
		t.Fatalf("%d artifacts, want at least the six fixed ones: %v", len(list), out)
	}
	paths := map[string]map[string]any{}
	for _, item := range list {
		a := item.(map[string]any)
		paths[a["path"].(string)] = a
	}
	for _, want := range []string{"penetration_test_report.md", "vulnerabilities.json", "vulnerabilities.csv", "findings.sarif", "coverage.json", "run.json"} {
		if paths[want] == nil {
			t.Fatalf("%s missing from the manifest: %v", want, paths)
		}
	}

	// The manifest must describe the file on disk, not what the writer thought it
	// wrote: re-hash it here and compare.
	dir := filepath.Join(m.dir, "tasks", task.ID, "exports")
	for name, a := range paths {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sum := sha256.Sum256(body)
		if int64(len(body)) != int64(a["bytes"].(float64)) || hex.EncodeToString(sum[:]) != a["sha256"].(string) {
			t.Fatalf("%s: manifest does not match the file on disk", name)
		}
	}

	// And it downloads. The body is a file, not JSON, so it is read raw.
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	raw := func(method, path string) (int, string) {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	dcode, body := raw(http.MethodGet, fmt.Sprintf("/api/tasks/%s/exports/run.json", task.ID))
	if dcode != http.StatusOK || !strings.HasPrefix(body, "{") {
		t.Fatalf("download refused: code=%d body=%.80s", dcode, body)
	}

	// Nothing outside the export directory is ever served, whatever the router does
	// with the path: the handler resolves and re-checks the result itself.
	edir := filepath.Join(m.dir, "tasks", task.ID, "exports")
	for _, name := range []string{"../../../../etc/passwd", "..", "/etc/passwd", "vulnerabilities/../../../../etc/passwd"} {
		r := httptest.NewRequest(http.MethodGet, "/api/tasks/x/exports/x", nil)
		r.SetPathValue("id", task.ID)
		r.SetPathValue("name", name)
		w := httptest.NewRecorder()
		s.taskExportFile(w, r)
		if w.Code == http.StatusOK || strings.Contains(w.Body.String(), "root:x:") {
			t.Fatalf("%q was served: code=%d", name, w.Code)
		}
	}
	if mcode, mbody := raw(http.MethodGet, fmt.Sprintf("/api/tasks/%s/exports/does-not-exist.json", task.ID)); mcode == http.StatusOK || strings.Contains(mbody, "root:x:") {
		t.Fatalf("missing artifact served: code=%d", mcode)
	}

	// The export directory must exist and be the only thing listed.
	if _, err := os.Stat(edir); err != nil {
		t.Fatalf("export directory: %v", err)
	}
}

// manifestOf hashes what is on disk, not what a writer claimed to write: an edit
// behind its back moves the hash and the size.
func TestManifestHashesTheFileOnDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vulnerabilities.json")
	if err := os.WriteFile(path, []byte(`{"findings":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := manifestOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].Path != "vulnerabilities.json" {
		t.Fatalf("manifest = %+v", first)
	}
	if err := os.WriteFile(path, []byte(`{"findings":[],"edited":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := manifestOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].SHA256 == first[0].SHA256 || second[0].Bytes == first[0].Bytes {
		t.Fatalf("manifest ignored the edit: %+v then %+v", first, second)
	}
}
