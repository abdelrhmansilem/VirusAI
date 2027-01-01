package strix

// 021 T015: the bridge surface, tested through the same protocol the product
// uses. The test spawns `server.py` and speaks JSON-RPC to it over stdin/stdout,
// which is what the MCP registry in this repo does - so this is not a test of a
// helper, it is a test of the thing that will be registered.
//
// Skipped when python3 is absent rather than failing: the bridge is a python
// process and a machine without python3 cannot run it at all.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type rpcClient struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  *bufio.Writer
	stdout *bufio.Scanner
	nextID int
}

func startBridge(t *testing.T) *rpcClient {
	t.Helper()
	return startBridgeEnv(t, nil)
}

// startBridgeEnv spawns the bridge with extra environment (or with
// STRIX_BRIDGE_RUN_ROOT removed when env is non-nil and lacks it).
func startBridgeEnv(t *testing.T, env map[string]string) *rpcClient {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed - skipping the bridge protocol test")
	}
	cmd := exec.Command(python, "server.py")
	if env != nil {
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "STRIX_BRIDGE_RUN_ROOT=") {
				continue
			}
			cmd.Env = append(cmd.Env, kv)
		}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	return &rpcClient{t: t, cmd: cmd, stdin: bufio.NewWriter(in), stdout: sc}
}

// call sends one request and returns its result, or its error message.
func (c *rpcClient) call(method string, params any) (json.RawMessage, string) {
	c.t.Helper()
	c.nextID++
	req := map[string]any{"jsonrpc": "2.0", "id": c.nextID, "method": method, "params": params}
	line, err := json.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.stdin.Write(append(line, '\n')); err != nil {
		c.t.Fatal(err)
	}
	if err := c.stdin.Flush(); err != nil {
		c.t.Fatal(err)
	}
	if !c.stdout.Scan() {
		c.t.Fatalf("%s: no response (bridge exited?)", method)
	}
	var resp struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(c.stdout.Bytes(), &resp); err != nil {
		c.t.Fatalf("%s: unparseable response %q: %v", method, c.stdout.Text(), err)
	}
	if resp.ID != c.nextID {
		c.t.Fatalf("%s: response id = %d, want %d", method, resp.ID, c.nextID)
	}
	if resp.Error != nil {
		return nil, resp.Error.Message
	}
	return resp.Result, ""
}

func (c *rpcClient) notify(method string) {
	c.t.Helper()
	line, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method})
	_, _ = c.stdin.Write(append(line, '\n'))
	_ = c.stdin.Flush()
}

func (c *rpcClient) initialize() {
	c.t.Helper()
	res, rpcErr := c.call("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "virusai-test", "version": "0"},
	})
	if rpcErr != "" {
		c.t.Fatalf("initialize failed: %s", rpcErr)
	}
	var info struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(res, &info); err != nil {
		c.t.Fatal(err)
	}
	if info.ProtocolVersion == "" || info.ServerInfo.Name != "strix-bridge" {
		c.t.Fatalf("handshake = %+v, want a strix-bridge server with a protocol version", info)
	}
	c.notify("notifications/initialized")
}

// The five names are FR-003. A sixth tool is a defect, and a missing one is a
// broken promise, so the assertion is on the exact list.
func TestStrixBridgeExposesExactlyFiveTools(t *testing.T) {
	c := startBridge(t)
	c.initialize()
	res, rpcErr := c.call("tools/list", map[string]any{})
	if rpcErr != "" {
		t.Fatalf("tools/list failed: %s", rpcErr)
	}
	var listing struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(res, &listing); err != nil {
		t.Fatal(err)
	}
	want := []string{"scan_start", "scan_status", "findings", "report", "cancel"}
	got := make([]string, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		got = append(got, tool.Name)
	}
	if len(got) != len(want) {
		t.Fatalf("%d tools listed, want %d: %v", len(got), len(want), got)
	}
	for i, name := range want {
		got := listing.Tools[i]
		if got.Name != name {
			t.Fatalf("tool %d = %q, want %q", i, got.Name, name)
		}
		if got.Description == "" {
			t.Fatalf("%s has no description", name)
		}
		if got.InputSchema["type"] != "object" {
			t.Fatalf("%s inputSchema is not an object schema: %v", name, got.InputSchema)
		}
	}
}

