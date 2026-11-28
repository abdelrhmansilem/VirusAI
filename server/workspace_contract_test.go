package server

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

// 015 SC-003 / SC-004 / SC-005: the workspace HTTP contract keeps every route's
// method, status code and response shape while the root moves to the resolver
// (workspaceRootFor). Web mode here means a bare httptest request — no Electron,
// no desktop bridge — which is exactly the SC-004 requirement.

func contractServer(t *testing.T) *Server {
	t.Helper()
	return &Server{m: &Manager{dir: t.TempDir()}}
}

// wsDispatch routes a test request to the real workspace handler for its
// method+path pair, mirroring the mux registrations in router.go.
func (s *Server) wsDispatch(w *httptest.ResponseRecorder, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == "GET" && path == "/api/workspace/root":
		s.wsRoot(w, r)
	case r.Method == "GET" && path == "/api/workspace/list":
		s.wsList(w, r)
	case r.Method == "GET" && path == "/api/workspace/read":
		s.wsRead(w, r)
	case r.Method == "GET" && path == "/api/workspace/download":
		s.wsDownload(w, r)
	case r.Method == "POST" && path == "/api/workspace/write":
		s.wsWrite(w, r)
	case r.Method == "POST" && path == "/api/workspace/mkdir":
		s.wsMkdir(w, r)
	case r.Method == "POST" && path == "/api/workspace/upload":
		s.wsUpload(w, r)
	case r.Method == "DELETE" && path == "/api/workspace/delete":
		s.wsDelete(w, r)
	default:
		w.WriteHeader(404)
	}
}

func wsDo(t *testing.T, s *Server, method, target string, body io.Reader, ctype string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, body)
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	s.wsDispatch(w, r)
	return w
}

