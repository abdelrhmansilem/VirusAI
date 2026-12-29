package agent

// Phase 019c T006: the target key a threat model is stored under.
//
// One target must map to one model, whatever way the agent spelled it. A host
// written as "HTTPS://Acme.Example:443/" and as "acme.example" is the same
// target, and a repository given as an absolute path inside the workspace and as
// a relative one is the same repository. Without this, a run quietly grows two
// models for one target and hunters work from half of it.

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// NormaliseTargetKey turns a raw target into the key the store uses.
//
// A path that resolves inside workspaceRoot becomes its slash-separated relative
// path, so the same directory is one key from any spelling. Anything else is
// treated as a host or URL: scheme, default port, trailing slash, query and
// fragment are dropped and the host is lowercased, because those are transport
// details rather than a different target.
//
// An empty target is refused: a model stored under an empty key would be
// silently shared by every target in the run.
func NormaliseTargetKey(raw, workspaceRoot string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("a target is required: give the host, URL or path the model is about")
	}

	// A path inside the workspace: compare clean absolute paths, never string
	// prefixes, so /work/app2 does not look like it is inside /work/app.
	if workspaceRoot != "" && !strings.Contains(raw, "://") {
		root := filepath.Clean(workspaceRoot)
		candidate := ""
		if filepath.IsAbs(raw) {
			candidate = filepath.Clean(raw)
		} else if fi, err := os.Stat(filepath.Join(root, raw)); err == nil && fi.IsDir() {
			// A bare name is a path only when it is one: "ACME.Example" is a host,
			// "repo" is a directory the run can see.
			candidate = filepath.Join(root, raw)
		}
		if candidate != "" {
			if candidate == root {
				return ".", nil
			}
			if rel, err := filepath.Rel(root, candidate); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return filepath.ToSlash(rel), nil
			}
		}
	}

	// A URL or bare host.
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("target %q is not a URL I can read: give a host or a path inside the workspace", raw)
		}
		return normaliseHostKey(u.Host, u.Path), nil
	}
	if strings.ContainsAny(raw, " /?#") {
		// Something like "acme.example/login" without a scheme.
		if u, err := url.Parse("//" + raw); err == nil && u.Host != "" {
			return normaliseHostKey(u.Host, u.Path), nil
		}
	}
	return normaliseHostKey(raw, ""), nil
}

// normaliseHostKey lowercases the host, drops a default port, and keeps a path
// without its trailing slash.
func normaliseHostKey(host, path string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(host, ":443")
	host = strings.TrimSuffix(host, ":80")
	path = strings.TrimRight(path, "/")
	if path == "" {
		return host
	}
	return host + path
}