// scan_start must carry the scope assertion (FR-004), so the schema says so and
// a caller reading the tool list learns it before calling.
func TestStrixBridgeScanStartRequiresScopeAssertion(t *testing.T) {
	c := startBridge(t)
	c.initialize()
	res, _ := c.call("tools/list", map[string]any{})
	var listing struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Required   []string       `json:"required"`
				Properties map[string]any `json:"properties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(res, &listing); err != nil {
		t.Fatal(err)
	}
	for _, tool := range listing.Tools {
		if tool.Name != "scan_start" {
			continue
		}
		required := strings.Join(tool.InputSchema.Required, ",")
		if !strings.Contains(required, "scope_assertion") || !strings.Contains(required, "targets") {
			t.Fatalf("scan_start required = %q, want targets and scope_assertion", required)
		}
		return
	}
	t.Fatal("scan_start is not in the tool list")
}

// Nothing runs yet: every tool answers that it is not implemented, with
// isError set, so a caller cannot mistake a stub for a scan.
// 021 T021-T026: the two report tools read the run directory and answer with
// what is in it. They are the bridge half of the importer: mapping and hashing
// happen here, and the candidate rows are created by server/strix_importer.go.
func TestStrixBridgeFindingsMapsTheReport(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", map[string]any{"status": "completed"}, nil)
	writeJSON(t, filepath.Join(dir, "vulnerabilities.json"), map[string]any{
		"vulnerabilities": []map[string]any{{
			"id":                         "STRIX-0001",
			"title":                      "SQL injection in /login",
			"description":                "The parameter reaches the query unsanitised.",
			"impact":                     "Authentication bypass.",
			"target":                     "https://lab.example.test",
			"technical_analysis":         "Concatenated into the query.",
			"poc_description":            "Send a quote.",
			"poc_script_code":            "curl -d \"username=' OR 1=1--\"",
			"remediation_steps":          "Parameterise the query.",
			"evidence":                   "Response 200 with the dashboard.",
			"assumptions":                "The lab database is reachable.",
			"counterevidence":            "A WAF would block it.",
			"confidence":                 "observed",
			"severity_change_conditions": "A blocking WAF lowers it.",
			"fix_effort":                 "low",
			"cvss_score":                 9.8,
			"cvss_breakdown":             map[string]any{"AV": "N", "AC": "L", "PR": "N", "UI": "N", "S": "U", "C": "H", "I": "H", "A": "N"},
		}},
	})

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("findings", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("findings refused a finished run: %s", text)
	}
	var got struct {
		ScanID  string           `json:"scan_id"`
		Records []map[string]any `json:"records"`
		Counts  struct {
			JSON       int `json:"json"`
			SARIF      int `json:"sarif"`
			Merged     int `json:"merged"`
			Incomplete int `json:"incomplete"`
		} `json:"counts"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	if len(got.Records) != 1 || got.Counts.Merged != 1 {
		t.Fatalf("records = %v, counts = %+v, want one mapped record", got.Records, got.Counts)
	}
	record := got.Records[0]
	if record["external_key"] != "STRIX-0001" {
		t.Fatalf("external_key = %v, want the engine's id", record["external_key"])
	}
	if record["incomplete_import"] != false || got.Counts.Incomplete != 0 {
		t.Fatalf("a complete report was marked incomplete: %v", record)
	}
	// FR-010: the engine's score is not carried forward. The breakdown is, and
	// the score is recomputed on the Go side from it.
	for _, name := range []string{"score", "cvss_score"} {
		if _, ok := record[name]; ok {
			t.Fatalf("the record carries %q from the engine: %v", name, record)
		}
	}
	if breakdown, _ := record["cvss_breakdown"].(map[string]any); len(breakdown) != 8 {
		t.Fatalf("cvss_breakdown = %v, want the eight metrics", record["cvss_breakdown"])
	}
}

