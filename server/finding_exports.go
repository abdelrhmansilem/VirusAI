package server

// 020b T022, backend half: the export set as an API a page can list and download.
//
// The artifacts are rendered from the task's findings, its coverage ledger and
// the run's own facts, written through report.WriteArtifacts (staged, synced,
// verified, redacted, renamed) and then re-read from disk to build the manifest.
// The manifest is computed from the files that exist, not from what the writer
// returned: if the two ever disagree, a manifest built from the writer would tell
// whoever downloads the file that it is something it is not.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/report"
)

// exportArtifact is one file of the set, as it exists on disk.
type exportArtifact struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// exportsDir is where a task's export set lives.
func (s *Server) exportsDir(taskID string) string {
	return filepath.Join(s.m.dir, "tasks", taskID, "exports")
}

// renderTaskExports builds the set for a task and returns the directory plus the
// manifest read back from disk.
func (s *Server) renderTaskExports(t *Task) (string, []exportArtifact, error) {
	taskID, err := parseInt64(t.ID)
	if err != nil {
		return "", nil, fmt.Errorf("invalid task id")
	}
	findings, err := s.m.pg.ListFindingsForExport(db.FindingFilter{TaskID: t.ID}, nil)
	if err != nil {
		return "", nil, fmt.Errorf("read findings: %w", err)
	}
	var ledger *db.CoverageLedger
	if as := s.m.Assets(); as != nil && t.CoverageEnabled {
		if ledger, err = as.CoverageLedger(taskID); err != nil {
			return "", nil, fmt.Errorf("read coverage ledger: %w", err)
		}
	}
	run := report.RunInfo{
		Status:  taskStatus(t),
		Targets: s.exportTargets(t),
		Version: BuildVersion,
	}
	if t.LLMProfileID != nil {
		if cfg, ok := s.loadProfileConfig(*t.LLMProfileID); ok {
			run.Model = cfg.Model
		}
	}
	artifacts, err := report.Artifacts(report.ExportSet{Findings: findings, Coverage: ledger, Run: run})
	if err != nil {
		return "", nil, err
	}
	dir := s.exportsDir(t.ID)
	if _, err := report.WriteArtifacts(dir, artifacts); err != nil {
		return "", nil, err
	}
	manifest, err := manifestOf(dir)
	if err != nil {
		return "", nil, err
	}
	return dir, manifest, nil
}

// manifestOf reads the directory back and describes what is actually there.
func manifestOf(dir string) ([]exportArtifact, error) {
	var out []exportArtifact
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(filepath.Base(rel), ".") {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		n, err := io.Copy(h, f)
		if err != nil {
			return err
		}
		out = append(out, exportArtifact{Path: rel, Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// taskExports renders the set and answers with its manifest.
func (s *Server) taskExports(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	_, manifest, err := s.renderTaskExports(t)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if manifest == nil {
		manifest = []exportArtifact{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"task_id": t.ID, "artifacts": manifest})
}

// taskExportFile serves one artifact. The name comes from the request, so it is
// resolved against the directory and refused unless it stays inside it: the file
// server must not be able to read anything the export did not write.
func (s *Server) taskExportFile(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	name := strings.TrimPrefix(r.PathValue("name"), "/")
	if name == "" {
		writeErr(w, http.StatusBadRequest, "artifact name is required")
		return
	}
	dir := s.exportsDir(t.ID)
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		writeErr(w, http.StatusBadRequest, "invalid artifact name")
		return
	}
	path := filepath.Join(dir, clean)
	rel, err := filepath.Rel(dir, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		writeErr(w, http.StatusBadRequest, "invalid artifact name")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "artifact not found")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeErr(w, http.StatusNotFound, "artifact not found")
		return
	}
	w.Header().Set("Content-Type", artifactContentType(clean))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(clean)))
	http.ServeContent(w, r, filepath.Base(clean), info.ModTime(), f)
}

// artifactContentType names what the browser gets, from the extension we chose.
func artifactContentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".sarif":
		return "application/sarif+json"
	default:
		return "application/octet-stream"
	}
}

// taskStatus is the honest one-word state of a task for run.json.
func taskStatus(t *Task) string {
	switch {
	case t.Paused:
		return "paused"
	case t.Queued:
		return "queued"
	case t.CompletedAt > 0:
		return "finished"
	default:
		return "running"
	}
}

// exportTargets is what the run was pointed at, read from the task's scope rows.
// An empty answer stays empty: the task's name is not a target, and inventing one
// would make run.json describe a run that never happened.
func (s *Server) exportTargets(t *Task) []string {
	taskID, err := parseInt64(t.ID)
	if err != nil {
		return nil
	}
	rows, err := s.m.pg.Query(`SELECT DISTINCT COALESCE(NULLIF(domain,''), NULLIF(net::text,''), NULLIF(value,'')) AS target
		FROM task_scope WHERE task_id=$1 AND COALESCE(NULLIF(domain,''), NULLIF(net::text,''), NULLIF(value,'')) IS NOT NULL
		ORDER BY target`, taskID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil
		}
		out = append(out, v)
	}
	return out
}

func parseInt64(s string) (int64, error) {
	var n int64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
	return n, err
}
