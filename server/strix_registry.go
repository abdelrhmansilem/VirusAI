package server

// 021 T004: the bridge is registered in the 005 MCP registry only when the
// capability is on.
//
// The registry row is what makes `mcp__strix__scan_start` exist at all: the
// agent's assembly expands enabled servers into `mcp__<server>__<tool>`, so a
// capability that is off must have no enabled row rather than a row that
// refuses at call time. Registering is therefore part of enabling, not a
// separate step an operator can forget - and every way the registration can be
// impossible is a reason to stay off, never a row that will fail on connect.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/abdelrhmansilem/virusai/db"
)

const (
	// strixBridgeServerName is the registry name, and it is where the
	// `mcp__strix__` prefix comes from.
	strixBridgeServerName = "strix"
	// The bridge reads its own configuration from the environment, so the row
	// carries exactly those variables and nothing else. Each name here is the
	// bridge's own constant, not a spelling of ours: a row that says
	// STRIX_BRIDGE_BINARY when the bridge reads STRIX_BINARY leaves the operator's
	// strix_path unused and silently falls back to the binary on PATH.
	// TestStrixBridgeEnvNamesAreTheOnesTheBridgeReads reads server.py and fails
	// when these drift.
	strixBridgeScriptEnv  = "STRIX_BRIDGE_SCRIPT"
	strixBridgeRunRootEnv = "STRIX_BRIDGE_RUN_ROOT"
	strixBridgePolicyEnv  = "STRIX_BRIDGE_POLICY"
	strixBridgeBinaryEnv  = "STRIX_BINARY"
	strixBridgeAllowlist  = "STRIX_BRIDGE_ALLOWLIST"
	// FR-007's limit: the bridge enforces it, so the row has to carry it.
	strixBridgeMaxConcurrentEnv = "STRIX_BRIDGE_MAX_CONCURRENT"
)

// strixBridgeEnvNames are the variables the row sets, so one test can hold them
// against the bridge's own constants.
func strixBridgeEnvNames() []string {
	return []string{
		strixBridgeRunRootEnv, strixBridgePolicyEnv,
		strixBridgeBinaryEnv, strixBridgeAllowlist,
		strixBridgeMaxConcurrentEnv,
	}
}

// strixBridgeScript is where server.py is, or "" when it cannot be found.
func strixBridgeScript() string {
	if v := strings.TrimSpace(os.Getenv(strixBridgeScriptEnv)); v != "" {
		return v
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "bridge", "strix", "server.py")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if _, err := os.Stat(filepath.Join("bridge", "strix", "server.py")); err == nil {
		abs, err := filepath.Abs(filepath.Join("bridge", "strix", "server.py"))
		if err == nil {
			return abs
		}
	}
	return ""
}

// strixBridgeRow builds the registry row, or the reason the capability cannot
// be registered as it is configured.
func (s *Server) strixBridgeRow(cfg StrixConfig) (*db.MCPServer, error) {
	script := strixBridgeScript()
	if script == "" {
		return nil, fmt.Errorf("the bridge script is not on this machine (looked for %s and bridge/strix/server.py)", strixBridgeScriptEnv)
	}
	python := s.pythonInterpreter()
	if python == "" {
		python = detectPython()
	}
	if python == "" {
		return nil, fmt.Errorf("no python interpreter is available, and the bridge is a python process")
	}
	runRoot := strings.TrimSpace(os.Getenv(strixBridgeRunRootEnv))
	if runRoot == "" {
		return nil, fmt.Errorf("%s is not set, so the bridge would have no run root to read scans from", strixBridgeRunRootEnv)
	}
	normalized, err := cfg.normalize()
	if err != nil {
		return nil, err
	}
	env := map[string]string{
		strixBridgeRunRootEnv:       runRoot,
		strixBridgePolicyEnv:        normalized.Policy,
		strixBridgeBinaryEnv:        normalized.BinaryPath,
		strixBridgeMaxConcurrentEnv: fmt.Sprintf("%d", normalized.MaxConcurrent),
	}
	// The bridge checks the allowlist against a file, and the Go gate checks it
	// against the stored rows. Two sources for one fence is how the two disagree,
	// so the file is derived from the store on every registration and every start:
	// a projection, never an input an operator edits.
	listPath, err := s.writeStrixAllowlistFile(runRoot)
	if err != nil {
		return nil, err
	}
	env[strixBridgeAllowlist] = listPath
	args, _ := json.Marshal([]string{"-u", script})
	envJSON, _ := json.Marshal(env)
	return &db.MCPServer{
		Name:      strixBridgeServerName,
		Transport: "stdio",
		Command:   python,
		Args:      args,
		Env:       envJSON,
		Enabled:   true,
	}, nil
}