// TestWorkspaceRouteContract walks every existing /api/workspace/* route in
// order against the resolved engine-workspace root and pins the status codes
// and response shapes (SC-003). Every request goes through the plain HTTP
// surface, so SC-004 (web mode without Electron) is satisfied by construction.
func TestWorkspaceRouteContract(t *testing.T) {
	s := contractServer(t)
	get := func(method, target string, body io.Reader, ctype string) *httptest.ResponseRecorder {
		return wsDo(t, s, method, target, body, ctype)
	}

	// root: reports the resolver answer (FR-006).
	w := get("GET", "/api/workspace/root", nil, "")
	if w.Code != 200 {
		t.Fatalf("root status %d: %s", w.Code, w.Body.String())
	}
	var rootOut map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &rootOut); err != nil {
		t.Fatal(err)
	}
	if rootOut["source"] != SourceEngine || rootOut["path"] == "" {
		t.Fatalf("root body %v", rootOut)
	}

	// mkdir → write → list → read → download → upload keep their codes/shapes.
	if w = get("POST", "/api/workspace/mkdir", strings.NewReader(`{"path":"sub"}`), "application/json"); w.Code != 200 {
		t.Fatalf("mkdir status %d: %s", w.Code, w.Body.String())
	}
	if w = get("POST", "/api/workspace/write", strings.NewReader(`{"path":"sub/notes.md","content":"hello"}`), "application/json"); w.Code != 200 {
		t.Fatalf("write status %d: %s", w.Code, w.Body.String())
	}
	if w = get("GET", "/api/workspace/list?path=sub", nil, ""); w.Code != 200 {
		t.Fatalf("list status %d: %s", w.Code, w.Body.String())
	}
	var listOut struct {
		Path    string `json:"path"`
		Entries []struct {
			Name string `json:"name"`
			Dir  bool   `json:"dir"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listOut); err != nil || len(listOut.Entries) != 1 || listOut.Entries[0].Name != "notes.md" {
		t.Fatalf("list body %s err=%v", w.Body.String(), err)
	}
	if w = get("GET", "/api/workspace/read?path=sub/notes.md", nil, ""); w.Code != 200 {
		t.Fatalf("read status %d: %s", w.Code, w.Body.String())
	}
	var readOut map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &readOut); err != nil || readOut["content"] != "hello" {
		t.Fatalf("read body %s err=%v", w.Body.String(), err)
	}
	if w = get("GET", "/api/workspace/download?path=sub/notes.md", nil, ""); w.Code != 200 {
		t.Fatalf("download status %d: %s", w.Code, w.Body.String())
	}
	if b, _ := io.ReadAll(w.Body); string(b) != "hello" {
		t.Fatalf("download body %q", b)
	}

	var buf strings.Builder
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "up.txt")
	_, _ = fw.Write([]byte("uploaded-bytes"))
	_ = mw.Close()
	if w = get("POST", "/api/workspace/upload?path=sub", strings.NewReader(buf.String()), mw.FormDataContentType()); w.Code != 200 {
		t.Fatalf("upload status %d: %s", w.Code, w.Body.String())
	}
	if w = get("GET", "/api/workspace/read?path=sub/up.txt", nil, ""); w.Code != 200 {
		t.Fatalf("read uploaded status %d: %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &readOut); err != nil || readOut["content"] != "uploaded-bytes" {
		t.Fatalf("read uploaded body %s err=%v", w.Body.String(), err)
	}

	// delete keeps its code, then the root guard fires.
	if w = get("DELETE", "/api/workspace/delete?path=sub/up.txt", nil, ""); w.Code != 200 {
		t.Fatalf("delete status %d: %s", w.Code, w.Body.String())
	}
	if w = get("DELETE", "/api/workspace/delete?path=", nil, ""); w.Code != 400 {
		t.Fatalf("delete root guard status %d: %s", w.Code, w.Body.String())
	}

	// 404 for a missing path is part of the unchanged contract.
	if w = get("GET", "/api/workspace/read?path=sub/ghost.md", nil, ""); w.Code != 404 {
		t.Fatalf("read missing status %d: %s", w.Code, w.Body.String())
	}
}

// TestWorkspaceEscapeMatrixHTTP runs the escape matrix (SC-005) against the
// HTTP surface and pins the shared refusal message (FR-007).
func TestWorkspaceEscapeMatrixHTTP(t *testing.T) {
	s := contractServer(t)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("SECRET"), 0o644)

	// The resolver's engine-workspace root, for the safeJoin cross-check.
	root := filepath.Clean(s.workspaceRootFor("").Path)

	cases := []struct {
		name string
		path string // raw query parameter value (pre-encoding)
	}{
		{"absolute unix", "/etc/passwd"},
		{"absolute windows", `C:\Windows\win.ini`},
		{"parent", "../outside"},
		{"nested parent", "a/../../outside"},
		{"device prefix question", `\\?\C:\x`},
		{"device prefix dot", `\\.\pipe\x`},
		{"encoded traversal", "..%2foutside"},
		{"encoded double dot", "%2e%2e/outside"},
		{"nul byte", "notes\x00/scope.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// safeJoin must refuse the same payload the tools refuse.
			if abs, err := safeJoin(root, tc.path); err == nil {
				t.Fatalf("safeJoin accepted %q -> %q", tc.path, abs)
			}
			target := "/api/workspace/read?path=" + strings.ReplaceAll(tc.path, "\x00", "%00")
			w := wsDo(t, s, "GET", target, nil, "")
			if w.Code != 400 {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			var out map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if msg, _ := out["error"].(string); msg != tools_fs.EscapeMessage {
				t.Fatalf("error %q, want shared message %q", msg, tools_fs.EscapeMessage)
			}
		})
	}
}

// TestWorkspaceRootIsResolverRoot proves the HTTP file surface and the resolver
// agree on one absolute path (SC-002's HTTP half): a sentinel written through
// /api/workspace/write lands at the resolver-reported root.
func TestWorkspaceRootIsResolverRoot(t *testing.T) {
	s := contractServer(t)
	w := wsDo(t, s, "GET", "/api/workspace/root", nil, "")
	var rootOut map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &rootOut); err != nil {
		t.Fatal(err)
	}
	resolverPath, _ := rootOut["path"].(string)

	w2 := wsDo(t, s, "POST", "/api/workspace/write", strings.NewReader(`{"path":"sentinel.txt","content":"SC002"}`), "application/json")
	if w2.Code != 200 {
		t.Fatalf("write status %d: %s", w2.Code, w2.Body.String())
	}
	if _, err := os.Stat(filepath.Join(resolverPath, "sentinel.txt")); err != nil {
		t.Fatalf("sentinel not at resolver root %s: %v", resolverPath, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Clean(s.m.dir), "workspace", "sentinel.txt")); err != nil {
		t.Fatalf("sentinel not under <engine>/workspace: %v", err)
	}
}
