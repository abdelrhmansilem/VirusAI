package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

// Phase 014 P-01 / borrowed from phase 015 T-02.
//
// WORKSPACE ROOT RESOLVER
//
// workspaceRootFor is the ONLY source of a file root for the agent file tools,
// the Bash working directory and the workspace HTTP API. Resolution order:
//
//	1. active project's workspace_root (the project owning the task, or the
//	   active project when there is no task)
//	2. the task work dir  <engine work dir>/tasks/<taskID>
//	3. the engine work dir (s.m.dir)
//
// A project that HAS a workspace_root configured but whose directory is gone
// from disk is terminal: it returns Source="project-missing" and does NOT fall
// through, so a deleted project folder is reported instead of silently reading
// the engine dir. A project with an EMPTY workspace_root does fall through (015
// US2 acceptance 3).

// WorkspaceRoot is the answer of the resolver. Source is one of SourceProject,
// SourceProjectMissing, SourceTask or SourceEngine.
type WorkspaceRoot struct {
	Path   string `json:"path"`
	Source string `json:"source"`
}

const (
	SourceProject        = "project"
	SourceProjectMissing = "project-missing"
	SourceTask           = "task"
	SourceEngine         = "engine"
)

// WorkspaceEscapeMessage is the single refusal text shared by every file
// surface (015 FR-007). The HTTP layer emits it as {"error": <message>} with
// status 403; the tool layer returns the same string in the tool result.
const WorkspaceEscapeMessage = tools_fs.EscapeMessage

// ErrWorkspaceEscape is returned by safeJoin for every refused path.
var ErrWorkspaceEscape = errors.New(WorkspaceEscapeMessage)

// canonicalDir returns the absolute, symlink-resolved form of p when possible.
// If the directory does not exist (project-missing) the best absolute form is
// returned without an error so the caller can still report the configured path.
func canonicalDir(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// workspaceRootFor resolves the single file root for taskID. An empty/unparseable
// taskID resolves against the active project (chat sessions, HTTP callers).
func (s *Server) workspaceRootFor(taskID string) WorkspaceRoot {
	engine := canonicalDir(s.m.dir)
	workspace := filepath.Join(engine, "workspace")
	_ = os.MkdirAll(workspace, 0o755)
	workspace = canonicalDir(workspace)

	projectRoot, hasProject := s.projectWorkspaceRoot(taskID)
	if hasProject {
		if projectRoot == "" {
			// Configured project with an empty workspace_root → fall through (015 US2.3).
			return s.fallbackRoot(taskID, engine)
		}
		candidate := canonicalDir(projectRoot)
		fi, err := os.Stat(candidate)
		if err == nil && fi.IsDir() {
			return WorkspaceRoot{Path: candidate, Source: SourceProject}
		}
		// Configured but missing on disk: terminal, no fall through (015 edge case).
		return WorkspaceRoot{Path: candidate, Source: SourceProjectMissing}
	}
	return s.fallbackRoot(taskID, engine)
}

// projectWorkspaceRoot returns (workspace_root, true) when a project is resolved
// for this task (or the active project when there is no task), else ("", false).
func (s *Server) projectWorkspaceRoot(taskID string) (string, bool) {
	if s.m == nil || s.m.pg == nil {
		return "", false
	}
	var raw sql.NullString
	var err error
	if id, e := strconv.ParseInt(strings.TrimSpace(taskID), 10, 64); e == nil && id > 0 {
		err = s.m.pg.QueryRow(`SELECT p.workspace_root FROM projects p
JOIN tasks t ON t.project_id = p.id WHERE t.id = $1`, id).Scan(&raw)
	} else {
		err = s.m.pg.QueryRow(`SELECT workspace_root FROM projects WHERE active ORDER BY id LIMIT 1`).Scan(&raw)
	}
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return "", false
	}
	return strings.TrimSpace(raw.String), true
}

