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
	"encoding/json"
	"os/exec"
	"strings"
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
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed - skipping the bridge protocol test")
	}
	cmd := exec.Command(python, "server.py")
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
func TestStrixBridgeToolsRefuseUntilImplemented(t *testing.T) {
	c := startBridge(t)
	c.initialize()
	for _, name := range []string{"scan_start", "scan_status", "findings", "report", "cancel"} {
		res, rpcErr := c.call("tools/call", map[string]any{"name": name, "arguments": map[string]any{}})
		if rpcErr != "" {
			t.Fatalf("%s returned a protocol error instead of a tool result: %s", name, rpcErr)
		}
		var out struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		}
		if err := json.Unmarshal(res, &out); err != nil {
			t.Fatal(err)
		}
		if !out.IsError {
			t.Fatalf("%s answered without isError: %s", name, res)
		}
		if len(out.Content) == 0 || !strings.Contains(out.Content[0].Text, "not implemented") {
			t.Fatalf("%s said %v, want a not-implemented answer", name, out.Content)
		}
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
