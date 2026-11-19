// Package tools_fs implements the root-aware file tool family for phase 014.
//
// INVARIANT: none of these tools contains path-resolution or path-validation
// logic. Every path is resolved through Deps.Resolve, which the server wires to
// workspaceRootFor + safeJoin. A refused path yields the single 015 error body.
package tools_fs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// EscapeMessage is the single refusal text shared with the HTTP workspace API
// (015 FR-007). The HTTP layer emits it as {"error": <msg>} with status 403.
const EscapeMessage = "access denied: path escapes workspace root"

const (
	maxReadBytes = 1 << 20  // 1 MiB cap per fs_read
	maxGrepFiles = 200      // bounded walk for fs_grep / fs_glob
	maxGrepHits  = 200
	maxGlobHits  = 500
	maxListItems = 500
)

// Deps injects the single resolver. Resolve MUST be safeJoin(workspaceRootFor(taskID), rel).
type Deps struct {
	Resolve func(taskID, rel string) (string, error)
	// Root returns the resolved root itself (used only for display / relative naming).
	Root func(taskID string) string
	// TaskID derives the run's task id from the call context. Defaults to "".
	TaskID func(context.Context) string
}

func (d Deps) taskID(ctx context.Context) string {
	if d.TaskID != nil {
		return d.TaskID(ctx)
	}
	return ""
}

func (d Deps) root(taskID string) string {
	if d.Root != nil {
		return d.Root(taskID)
	}
	return ""
}

// Tools returns the six fs_* CoreTools.
func Tools(deps Deps) []actool.CoreTool {
	return []actool.CoreTool{
		newList(deps),
		newRead(deps),
		newGrep(deps),
		newGlob(deps),
		newWrite(deps),
		newEdit(deps),
	}
}

func escape() (actool.Result, error) { return actool.Errorf(EscapeMessage), nil }

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func schema(props map[string]any, required ...string) map[string]any {
	req := make([]any, 0, len(required))
	for _, r := range required {
		req = append(req, r)
	}
	return map[string]any{"type": "object", "properties": props, "required": req}
}