// SyncStrixBridge makes the registry match the capability: a row when it is on,
// a disabled row when it is off. It returns whether the bridge is registered
// now, and the reason when it is not.
func (s *Server) SyncStrixBridge(ctx context.Context) (bool, string, error) {
	if s.m == nil || s.m.pg == nil {
		return false, "no database", nil
	}
	cfg, err := loadStrixConfig(s.m.pg)
	if err != nil {
		return false, err.Error(), err
	}
	existing := (*db.MCPServer)(nil)
	if all, err := s.m.pg.ListMCP(); err == nil {
		for _, m := range all {
			if m.Name == strixBridgeServerName {
				existing = m
				break
			}
		}
	}

	if !cfg.Enabled {
		if existing != nil && existing.Enabled {
			existing.Enabled = false
			if _, err := s.m.pg.SaveMCP(existing); err != nil {
				return false, err.Error(), err
			}
		}
		return false, "", nil
	}

	row, err := s.strixBridgeRow(cfg)
	if err != nil {
		// Fail closed, including when a row from an earlier sync is still there:
		// an enabled row whose configuration no longer builds would keep
		// mcp__strix__* alive on the environment it was registered with, which is
		// the opposite of failing closed.
		if existing != nil && existing.Enabled {
			existing.Enabled = false
			if _, saveErr := s.m.pg.SaveMCP(existing); saveErr != nil {
				return false, err.Error(), saveErr
			}
		}
		return false, err.Error(), nil
	}
	if existing != nil {
		row.ID = existing.ID
	}
	if _, err := s.m.pg.SaveMCP(row); err != nil {
		return false, err.Error(), err
	}
	return true, "", nil
}

// strixSettingsHandler is the settings write T001 named as the way to enable
// the capability: a page load never enables it, and a write registers or
// unregisters the bridge in the same request, so the registry cannot lag the
// setting by a restart.
//
// The response carries what the operator needs to see: the config as stored,
// whether the bridge is registered now, and the reason when it is not.
func (s *Server) strixSettingsHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled         *bool   `json:"enabled"`
		Policy          *string `json:"policy"`
		DockerPath      *string `json:"docker_path"`
		BinaryPath      *string `json:"strix_path"`
		ProviderProfile *string `json:"provider_profile"`
		MaxConcurrent   *int    `json:"max_concurrent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	pg := s.m.PG()
	cfg, err := loadStrixConfig(pg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.Policy != nil {
		cfg.Policy = *req.Policy
	}
	if req.DockerPath != nil {
		cfg.DockerPath = *req.DockerPath
	}
	if req.BinaryPath != nil {
		cfg.BinaryPath = *req.BinaryPath
	}
	if req.ProviderProfile != nil {
		cfg.ProviderProfile = *req.ProviderProfile
	}
	if req.MaxConcurrent != nil {
		cfg.MaxConcurrent = *req.MaxConcurrent
	}
	normalized, err := cfg.normalize()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// One transaction for all six keys: a partial write would leave a
	// configuration nobody chose, and the operator would be told only that the
	// request failed.
	if err := pg.SetSettings(map[string]string{
		settingStrixEnabled:       fmt.Sprintf("%t", normalized.Enabled),
		settingStrixPolicy:        normalized.Policy,
		settingStrixDockerPath:    normalized.DockerPath,
		settingStrixBinaryPath:    normalized.BinaryPath,
		settingStrixProfile:       normalized.ProviderProfile,
		settingStrixMaxConcurrent: fmt.Sprintf("%d", normalized.MaxConcurrent),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	registered, reason, err := s.SyncStrixBridge(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"config":     normalized,
		"registered": registered,
		"reason":     reason,
	})
}

// strixAllowlistFile is where the bridge reads the lab allowlist from, inside the
// run root so it travels with the scans it governs.
const strixAllowlistFile = ".allowlist"

// writeStrixAllowlistFile projects the stored allowlist into the file the bridge
// reads, and returns its path.
func (s *Server) writeStrixAllowlistFile(root string) (string, error) {
	if s.m == nil || s.m.pg == nil {
		return "", fmt.Errorf("no database: the allowlist cannot be projected")
	}
	entries, err := s.m.pg.LabAllowlistEntries()
	if err != nil {
		return "", fmt.Errorf("reading the lab allowlist: %w", err)
	}
	path := filepath.Join(root, strixAllowlistFile)
	body := "# Written by VirusAI from the stored lab allowlist. Edits here are overwritten.\n"
	if len(entries) > 0 {
		body += strings.Join(entries, "\n") + "\n"
	}
	// 0600: the list is the operator's scope, not a shared file.
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return "", fmt.Errorf("writing the allowlist for the bridge: %w", err)
	}
	return path, nil
}
