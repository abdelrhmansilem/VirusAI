package server

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Workspace file manager — browse / view / edit / download / upload / delete the
// shared work dir (s.m.dir), where all agents write their artifacts. Every path is
// confined to the work dir root (traversal via ".." is neutralised). All routes sit
// behind requireAuth (see Handler()).

const (
	maxWorkspaceRead   = 2 << 20   // 2 MiB: files bigger than this aren't inlined for view/edit (download instead)
	maxWorkspaceUpload = 512 << 20 // 512 MiB per upload request
)

// wsResolve maps a user-supplied relative path to an absolute path INSIDE the
// resolved workspace root (015 FR-006): the active project's workspace_root, else
// <engine>/workspace. All path validation lives in safeJoin (015 FR-007) — the
// same function the agent fs_* tools and the Bash cwd use — so a refused path is
// refused identically on every surface. ok=false covers both an escape and a
// configured-but-missing project root (terminal, no fall-through).
func (s *Server) wsResolve(rel string) (string, bool) {
	root := s.workspaceRootFor("")
	if root.Path == "" || root.Source == SourceProjectMissing {
		return "", false
	}
	abs, err := safeJoin(root.Path, rel)
	if err != nil {
		return "", false
	}
	return abs, true
}

// wsRootDir is the absolute workspace root the HTTP file surface operates on.
func (s *Server) wsRootDir() string {
	return filepath.Clean(s.workspaceRootFor("").Path)
}