func build(name, desc string, readOnly bool, s map[string]any, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: s,
		ReadOnly:   func(json.RawMessage) bool { return readOnly },
		Concurrent: func(json.RawMessage) bool { return readOnly },
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

// --- fs_list ---------------------------------------------------------------

func newList(d Deps) actool.CoreTool {
	return build("fs_list",
		"List files and directories inside the resolved workspace root. The path must be relative to that root.",
		true,
		schema(map[string]any{"path": strParam("relative directory (default: root '.')")}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(in, &a)
			rel := strings.TrimSpace(a.Path)
			if rel == "" {
				rel = "."
			}
			abs, err := d.Resolve(d.taskID(ctx), rel)
			if err != nil {
				return escape()
			}
			fi, err := os.Stat(abs)
			if err != nil {
				return actool.Errorf("not found: " + rel), nil
			}
			if !fi.IsDir() {
				return actool.Errorf("not a directory: " + rel), nil
			}
			ents, err := os.ReadDir(abs)
			if err != nil {
				return actool.Errorf("failed to read directory: " + err.Error()), nil
			}
			sort.Slice(ents, func(i, j int) bool { return ents[i].Name() < ents[j].Name() })
			var sb strings.Builder
			fmt.Fprintf(&sb, "%d entries in %s\n", len(ents), rel)
			for i, e := range ents {
				if i >= maxListItems {
					sb.WriteString("... [truncated]\n")
					break
				}
				if e.IsDir() {
					fmt.Fprintf(&sb, "[DIR]  %s/\n", e.Name())
				} else {
					info, _ := e.Info()
					size := int64(0)
					if info != nil {
						size = info.Size()
					}
					fmt.Fprintf(&sb, "[FILE] %s (%d bytes)\n", e.Name(), size)
				}
			}
			return actool.Text(sb.String()), nil
		})
}

// --- fs_read ---------------------------------------------------------------

func newRead(d Deps) actool.CoreTool {
	return build("fs_read",
		"Read a UTF-8 text file inside the resolved workspace root. Path must be relative to that root.",
		true,
		schema(map[string]any{
			"path":      strParam("relative file path inside the root"),
			"max_bytes": map[string]any{"type": "integer", "description": "max bytes to return (default 64KB, cap 1MB)"},
		}, "path"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path     string `json:"path"`
				MaxBytes int    `json:"max_bytes"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid arguments: " + err.Error()), nil
			}
			rel := strings.TrimSpace(a.Path)
			if rel == "" {
				return actool.Errorf("path is required"), nil
			}
			abs, err := d.Resolve(d.taskID(ctx), rel)
			if err != nil {
				return escape()
			}
			fi, err := os.Stat(abs)
			if err != nil {
				return actool.Errorf("not found: " + rel), nil
			}
			if fi.IsDir() {
				return actool.Errorf("is a directory: " + rel), nil
			}
			limit := 64 << 10
			if a.MaxBytes > 0 && a.MaxBytes < maxReadBytes {
				limit = a.MaxBytes
			}
			if limit > maxReadBytes {
				limit = maxReadBytes
			}
			f, err := os.Open(abs)
			if err != nil {
				return actool.Errorf("failed to open: " + err.Error()), nil
			}
			defer f.Close()
			data, err := io.ReadAll(io.LimitReader(f, int64(limit)))
			if err != nil {
				return actool.Errorf("failed to read: " + err.Error()), nil
			}
			head := fmt.Sprintf("=== %s (%d bytes) ===\n", rel, fi.Size())
			if fi.Size() > int64(limit) {
				head += fmt.Sprintf("[truncated to %d bytes]\n", limit)
			}
			return actool.Text(head + string(data)), nil
		})
}

// --- fs_grep ---------------------------------------------------------------

func newGrep(d Deps) actool.CoreTool {
	return build("fs_grep",
		"Search files under a path in the resolved workspace root with a regular expression. Returns path:line: match.",
		true,
		schema(map[string]any{
			"pattern": strParam("regular expression to search for"),
			"path":    strParam("relative file or directory to search (default: root '.')"),
		}, "pattern"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Pattern string `json:"pattern"`
				Path    string `json:"path"`
			}
			_ = json.Unmarshal(in, &a)
			if strings.TrimSpace(a.Pattern) == "" {
				return actool.Errorf("pattern is required"), nil
			}
			re, err := regexp.Compile(a.Pattern)
			if err != nil {
				return actool.Errorf("invalid regex: " + err.Error()), nil
			}
			rel := strings.TrimSpace(a.Path)
			if rel == "" {
				rel = "."
			}
			abs, err := d.Resolve(d.taskID(ctx), rel)
			if err != nil {
				return escape()
			}
			root := d.root(d.taskID(ctx))
			hits := 0
			files := 0
			var sb strings.Builder
			walkErr := filepath.WalkDir(abs, func(p string, entry os.DirEntry, werr error) error {
				if werr != nil || hits >= maxGrepHits || files >= maxGrepFiles {
					if werr != nil && os.IsNotExist(werr) {
						return nil
					}
					return werr
				}
				if entry.IsDir() {
					if p != abs && strings.HasPrefix(entry.Name(), ".") {
						return filepath.SkipDir
					}
					return nil
				}
				files++
				data, rerr := os.ReadFile(p)
				if rerr != nil || len(data) == 0 || strings.IndexByte(string(data), 0) >= 0 {
					return nil
				}
				name := p
				if root != "" {
					if r, e := filepath.Rel(root, p); e == nil {
						name = filepath.ToSlash(r)
					}
				}
				for i, line := range strings.Split(string(data), "\n") {
					if re.MatchString(line) {
						fmt.Fprintf(&sb, "%s:%d: %s\n", name, i+1, line)
						hits++
						if hits >= maxGrepHits {
							break
						}
					}
				}
				return nil
			})
			if walkErr != nil {
				return actool.Errorf("walk failed: " + walkErr.Error()), nil
			}
			if hits == 0 {
				return actool.Text("(no matches)"), nil
			}
			return actool.Text(sb.String()), nil
		})
}

// --- fs_glob ---------------------------------------------------------------

func newGlob(d Deps) actool.CoreTool {
	return build("fs_glob",
		"List file paths matching a glob under the resolved workspace root. Walk is bounded and does not follow symlinks.",
		true,
		schema(map[string]any{
			"pattern": strParam("glob pattern, e.g. '**/*.go' or '*.md' (default '*')"),
			"path":    strParam("relative base directory (default: root '.')"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Pattern string `json:"pattern"`
				Path    string `json:"path"`
			}
			_ = json.Unmarshal(in, &a)
			pat := strings.TrimSpace(a.Pattern)
			if pat == "" {
				pat = "*"
			}
			rel := strings.TrimSpace(a.Path)
			if rel == "" {
				rel = "."
			}
			abs, err := d.Resolve(d.taskID(ctx), rel)
			if err != nil {
				return escape()
			}
			root := d.root(d.taskID(ctx))
			count := 0
			var sb strings.Builder
			walkErr := filepath.WalkDir(abs, func(p string, entry os.DirEntry, werr error) error {
				if werr != nil || count >= maxGlobHits {
					return werr
				}
				if entry.IsDir() {
					if p != abs && strings.HasPrefix(entry.Name(), ".") {
						return filepath.SkipDir
					}
					return nil
				}
				name := entry.Name()
				if root != "" {
					if r, e := filepath.Rel(root, p); e == nil {
						name = filepath.ToSlash(r)
					}
				}
				matched, _ := filepath.Match(pat, name)
				if !matched {
					matched, _ = filepath.Match(pat, filepath.Base(name))
				}
				if matched {
					sb.WriteString(name + "\n")
					count++
				}
				return nil
			})
			if walkErr != nil {
				return actool.Errorf("walk failed: " + walkErr.Error()), nil
			}
			if count == 0 {
				return actool.Text("(no matches)"), nil
			}
			return actool.Text(sb.String()), nil
		})
}

// --- fs_write --------------------------------------------------------------

func newWrite(d Deps) actool.CoreTool {
	return build("fs_write",
		"Create or overwrite a UTF-8 text file inside the resolved workspace root. Parent directories are created.",
		false,
		schema(map[string]any{
			"path":    strParam("relative file path inside the root"),
			"content": strParam("full file contents"),
		}, "path", "content"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid arguments: " + err.Error()), nil
			}
			rel := strings.TrimSpace(a.Path)
			if rel == "" {
				return actool.Errorf("path is required"), nil
			}
			abs, err := d.Resolve(d.taskID(ctx), rel)
			if err != nil {
				return escape()
			}
			if fi, e := os.Stat(abs); e == nil && fi.IsDir() {
				return actool.Errorf("target is a directory: " + rel), nil
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				return actool.Errorf("failed to create parent directory: " + err.Error()), nil
			}
			if err := os.WriteFile(abs, []byte(a.Content), 0o644); err != nil {
				return actool.Errorf("failed to write: " + err.Error()), nil
			}
			return actool.Text(fmt.Sprintf("Wrote %s (%d bytes)", rel, len(a.Content))), nil
		})
}

// --- fs_edit ---------------------------------------------------------------

func newEdit(d Deps) actool.CoreTool {
	return build("fs_edit",
		"Exact string replacement in a file inside the resolved workspace root. old_string must be unique unless replace_all is set.",
		false,
		schema(map[string]any{
			"path":        strParam("relative file path inside the root"),
			"old_string":  strParam("exact text to replace"),
			"new_string":  strParam("replacement text"),
			"replace_all": map[string]any{"type": "boolean", "description": "replace every occurrence"},
		}, "path", "old_string", "new_string"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path       string `json:"path"`
				Old        string `json:"old_string"`
				New        string `json:"new_string"`
				ReplaceAll bool   `json:"replace_all"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid arguments: " + err.Error()), nil
			}
			rel := strings.TrimSpace(a.Path)
			if rel == "" {
				return actool.Errorf("path is required"), nil
			}
			abs, err := d.Resolve(d.taskID(ctx), rel)
			if err != nil {
				return escape()
			}
			if a.Old == a.New {
				return actool.Errorf("old_string and new_string are identical"), nil
			}
			data, err := os.ReadFile(abs)
			if err != nil {
				return actool.Errorf("failed to read: " + err.Error()), nil
			}
			content := string(data)
			count := strings.Count(content, a.Old)
			if count == 0 {
				return actool.Errorf("old_string not found"), nil
			}
			if count > 1 && !a.ReplaceAll {
				return actool.Errorf(fmt.Sprintf("old_string is not unique (%d matches); set replace_all", count)), nil
			}
			updated := content
			if a.ReplaceAll {
				updated = strings.ReplaceAll(content, a.Old, a.New)
			} else {
				updated = strings.Replace(content, a.Old, a.New, 1)
			}
			if err := os.WriteFile(abs, []byte(updated), 0o644); err != nil {
				return actool.Errorf("failed to write: " + err.Error()), nil
			}
			return actool.Text(fmt.Sprintf("Edited %s (%d replacement(s))", rel, count)), nil
		})
}