func TestStrixBridgeFindingsMarksAnIncompleteReport(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", map[string]any{"status": "completed"}, nil)
	writeJSON(t, filepath.Join(dir, "vulnerabilities.json"), map[string]any{
		"vulnerabilities": []map[string]any{{"id": "STRIX-0002", "title": "Open redirect"}},
	})

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("findings", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("findings refused a run with a report: %s", text)
	}
	var got struct {
		Records []struct {
			Incomplete bool     `json:"incomplete_import"`
			Note       string   `json:"note"`
			Missing    []string `json:"missing_fields"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	if len(got.Records) != 1 || !got.Records[0].Incomplete {
		t.Fatalf("records = %v, want one incomplete record", got.Records)
	}
	if !strings.Contains(got.Records[0].Note, "incomplete_import") {
		t.Fatalf("note = %q, want an incomplete_import note", got.Records[0].Note)
	}
	if len(got.Records[0].Missing) == 0 {
		t.Fatal("an incomplete record named no missing fields")
	}
}

// "No findings" and "nothing to read yet" are different answers, so a run with
// no report is refused rather than answered with an empty list.
func TestStrixBridgeFindingsRefusesWithoutAReport(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "running"}, nil)

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("findings", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("findings answered for a run with no report: %s", text)
	}
	if !strings.Contains(text, "no report yet") {
		t.Fatalf("refusal = %q, want it to say there is no report yet", text)
	}
}

func TestStrixBridgeReportHashesArtifacts(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", map[string]any{"status": "completed"}, nil)
	writeJSON(t, filepath.Join(dir, "vulnerabilities.json"), []map[string]any{{"id": "STRIX-0001"}})
	if err := os.WriteFile(filepath.Join(dir, "penetration_test_report.md"), []byte("# Report\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("report", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("report refused a finished run: %s", text)
	}
	var got struct {
		Artifacts []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
			Size   int64  `json:"size"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	// run.json is on the artifact list too, and runDir wrote it.
	if len(got.Artifacts) != 3 {
		t.Fatalf("artifacts = %v, want vulnerabilities.json, run.json and the report", got.Artifacts)
	}
	byPath := map[string]int64{}
	for _, a := range got.Artifacts {
		if len(a.SHA256) != 64 {
			t.Fatalf("artifact %q has no sha256: %+v", a.Path, a)
		}
		byPath[a.Path] = a.Size
	}
	if byPath["penetration_test_report.md"] != int64(len("# Report\n")) {
		t.Fatalf("report size = %d, want %d", byPath["penetration_test_report.md"], len("# Report\n"))
	}
}

func TestStrixBridgeReportRefusesWithoutArtifacts(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", nil, nil)

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("report", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("report answered for an empty run directory: %s", text)
	}
	if !strings.Contains(text, "no report files yet") {
		t.Fatalf("refusal = %q, want it to say there are no report files", text)
	}
}

// A name outside the five is refused by the protocol, not answered by a handler
// that happens to exist: this is the list being the contract.
func TestStrixBridgeUnknownToolAndMethod(t *testing.T) {
	c := startBridge(t)
	c.initialize()
	if _, rpcErr := c.call("tools/call", map[string]any{"name": "scan_everything", "arguments": map[string]any{}}); !strings.Contains(rpcErr, "unknown tool") {
		t.Fatalf("unknown tool error = %q, want an unknown-tool refusal", rpcErr)
	}
	if _, rpcErr := c.call("resources/list", map[string]any{}); !strings.Contains(rpcErr, "method not found") {
		t.Fatalf("unknown method error = %q, want method not found", rpcErr)
	}
	// Arguments that are not an object are refused too, rather than coerced.
	if _, rpcErr := c.call("tools/call", map[string]any{"name": "scan_start", "arguments": "nope"}); !strings.Contains(rpcErr, "arguments") {
		t.Fatalf("bad arguments error = %q, want an arguments refusal", rpcErr)
	}
}

// A notification gets no reply, and the server keeps serving afterwards: a
// bridge that answered notifications would desynchronise the client's ids.
func TestStrixBridgeIgnoresNotifications(t *testing.T) {
	c := startBridge(t)
	c.initialize()
	c.notify("notifications/cancelled")
	res, rpcErr := c.call("tools/list", map[string]any{})
	if rpcErr != "" {
		t.Fatalf("tools/list after a notification failed: %s", rpcErr)
	}
	if !strings.Contains(string(res), "scan_start") {
		t.Fatalf("tools/list after a notification returned %s", res)
	}
}

// --- scan_status (021 T016) -------------------------------------------------
//
// The run directory is the bridge's input, so the tests build one on disk and
// check what the bridge reports from it - and that it changed nothing while
// reading.

// callTool runs one tool and returns its text payload plus the isError flag.
func (c *rpcClient) callTool(name string, arguments map[string]any) (string, bool) {
	c.t.Helper()
	res, rpcErr := c.call("tools/call", map[string]any{"name": name, "arguments": arguments})
	if rpcErr != "" {
		c.t.Fatalf("%s returned a protocol error: %s", name, rpcErr)
	}
	var out struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		c.t.Fatalf("%s: unparseable result %s: %v", name, res, err)
	}
	if len(out.Content) == 0 {
		c.t.Fatalf("%s returned no content", name)
	}
	return out.Content[0].Text, out.IsError
}

// runDir writes one scan directory: <root>/<id>/run.json and .state/agents.json.
func runDir(t *testing.T, root, id string, run, agents any) string {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(filepath.Join(dir, ".state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if run != nil {
		writeJSON(t, filepath.Join(dir, "run.json"), run)
	}
	if agents != nil {
		writeJSON(t, filepath.Join(dir, ".state", "agents.json"), agents)
	}
	return dir
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStrixBridgeScanStatusReadsTheRunDirectory(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1",
		map[string]any{"status": "running", "run_id": "r-9", "started_at": "2027-01-01T19:00:00Z"},
		[]map[string]any{{"name": "recon", "state": "active"}})

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused a real run directory: %s", text)
	}
	var got struct {
		ScanID string         `json:"scan_id"`
		State  string         `json:"state"`
		Run    map[string]any `json:"run"`
		Agents []map[string]any
		Files  []struct {
			Name   string `json:"name"`
			Bytes  int    `json:"bytes"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	if got.ScanID != "scan-1" || got.State != "running" {
		t.Fatalf("status = %q/%q, want scan-1/running", got.ScanID, got.State)
	}
	// The run and agents files are passed through, not reinterpreted: their shape
	// is Strix's, and a bridge that remapped them would be inventing a schema.
	if got.Run["run_id"] != "r-9" {
		t.Fatalf("run.json was not passed through: %v", got.Run)
	}
	if len(got.Agents) != 1 || got.Agents[0]["name"] != "recon" {
		t.Fatalf("agents.json was not passed through: %v", got.Agents)
	}
	if len(got.Files) != 2 {
		t.Fatalf("files = %v, want run.json and .state/agents.json", got.Files)
	}
	for _, f := range got.Files {
		if f.Bytes == 0 || len(f.SHA256) != 64 {
			t.Fatalf("file %q has no size or hash: %+v", f.Name, f)
		}
	}
	if len(got.Notes) != 0 {
		t.Fatalf("notes = %v, want none for a clean run directory", got.Notes)
	}
}

// FR-008 is "without modifying them": the test hashes and times both files and
// the directory listing around the call, so a write would show up even if the
// content happened to come back the same.
func TestStrixBridgeScanStatusChangesNothing(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", map[string]any{"status": "completed"}, []map[string]any{{"name": "recon"}})

	before := snapshot(t, dir)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	if text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"}); isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	after := snapshot(t, dir)
	if before != after {
		t.Fatalf("the run directory changed while being read:\nbefore %s\nafter  %s", before, after)
	}
}

// snapshot is the directory's identity: every file's name, size, mtime and hash.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if info.IsDir() {
			b.WriteString(rel + "/\n")
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		b.WriteString(rel + " " + info.ModTime().UTC().Format("2006-01-02T15:04:05.000000000Z") + " " + hex.EncodeToString(sum[:]) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A scan id names a directory, so it is treated as untrusted input.
func TestStrixBridgeScanStatusRefusesTraversal(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "running"}, nil)
	// A directory outside the root that a bad id would like to reach.
	outside := t.TempDir()
	writeJSON(t, filepath.Join(outside, "run.json"), map[string]any{"status": "leaked"})

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	for _, id := range []string{"..", "../" + filepath.Base(outside), "scan-1/../..", "/etc", ".hidden", "a/b", "", "scan 1", strings.Repeat("a", 65)} {
		text, isErr := c.callTool("scan_status", map[string]any{"scan_id": id})
		if !isErr {
			t.Fatalf("scan id %q was accepted: %s", id, text)
		}
		if !strings.Contains(text, "invalid scan id") && !strings.Contains(text, "no such scan") {
			t.Fatalf("scan id %q was refused for an unclear reason: %s", id, text)
		}
		if strings.Contains(text, "leaked") {
			t.Fatalf("scan id %q read a file outside the run root: %s", id, text)
		}
	}
}

// A symlink inside the root that points outside it is the same escape with a
// legal-looking name, so the resolved path is what has to stay inside.
func TestStrixBridgeScanStatusRefusesSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeJSON(t, filepath.Join(outside, "run.json"), map[string]any{"status": "leaked"})
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "link"})
	if !isErr {
		t.Fatalf("a symlinked run directory was read: %s", text)
	}
	if strings.Contains(text, "leaked") {
		t.Fatalf("the symlink read outside the run root: %s", text)
	}
}

// No run.json yet is a real state, not an error: the scan has not started.
func TestStrixBridgeScanStatusQueuedWithoutRunJSON(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", nil, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("an empty run directory was refused: %s", text)
	}
	var got struct {
		State string   `json:"state"`
		Run   any      `json:"run"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if got.State != "queued" || got.Run != nil {
		t.Fatalf("state = %q run = %v, want queued and no run", got.State, got.Run)
	}
	if len(got.Notes) == 0 {
		t.Fatal("the reading of an absent run.json was not explained in notes")
	}
}

// A half-written or corrupt run.json is reported, not crashed on: the bridge
// stays alive to answer the next call.
func TestStrixBridgeScanStatusBadJSON(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", nil, nil)
	if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{"status": "run`), 0o644); err != nil {
		t.Fatal(err)
	}
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr || !strings.Contains(text, "not valid JSON") {
		t.Fatalf("bad JSON = %q/%v, want a JSON refusal", text, isErr)
	}
	// Still serving: the next call answers normally.
	if _, isErr := c.callTool("scan_status", map[string]any{"scan_id": "nope"}); !isErr {
		t.Fatal("the bridge stopped refusing after a bad file")
	}
}

// No configured run root is a refusal, not a guess at a home directory.
func TestStrixBridgeScanStatusNeedsRunRoot(t *testing.T) {
	c := startBridgeEnv(t, map[string]string{})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr || !strings.Contains(text, "STRIX_BRIDGE_RUN_ROOT") {
		t.Fatalf("missing run root = %q/%v, want a refusal naming the variable", text, isErr)
	}
}

// An oversized run.json is refused rather than read into memory: a status call
// must not be the thing that takes the bridge down.
func TestStrixBridgeScanStatusRefusesOversizedFile(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", nil, nil)
	big := make([]byte, 8*1024*1024+1)
	for i := range big {
		big[i] = ' '
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr || !strings.Contains(text, "over the") {
		t.Fatalf("oversized run.json = %q/%v, want a size refusal", text, isErr)
	}
}

// A state outside the five the spec names is reported as written, with a note:
// the bridge does not silently map an unknown state onto a known one.
func TestStrixBridgeScanStatusUnknownState(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "exploded"}, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("an unknown state was refused instead of reported: %s", text)
	}
	var got struct {
		State string   `json:"state"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if got.State != "exploded" {
		t.Fatalf("state = %q, want the file's own word", got.State)
	}
	if len(got.Notes) == 0 || !strings.Contains(strings.Join(got.Notes, " "), "unknown state") {
		t.Fatalf("notes = %v, want the unknown state named", got.Notes)
	}
}

// A run directory can be real while the files inside it are symlinks to
// anywhere on the machine. The directory check does not cover that, so each file
// is opened without following a symlink - these are the tests that hold it.
func TestStrixBridgeScanStatusRefusesSymlinkedRunJSON(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "run.json")
	writeJSON(t, secret, map[string]any{"status": "leaked", "note": "outside-the-root"})

	dir := runDir(t, root, "scan-1", nil, nil)
	if err := os.Symlink(secret, filepath.Join(dir, "run.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("a symlinked run.json was followed: %s", text)
	}
	if strings.Contains(text, "outside-the-root") || strings.Contains(text, "leaked") {
		t.Fatalf("the response carried content from outside the run root: %s", text)
	}
}

// The same escape one directory up: .state is a symlink to a directory outside
// the run root, and agents.json inside it is a real file.
func TestStrixBridgeScanStatusRefusesSymlinkedStateDir(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeJSON(t, filepath.Join(outside, "agents.json"), []map[string]any{{"name": "outside-the-root"}})

	// Built by hand: runDir would create a real .state, and this test needs it to
	// be the symlink.
	dir := filepath.Join(root, "scan-1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(dir, "run.json"), map[string]any{"status": "running"})
	if err := os.Symlink(outside, filepath.Join(dir, ".state")); err != nil {
		t.Fatalf("creating the .state symlink: %v", err)
	}

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("a symlinked .state directory was followed: %s", text)
	}
	if strings.Contains(text, "outside-the-root") {
		t.Fatalf("the response carried content from outside the run root: %s", text)
	}
}

// And the file itself: .state is real, agents.json inside it is the symlink.
func TestStrixBridgeScanStatusRefusesSymlinkedAgentsFile(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "agents.json")
	writeJSON(t, secret, []map[string]any{{"name": "outside-the-root"}})

	dir := runDir(t, root, "scan-1", map[string]any{"status": "running"}, nil)
	if err := os.MkdirAll(filepath.Join(dir, ".state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, ".state", "agents.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("a symlinked agents.json was followed: %s", text)
	}
	if strings.Contains(text, "outside-the-root") {
		t.Fatalf("the response carried content from outside the run root: %s", text)
	}
}

// A symlink is refused even when it points inside the run root: the rule is "no
// symlink", which needs no judgement about where it goes.
func TestStrixBridgeScanStatusRefusesAnySymlink(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", nil, nil)
	inside := filepath.Join(dir, "real.json")
	writeJSON(t, inside, map[string]any{"status": "running"})
	if err := os.Symlink(inside, filepath.Join(dir, "run.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("a symlink inside the run root was followed: %s", text)
	}
	if !strings.Contains(text, "cannot be opened inside the scan directory") {
		t.Fatalf("refusal = %q, want it to say the file cannot be opened there", text)
	}
}

// A file that is not a regular file is refused before it is read: a FIFO would
// block the bridge forever, and /dev/zero would fill memory.
func TestStrixBridgeScanStatusRefusesNonRegularFile(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", nil, nil)
	fifo := filepath.Join(dir, "run.json")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if !isErr || !strings.Contains(text, "not a regular file") {
		t.Fatalf("a FIFO = %q/%v, want a not-a-regular-file refusal", text, isErr)
	}
}

// --- cancel (021 T017) ------------------------------------------------------
//
// The bridge starts no processes yet, so the only thing cancel can honestly do
// is refuse. What these tests hold is the rule the stop will inherit: a cancel
// never stops a process it cannot prove it started.

func TestStrixBridgeCancelRefusesUnownedScans(t *testing.T) {
	root := t.TempDir()
	// A run directory that looks exactly like a scan, but which this bridge did
	// not start: a pid or a directory is not proof of ownership.
	runDir(t, root, "scan-1", map[string]any{"status": "running", "pid": 4242}, nil)

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"})
	if !isErr {
		t.Fatalf("cancel accepted a scan it did not start: %s", text)
	}
	if !strings.Contains(text, "not started by this bridge") {
		t.Fatalf("refusal = %q, want it to say the scan is not ours", text)
	}
}

// The run directory is not touched by a refused cancel, and no audit file is
// invented for a stop that did not happen.
func TestStrixBridgeCancelWritesNothing(t *testing.T) {
	root := t.TempDir()
	dir := runDir(t, root, "scan-1", map[string]any{"status": "running", "pid": 4242}, nil)
	before := snapshot(t, dir)

	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	if text, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"}); !isErr {
		t.Fatalf("cancel accepted an unowned scan: %s", text)
	}
	if after := snapshot(t, dir); after != before {
		t.Fatalf("a refused cancel changed the run directory:\nbefore %s\nafter  %s", before, after)
	}
}

// The id is validated here too: cancel is the tool that stops things, so it must
// not be the one that resolves a path from an unchecked string.
func TestStrixBridgeCancelRefusesBadIDs(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "running"}, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	for _, id := range []string{"", "..", "../x", "a/b", ".hidden", strings.Repeat("a", 65)} {
		text, isErr := c.callTool("cancel", map[string]any{"scan_id": id})
		if !isErr || !strings.Contains(text, "invalid scan id") {
			t.Fatalf("scan id %q = %q/%v, want an invalid-id refusal", id, text, isErr)
		}
	}
}

// --- orphan detection (021 T018, read-only half) -----------------------------
//
// A run.json that says "running" with a pid that is gone is an orphan, and a
// live pid this bridge did not start is reported and never touched. Both are
// answered from the status read; neither is acted on.

func TestStrixBridgeScanStatusReportsAnOrphan(t *testing.T) {
	// A pid that has certainly existed and is certainly gone.
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Skipf("cannot run true: %v", err)
	}
	deadPID := dead.Process.Pid

	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "running", "pid": deadPID}, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	var got struct {
		Process struct {
			PID   int  `json:"pid"`
			Alive bool `json:"alive"`
			Owned bool `json:"owned"`
		} `json:"process"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if got.Process.PID != deadPID || got.Process.Alive || got.Process.Owned {
		t.Fatalf("process = %+v, want pid %d dead and unowned", got.Process, deadPID)
	}
	if !strings.Contains(strings.Join(got.Notes, " "), "orphaned") {
		t.Fatalf("notes = %v, want the orphan named", got.Notes)
	}
}

// A live pid is not ours just because it is written in run.json: it is reported
// as unowned, and the status read does not touch it.
func TestStrixBridgeScanStatusReportsALiveUnownedPID(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "running", "pid": os.Getpid()}, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	var got struct {
		Process struct {
			Alive bool `json:"alive"`
			Owned bool `json:"owned"`
		} `json:"process"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Process.Alive || got.Process.Owned {
		t.Fatalf("process = %+v, want alive and unowned", got.Process)
	}
	if !strings.Contains(strings.Join(got.Notes, " "), "did not start it") {
		t.Fatalf("notes = %v, want the unowned process named", got.Notes)
	}
}

// A finished scan with a dead pid is finished, not orphaned: the note must not
// fire for a scan that ended.
func TestStrixBridgeScanStatusNoOrphanNoteForFinishedScan(t *testing.T) {
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Skipf("cannot run true: %v", err)
	}
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "completed", "pid": dead.Process.Pid}, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	if strings.Contains(text, "orphaned") {
		t.Fatalf("a completed scan was called orphaned: %s", text)
	}
}

// A pid field that is not a positive integer is ignored, not coerced: the file
// is untrusted input like everything else in the run directory.
func TestStrixBridgeScanStatusIgnoresBadPID(t *testing.T) {
	root := t.TempDir()
	runDir(t, root, "scan-1", map[string]any{"status": "running", "pid": "1234"}, nil)
	c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
	c.initialize()
	text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("scan_status refused: %s", text)
	}
	var got struct {
		Process any `json:"process"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if got.Process != nil {
		t.Fatalf("process = %v, want null for a non-integer pid", got.Process)
	}
}

// A pid of zero or below is not a pid: it must not reach the report, because
// then an impossible number could make the tool claim a scan is orphaned.
func TestStrixBridgeScanStatusIgnoresNonPositivePID(t *testing.T) {
	root := t.TempDir()
	for _, pid := range []int{0, -5} {
		runDir(t, root, "scan-1", map[string]any{"status": "running", "pid": pid}, nil)
		c := startBridgeEnv(t, map[string]string{"STRIX_BRIDGE_RUN_ROOT": root})
		c.initialize()
		text, isErr := c.callTool("scan_status", map[string]any{"scan_id": "scan-1"})
		if isErr {
			t.Fatalf("pid %d: scan_status refused: %s", pid, text)
		}
		var got struct {
			Process any      `json:"process"`
			Notes   []string `json:"notes"`
		}
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatal(err)
		}
		if got.Process != nil {
			t.Fatalf("pid %d was reported as %v, want null", pid, got.Process)
		}
		if strings.Contains(strings.Join(got.Notes, " "), "orphaned") {
			t.Fatalf("pid %d produced an orphan claim: %v", pid, got.Notes)
		}
		c.cmd.Process.Kill()
	}
}