// wsRel renders an absolute path back as a workspace-relative path (forward slashes)
// against the same resolved root wsResolve joins onto. Returns "" for the root
// itself and for anything outside it.
func (s *Server) wsRel(abs string) string {
	base := s.wsRootDir()
	rel, err := filepath.Rel(base, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// WorkspaceInternalMessage is the refusal for a path inside the engine's own
// directory. Listing hid those entries (issue 7); read, download, write, mkdir,
// delete and upload still served them by path, which is the hole this closes:
// the database, the traffic store, the bridge file and the key directory are not
// part of the workspace a user browses.
const WorkspaceInternalMessage = "this path is inside the engine's own directory and is not exposed through the workspace API"

// wsRefuseInternal reports whether abs points into an engine-internal entry.
// It only applies when the resolved root IS the engine directory: a project root
// is the user's own folder, where a directory called "keys" is their business,
// not ours to hide.
//
// Known limitation, recorded rather than fixed: the check reads the first path
// segment after resolution, so it does not see through a symlink sitting in the
// engine root - the segment is the link's own name. Nothing in this API creates
// symlinks, and the Bash tool can read the same bytes from that directory
// anyway, so it is the same class of gap as the agent tools being unfiltered:
// the real answer is a decision about what a run may see, not a longer list.
func (s *Server) wsRefuseInternal(abs string) bool {
	root := s.workspaceRootFor("")
	if root.Source != SourceEngine {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root.Path), abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	first := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
	return isHiddenWorkspaceEntry(first)
}

type wsEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"` // unix millis
}

// GET /api/workspace/list?path=<rel>
func (s *Server) wsList(w http.ResponseWriter, r *http.Request) {
	abs, ok := s.wsResolve(r.URL.Query().Get("path"))
	if !ok {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if s.wsRefuseInternal(abs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	fi, err := os.Stat(abs)
	if err != nil {
		writeErr(w, 404, "path does not exist")
		return
	}
	if !fi.IsDir() {
		writeErr(w, 400, "not a directory")
		return
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]wsEntry, 0, len(ents))
	for _, e := range ents {
		if isHiddenWorkspaceEntry(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, wsEntry{
			Name:  e.Name(),
			Path:  s.wsRel(filepath.Join(abs, e.Name())),
			Dir:   e.IsDir(),
			Size:  info.Size(),
			MTime: info.ModTime().UnixMilli(),
		})
	}
	// Directories first, each sorted by name.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	writeJSON(w, 200, map[string]any{"path": s.wsRel(abs), "entries": out})
}

// GET /api/workspace/read?path=<rel> — inline text for view/edit. Binary or oversize
// files return {binary:true}/{too_large:true} with no content (use download instead).
func (s *Server) wsRead(w http.ResponseWriter, r *http.Request) {
	abs, ok := s.wsResolve(r.URL.Query().Get("path"))
	if !ok {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if s.wsRefuseInternal(abs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	fi, err := os.Stat(abs)
	if err != nil {
		writeErr(w, 404, "file does not exist")
		return
	}
	if fi.IsDir() {
		writeErr(w, 400, "is a directory, cannot be read as a file")
		return
	}
	if fi.Size() > maxWorkspaceRead {
		writeJSON(w, 200, map[string]any{"path": s.wsRel(abs), "size": fi.Size(), "too_large": true, "binary": true})
		return
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		writeJSON(w, 200, map[string]any{"path": s.wsRel(abs), "size": fi.Size(), "binary": true})
		return
	}
	writeJSON(w, 200, map[string]any{"path": s.wsRel(abs), "size": fi.Size(), "binary": false, "content": string(data)})
}

// POST /api/workspace/write  {path, content} — create/overwrite a text file.
func (s *Server) wsWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	abs, ok := s.wsResolve(req.Path)
	if !ok || abs == s.wsRootDir() {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if s.wsRefuseInternal(abs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	if fi, err := os.Stat(abs); err == nil && fi.IsDir() {
		writeErr(w, 400, "target is a directory")
		return
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := os.WriteFile(abs, []byte(req.Content), 0o644); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": s.wsRel(abs)})
}

// POST /api/workspace/mkdir  {path}
func (s *Server) wsMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	abs, ok := s.wsResolve(req.Path)
	if !ok || abs == s.wsRootDir() {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if s.wsRefuseInternal(abs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": s.wsRel(abs)})
}

// DELETE /api/workspace/delete?path=<rel> — removes a file or a directory tree
// (confined to the work dir; the root itself can't be deleted).
func (s *Server) wsDelete(w http.ResponseWriter, r *http.Request) {
	abs, ok := s.wsResolve(r.URL.Query().Get("path"))
	if !ok {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if abs == s.wsRootDir() {
		writeErr(w, 400, "cannot delete the workspace root directory")
		return
	}
	if s.wsRefuseInternal(abs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	if _, err := os.Stat(abs); err != nil {
		writeErr(w, 404, "path does not exist")
		return
	}
	if err := os.RemoveAll(abs); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// GET /api/workspace/download?path=<rel> — stream a file as an attachment.
func (s *Server) wsDownload(w http.ResponseWriter, r *http.Request) {
	abs, ok := s.wsResolve(r.URL.Query().Get("path"))
	if !ok {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if s.wsRefuseInternal(abs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		writeErr(w, 404, "file does not exist")
		return
	}
	name := filepath.Base(abs)
	// RFC 5987 filename* keeps non-ASCII names intact; plain filename is the fallback.
	w.Header().Set("Content-Disposition", "attachment; filename=\""+sanitizeFilename(name)+"\"; filename*=UTF-8''"+url.PathEscape(name))
	http.ServeFile(w, r, abs)
}

// POST /api/workspace/upload?path=<dir> — multipart form field "file" (one or more).
func (s *Server) wsUpload(w http.ResponseWriter, r *http.Request) {
	dirAbs, ok := s.wsResolve(r.URL.Query().Get("path"))
	if !ok {
		writeErr(w, 400, WorkspaceEscapeMessage)
		return
	}
	if s.wsRefuseInternal(dirAbs) {
		writeErr(w, 403, WorkspaceInternalMessage)
		return
	}
	if fi, err := os.Stat(dirAbs); err != nil || !fi.IsDir() {
		writeErr(w, 400, "target directory does not exist")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxWorkspaceUpload)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, 400, "failed to parse upload or size limit exceeded: "+err.Error())
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		writeErr(w, 400, "missing upload file (form field file)")
		return
	}
	saved := 0
	for _, hdr := range files {
		name := filepath.Base(hdr.Filename) // strip any path component
		if name == "" || name == "." || name == ".." {
			continue
		}
		destAbs, okd := s.wsResolve(filepath.Join(s.wsRel(dirAbs), name))
		if !okd || s.wsRefuseInternal(destAbs) {
			continue
		}
		if err := saveUpload(hdr, destAbs); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		saved++
	}
	writeJSON(w, 200, map[string]any{"uploaded": saved})
}

func saveUpload(hdr *multipart.FileHeader, dest string) error {
	src, err := hdr.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, src)
	return err
}

// isHiddenWorkspaceEntry reports whether a top-level workspace entry is an internal
// runtime artifact that must never be shown in directory listings.
func isHiddenWorkspaceEntry(name string) bool {
	switch strings.ToLower(name) {
	case "pg", "traffic", "bridge.json", "pg_ctl.log", "userdata", "keys", "engine.log",
		"_index", "_blobs", "_ca":
		return true
	}
	return strings.HasSuffix(strings.ToLower(name), ".key")
}

// sanitizeFilename strips characters unsafe for a Content-Disposition filename token.
func sanitizeFilename(name string) string {
	name = strings.ReplaceAll(name, "\"", "")
	name = strings.ReplaceAll(name, "\\", "")
	name = strings.ReplaceAll(name, "\n", "")
	name = strings.ReplaceAll(name, "\r", "")
	return name
}

// wsPickLocalFolder opens a native OS directory picker on the host (loopback-only).
func (s *Server) wsPickLocalFolder(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if host != "127.0.0.1" && host != "::1" && host != "localhost" {
		writeErr(w, http.StatusForbidden, "only local loopback requests can invoke the native folder picker")
		return
	}

	if runtime.GOOS != "windows" {
		writeJSON(w, 200, map[string]any{"path": "", "canceled": true, "error": "native folder picker only available on Windows host"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	psScript := "Add-Type -AssemblyName System.Windows.Forms; $f = New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description = 'Select Project Workspace Directory'; $f.ShowNewFolderButton = $true; if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { Write-Output $f.SelectedPath }"
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)

	out, err := cmd.Output()
	if err != nil {
		writeJSON(w, 200, map[string]any{"path": "", "canceled": true})
		return
	}

	selected := strings.TrimSpace(string(out))
	if selected == "" {
		writeJSON(w, 200, map[string]any{"path": "", "canceled": true})
		return
	}

	writeJSON(w, 200, map[string]any{"path": selected, "canceled": false})
}
