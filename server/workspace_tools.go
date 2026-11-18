package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
)

type readWorkspaceFileInput struct {
	Path     string `json:"path"`
	MaxBytes int    `json:"max_bytes,omitempty"`
}

type listWorkspaceFilesInput struct {
	Directory string `json:"directory,omitempty"`
}

func (s *Server) toolReadWorkspaceFile() actool.CoreTool {
	return roTool("read_workspace_file",
		"Read the content of a file from the operator's workspace / IDE project directory. Path must be relative to the workspace root. Traversal outside the workspace is prevented.",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "relative path to the file inside the workspace (e.g. 'src/index.ts', 'config.json')",
				},
				"max_bytes": map[string]any{
					"type":        "integer",
					"description": "maximum bytes to read (default 64KB, max 1MB)",
				},
			},
			"required": []string{"path"},
		},
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a readWorkspaceFileInput
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(fmt.Sprintf("invalid arguments: %v", err)), nil
			}
			a.Path = strings.TrimSpace(a.Path)
			if a.Path == "" {
				return actool.Errorf("path cannot be empty"), nil
			}

			abs, ok := s.wsResolve(a.Path)
			if !ok {
				return actool.Errorf("access denied: path escapes workspace root"), nil
			}

			info, err := os.Stat(abs)
			if err != nil {
				if os.IsNotExist(err) {
					return actool.Errorf(fmt.Sprintf("file not found: %s", a.Path)), nil
				}
				return actool.Errorf(fmt.Sprintf("failed to access file: %v", err)), nil
			}
			if info.IsDir() {
				return actool.Errorf("path is a directory, not a file. Use list_workspace_files to view directories."), nil
			}

			limit := 64 * 1024 // 64 KB default
			if a.MaxBytes > 0 {
				if a.MaxBytes > 1024*1024 {
					limit = 1024 * 1024 // 1 MB max
				} else {
					limit = a.MaxBytes
				}
			}

			f, err := os.Open(abs)
			if err != nil {
				return actool.Errorf(fmt.Sprintf("failed to open file: %v", err)), nil
			}
			defer f.Close()

			data, err := io.ReadAll(io.LimitReader(f, int64(limit)))
			if err != nil {
				return actool.Errorf(fmt.Sprintf("failed to read file: %v", err)), nil
			}

			truncated := info.Size() > int64(limit)
			header := fmt.Sprintf("=== File: %s (%d bytes) ===\n", a.Path, info.Size())
			if truncated {
				header += fmt.Sprintf("[Truncated: displaying first %d bytes]\n", limit)
			}
			return actool.Text(header + string(data)), nil
		})
}

func (s *Server) toolListWorkspaceFiles() actool.CoreTool {
	return roTool("list_workspace_files",
		"List files and subdirectories inside the operator's workspace / IDE project directory. Directory path must be relative to the workspace root.",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"directory": map[string]any{
					"type":        "string",
					"description": "relative directory path inside workspace (defaults to root '.' or '')",
				},
			},
		},
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a listWorkspaceFilesInput
			_ = json.Unmarshal(in, &a)
			dir := strings.TrimSpace(a.Directory)
			if dir == "" {
				dir = "."
			}

			abs, ok := s.wsResolve(dir)
			if !ok {
				return actool.Errorf("access denied: directory escapes workspace root"), nil
			}

			entries, err := os.ReadDir(abs)
			if err != nil {
				return actool.Errorf(fmt.Sprintf("failed to read directory: %v", err)), nil
			}

			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("=== Directory: %s (%d items) ===\n", dir, len(entries)))
			for _, entry := range entries {
				name := entry.Name()
				if strings.HasPrefix(name, ".") {
					continue // skip hidden files
				}
				if entry.IsDir() {
					sb.WriteString(fmt.Sprintf("[DIR]  %s/\n", name))
				} else {
					if info, err := entry.Info(); err == nil {
						sb.WriteString(fmt.Sprintf("[FILE] %-30s %8d bytes\n", name, info.Size()))
					} else {
						sb.WriteString(fmt.Sprintf("[FILE] %s\n", name))
					}
				}
			}
			return actool.Text(sb.String()), nil
		})
}