func (s *Server) fallbackRoot(taskID string, engine string) WorkspaceRoot {
	if id, err := strconv.ParseInt(strings.TrimSpace(taskID), 10, 64); err == nil && id > 0 && engine != "" {
		return WorkspaceRoot{Path: canonicalDir(filepath.Join(engine, "tasks", strconv.FormatInt(id, 10))), Source: SourceTask}
	}
	workspace := filepath.Join(engine, "workspace")
	_ = os.MkdirAll(workspace, 0o755)
	return WorkspaceRoot{Path: canonicalDir(workspace), Source: SourceEngine}
}

// safeJoin joins rel to root after proving the result stays inside root. It is
// the single path-validation function for every file surface (015 FR-007).
// Refused: absolute paths, drive/device prefixes, .. traversal, symlink escapes,
// NUL bytes and percent-encoded traversal.
func safeJoin(root, rel string) (string, error) {
	raw := strings.TrimSpace(rel)
	if raw == "" {
		raw = "."
	}
	if !validRelative(raw) {
		return "", ErrWorkspaceEscape
	}
	if strings.ContainsRune(raw, 0) {
		return "", ErrWorkspaceEscape
	}
	// Percent-encoded traversal (%2e%2e, %2f, %00, ...) is refused, never decoded
	// into a path that gets opened.
	if strings.Contains(raw, "%") {
		decoded, err := url.PathUnescape(raw)
		if err != nil || decoded != raw && !validRelative(decoded) || strings.ContainsRune(decoded, 0) {
			return "", ErrWorkspaceEscape
		}
	}

	base := filepath.Clean(root)
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}
	joined := filepath.Join(base, filepath.FromSlash(raw))

	// Belt-and-braces containment check after Clean.
	rel2, err := filepath.Rel(base, joined)
	if err != nil || rel2 == ".." || strings.HasPrefix(rel2, ".."+string(os.PathSeparator)) {
		return "", ErrWorkspaceEscape
	}

	realBase := base
	if r, err := filepath.EvalSymlinks(base); err == nil {
		realBase = r
	}
	sep := string(os.PathSeparator)

	// Symlink / junction escape: walk every component with os.Readlink. On
	// Windows a directory junction is NOT reported by Lstat/EvalSymlinks, but
	// os.Readlink does return its target — so this is the check that actually
	// catches a junction planted inside the root and pointing outside it.
	cur := base
	for _, seg := range strings.Split(filepath.ToSlash(raw), "/") {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		link, err := os.Readlink(cur)
		if err != nil {
			continue // not a link (or does not exist yet) — nothing to resolve
		}
		resolved := link
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(filepath.Dir(cur), resolved)
		}
		resolved = filepath.Clean(resolved)
		if real, e := filepath.EvalSymlinks(resolved); e == nil {
			resolved = real
		}
		if resolved != realBase && !strings.HasPrefix(resolved, realBase+sep) {
			return "", ErrWorkspaceEscape
		}
	}

	// Second layer: resolve the whole path (or its nearest existing ancestor)
	// and re-check containment. Covers links in the root path itself.
	target := joined
	for {
		realTarget, err := filepath.EvalSymlinks(target)
		if err == nil {
			if realTarget != realBase && !strings.HasPrefix(realTarget, realBase+sep) {
				return "", ErrWorkspaceEscape
			}
			break
		}
		parent := filepath.Dir(target)
		if parent == target {
			break
		}
		target = parent
	}
	return joined, nil
}

// validRelative reports whether s stays inside the workspace root. Both
// separator spellings are validated on every platform: on Windows a backslash
// is a separator, so `..\..\secret` escapes, while on Linux the same string is
// an ordinary filename. Validating only the native spelling let a
// Windows-style traversal through as a filename on Linux, so the refusal
// depended on which OS the engine happened to run on. The raw form is still
// what gets resolved, so a Linux file whose name merely contains a backslash
// stays reachable while a traversal spelled that way is refused everywhere.
func validRelative(s string) bool {
	if !validRelativeForm(s) {
		return false
	}
	if strings.ContainsRune(s, '\\') {
		return validRelativeForm(strings.ReplaceAll(s, `\`, "/"))
	}
	return true
}

// validRelativeForm is validRelative for one separator spelling.
func validRelativeForm(s string) bool {
	if s == "" || s == "." {
		return true
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) || filepath.IsAbs(s) || isDevicePath(s) {
		return false
	}
	c := filepath.Clean(filepath.FromSlash(s))
	if c == "." {
		return true
	}
	if c == ".." || strings.HasPrefix(c, ".."+string(os.PathSeparator)) {
		return false
	}
	for _, seg := range strings.Split(c, string(os.PathSeparator)) {
		if seg == ".." {
			return false
		}
	}
	return true
}

// isDevicePath rejects Windows device prefixes and drive-relative paths. It
// also catches the forward-slash spellings used by some URL-to-path converters.
func isDevicePath(s string) bool {
	if len(s) >= 4 {
		h := s[:4]
		if h == `\\?\` || h == `\\.\` || h == "//?" || h == "//." {
			return true
		}
	}
	if len(s) >= 2 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) && s[1] == ':' {
		return true // C:\... and drive-relative C:foo
	}
	return false
}

// wsRoot reports the chosen root and its source.
// GET /api/workspace/root?task_id=<id>
func (s *Server) wsRoot(w http.ResponseWriter, r *http.Request) {
	root := s.workspaceRootFor(r.URL.Query().Get("task_id"))
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    root.Path,
		"source":  root.Source,
		"task_id": r.URL.Query().Get("task_id"),
		"exists":  root.Source != SourceProjectMissing && root.Path != "",
	})
}

// --- Bash cwd wiring -------------------------------------------------------
//
// The SDK Bash tool lives in the agent package and is assembled before the
// server's ToolResolve runs. hostTools() installs this decorator on each run;
// assembly.go applies it to the Bash tool. Keeping the decorator in this file
// (next to the resolver) means there is no second place that computes a root.

var bashCwdDecorator atomic.Value // stores func(actool.CoreTool) actool.CoreTool

func setBashCwdDecorator(f func(actool.CoreTool) actool.CoreTool) {
	if f == nil {
		return
	}
	bashCwdDecorator.Store(f)
}

func withBashCwd(t actool.CoreTool) actool.CoreTool {
	if f, ok := bashCwdDecorator.Load().(func(actool.CoreTool) actool.CoreTool); ok {
		return f(t)
	}
	return t
}

type bashCwdTool struct {
	actool.CoreTool
	server *Server
}

// Call overrides only ToolContext.WorkingDir; the SDK Bash tool and every other
// behavior (permissions, schema, timeout) are untouched.
func (b *bashCwdTool) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	root := b.server.workspaceRootFor(taskIDFromContext(ctx))
	if root.Path == "" {
		return b.CoreTool.Call(ctx, in, tc)
	}
	copyTC := actool.ToolContext{}
	if tc != nil {
		copyTC = *tc
	}
	copyTC.WorkingDir = root.Path
	return b.CoreTool.Call(ctx, in, &copyTC)
}

func (s *Server) bashWithWorkspaceRoot(t actool.CoreTool) actool.CoreTool {
	return &bashCwdTool{CoreTool: t, server: s}
}

func taskIDFromContext(ctx context.Context) string {
	return strconv.FormatInt(agent.RunInfoFrom(ctx).TaskID, 10)
}

// failClosedJoin is the resolver callback handed to the fs_* tools: every path
// goes through workspaceRootFor then safeJoin, with no path logic in the tools.
func (s *Server) failClosedJoin(taskID, rel string) (string, error) {
	root := s.workspaceRootFor(taskID)
	if root.Path == "" || root.Source == SourceProjectMissing {
		return "", ErrWorkspaceEscape
	}
	return safeJoin(root.Path, rel)
}

// fmtWorkspaceEscape is kept for the HTTP layer so 403 and tool refusals use
// the identical message (015 FR-007).
func fmtWorkspaceEscape() string {
	return fmt.Sprintf(`{"error":%q}`, WorkspaceEscapeMessage)
}
