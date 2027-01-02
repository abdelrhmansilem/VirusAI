package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/pty"
	"github.com/abdelrhmansilem/virusai/server/ptysession"
	"github.com/abdelrhmansilem/virusai/server/toolaudit"
	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

// --- fake shell ------------------------------------------------------------

type fakeShell struct {
	reads     chan []byte
	mu        sync.Mutex
	writes    []string
	resizes   [][2]int
	closed    bool
	closeOnce sync.Once
	response  string
	prompt    string
	echo      bool
}

func newFakeShell(response, prompt string) *fakeShell {
	return &fakeShell{
		reads: make(chan []byte, 256), response: response, prompt: prompt, echo: true,
	}
}

func (f *fakeShell) Read(p []byte) (int, error) {
	data, ok := <-f.reads
	if !ok {
		return 0, io.EOF
	}
	return copy(p, data), nil
}

func (f *fakeShell) Write(p []byte) (int, error) {
	f.mu.Lock()
	f.writes = append(f.writes, string(p))
	echo, resp, prompt := f.echo, f.response, f.prompt
	f.mu.Unlock()
	if echo {
		f.reads <- []byte("\r\n" + resp + "\r\n" + prompt)
	}
	return len(p), nil
}

func (f *fakeShell) Resize(cols, rows int) error {
	f.mu.Lock()
	f.resizes = append(f.resizes, [2]int{cols, rows})
	f.mu.Unlock()
	return nil
}

func (f *fakeShell) Close() error {
	f.closeOnce.Do(func() {
		f.mu.Lock()
		f.closed = true
		f.mu.Unlock()
		close(f.reads)
	})
	return nil
}

func (f *fakeShell) Emit(s string) {
	select {
	case f.reads <- []byte(s):
	default:
	}
}

func (f *fakeShell) Writes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.writes...)
}

func (f *fakeShell) Resizes() [][2]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][2]int(nil), f.resizes...)
}

// --- harness ---------------------------------------------------------------

type termHarness struct {
	root   string
	mgr    *ptysession.Manager
	deps   ptysession.Deps
	mu     sync.Mutex
	shells []*fakeShell
}

func newTermHarness(t *testing.T) *termHarness {
	t.Helper()
	h := &termHarness{root: t.TempDir()}
	h.mgr = ptysession.NewManagerWithStarter(8, func(spec pty.Spec) (pty.Session, error) {
		f := newFakeShell("PWD-OUTPUT", "PROMPT> ")
		h.mu.Lock()
		h.shells = append(h.shells, f)
		h.mu.Unlock()
		return f, nil
	})
	h.deps = ptysession.Deps{
		Manager: h.mgr,
		Resolve: func(_, rel string) (string, error) { return safeJoin(h.root, rel) },
		TaskID:  taskIDFromContext,
	}
	return h
}

func (h *termHarness) shell(i int) *fakeShell {
	h.mu.Lock()
	defer h.mu.Unlock()
	if i >= len(h.shells) {
		return nil
	}
	return h.shells[i]
}

func findTermTool(tools []actool.CoreTool, name string) actool.CoreTool {
	for _, t := range tools {
		if t.Name() == name {
			return t
		}
	}
	return nil
}

func termCtx(taskID int64) context.Context {
	return agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: taskID})
}

func callTerm(t *testing.T, tool actool.CoreTool, ctx context.Context, args map[string]any) (actool.Result, error) {
	t.Helper()
	b, _ := json.Marshal(args)
	return tool.Call(ctx, b, nil)
}

func callTermOK(t *testing.T, tool actool.CoreTool, ctx context.Context, args map[string]any) string {
	t.Helper()
	res, err := callTerm(t, tool, ctx, args)
	if err != nil || res.IsError {
		t.Fatalf("%s: res=%q err=%v", tool.Name(), res.Flatten(), err)
	}
	return res.Flatten()
}

func openSession(t *testing.T, h *termHarness, ctx context.Context) string {
	t.Helper()
	out := callTermOK(t, findTermTool(ptysession.Tools(h.deps), "term_open"), ctx, map[string]any{})
	var opened struct {
		Session string `json:"session"`
		Cwd     string `json:"cwd"`
		Actor   string `json:"actor"`
	}
	if err := json.Unmarshal([]byte(out), &opened); err != nil {
		t.Fatalf("term_open json: %v (%q)", err, out)
	}
	if opened.Session == "" {
		t.Fatalf("term_open returned no session: %q", out)
	}
	return opened.Session
}

// --- lifecycle -------------------------------------------------------------

func TestTermLifecycle(t *testing.T) {
	h := newTermHarness(t)
	ctx := termCtx(77)
	tools := ptysession.Tools(h.deps)

	// open: cwd is the resolved root, actor model
	openOut := callTermOK(t, findTermTool(tools, "term_open"), ctx, map[string]any{})
	var opened struct {
		Session string `json:"session"`
		Cwd     string `json:"cwd"`
		TaskID  string `json:"task_id"`
		Actor   string `json:"actor"`
	}
	_ = json.Unmarshal([]byte(openOut), &opened)
	if opened.Cwd != filepath.Clean(h.root) {
		t.Fatalf("term_open cwd=%q want root %q", opened.Cwd, h.root)
	}
	if opened.Actor != "model" || opened.TaskID != "77" {
		t.Fatalf("term_open attribution=%q/%q", opened.Actor, opened.TaskID)
	}

	// run: output comes back with an actor tag and the command was written
	runOut := callTermOK(t, findTermTool(tools, "term_run"), ctx, map[string]any{
		"session": opened.Session, "command": "pwd", "timeout": 2,
	})
	var run ptysession.ReadResult
	_ = json.Unmarshal([]byte(runOut), &run)
	joined := ""
	actors := map[string]bool{}
	for _, c := range run.Chunks {
		joined += c.Text
		actors[c.Actor] = true
	}
	if !strings.Contains(joined, "PWD-OUTPUT") {
		t.Fatalf("term_run output=%q", joined)
	}
	if !actors["model"] {
		t.Fatalf("term_run chunks missing model actor: %s", runOut)
	}
	if writes := h.shell(0).Writes(); len(writes) == 0 || !strings.Contains(writes[0], "pwd") {
		t.Fatalf("command not written to shell: %v", writes)
	}

	// read: only new output after the run cursor
	readOut := callTermOK(t, findTermTool(tools, "term_read"), ctx, map[string]any{
		"session": opened.Session, "since": run.NextSince,
	})
	var read ptysession.ReadResult
	_ = json.Unmarshal([]byte(readOut), &read)
	if len(read.Chunks) != 0 {
		t.Fatalf("term_read after cursor should be empty: %s", readOut)
	}

	// operator output is visible with its own tag
	h.shell(0).Emit("operator typed this")

	// resize
	callTermOK(t, findTermTool(tools, "term_resize"), ctx, map[string]any{
		"session": opened.Session, "cols": 132, "rows": 43,
	})
	rs := h.shell(0).Resizes()
	if len(rs) == 0 || rs[len(rs)-1] != [2]int{132, 43} {
		t.Fatalf("resize not applied: %v", rs)
	}

	// close: subsequent reads are refused
	callTermOK(t, findTermTool(tools, "term_close"), ctx, map[string]any{"session": opened.Session})
	res, _ := callTerm(t, findTermTool(tools, "term_read"), ctx, map[string]any{"session": opened.Session})
	if !res.IsError {
		t.Fatal("term_read on closed session should be an error")
	}
}

func TestTermReadSeesOperatorChunk(t *testing.T) {
	h := newTermHarness(t)
	ctx := termCtx(77)
	sid := openSession(t, h, ctx)
	// The pane writes input as actor "operator"; its output chunk is tagged.
	if err := h.mgr.Write(sid, "77", "operator cmd\r\n", "operator"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		res, err := h.mgr.Read(sid, "77", "0")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range res.Chunks {
			if c.Actor == "operator" && strings.Contains(c.Text, "PWD-OUTPUT") {
				found = true
			}
		}
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no operator-tagged chunk: %+v", res.Chunks)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// --- cwd resolution / refusal ---------------------------------------------

func TestTermOpenCwdInsideAndOutsideRoot(t *testing.T) {
	h := newTermHarness(t)
	ctx := termCtx(77)
	tool := findTermTool(ptysession.Tools(h.deps), "term_open")

	inside := filepath.Join(h.root, "sub")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	out := callTermOK(t, tool, ctx, map[string]any{"cwd": "sub"})
	var opened struct {
		Cwd string `json:"cwd"`
	}
	_ = json.Unmarshal([]byte(out), &opened)
	if opened.Cwd != inside {
		t.Fatalf("cwd=%q want %q", opened.Cwd, inside)
	}
	_ = h.mgr.Close(openSessionIDFromOut(t, out), "77")

	outside := t.TempDir()
	rel := "../" + filepath.Base(outside)
	res, err := tool.Call(ctx, json.RawMessage(termMustJSON(map[string]any{"cwd": rel})), nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), tools_fs.EscapeMessage) {
		t.Fatalf("escape cwd: res=%q err=%v want %q", res.Flatten(), err, tools_fs.EscapeMessage)
	}
}

func openSessionIDFromOut(t *testing.T, out string) string {
	t.Helper()
	var m struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	return m.Session
}

func termMustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// --- task scoping ----------------------------------------------------------

func TestTermTaskScoping(t *testing.T) {
	h := newTermHarness(t)
	owner, other := termCtx(77), termCtx(88)
	tools := ptysession.Tools(h.deps)
	sid := openSession(t, h, owner)

	cases := []struct {
		name string
		args map[string]any
	}{
		{"term_run", map[string]any{"session": sid, "command": "pwd"}},
		{"term_read", map[string]any{"session": sid}},
		{"term_resize", map[string]any{"session": sid, "cols": 80, "rows": 24}},
		{"term_close", map[string]any{"session": sid}},
	}
	for _, c := range cases {
		res, err := callTerm(t, findTermTool(tools, c.name), other, c.args)
		if err != nil || !res.IsError || !strings.Contains(res.Flatten(), "another task") {
			t.Fatalf("%s cross-task: res=%q err=%v", c.name, res.Flatten(), err)
		}
	}
	// The owner can still read it.
	callTermOK(t, findTermTool(tools, "term_read"), owner, map[string]any{"session": sid})
}

// --- output cap ------------------------------------------------------------

// termPumpDeadline bounds how long the output-cap test waits for the asynchronous
// pump. It is deliberately far above the work (70KB through an in-process
// channel): the test asserts a cap, not a speed, and a tight deadline turns a busy
// machine into a failure of the wrong thing.
const termPumpDeadline = 30 * time.Second

func TestTermOutputCap(t *testing.T) {
	h := newTermHarness(t)
	sess, err := h.mgr.Open("99", h.root, "model", pty.Spec{Command: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("x", 70<<10)
	for i := 0; i < len(big); i += 32 << 10 {
		end := i + 32<<10
		if end > len(big) {
			end = len(big)
		}
		h.shell(0).Emit(big[i:end])
	}
	// The pump is a goroutine: Emit hands the bytes to the fake shell's channel and
	// the session reads them asynchronously, so this waits on the condition that
	// matters (the buffer is full and truncated) rather than on a stopwatch. The
	// deadline is a hang guard, not a performance assertion: 70KB through an
	// in-process channel lands in milliseconds on an idle box, and the 3s this used
	// to allow went red whenever the suite ran under load. A red test that means
	// "the machine was busy" is a red test nobody can act on.
	deadline := time.Now().Add(termPumpDeadline)
	var res ptysession.ReadResult
	for {
		res, err = h.mgr.Read(sess.ID, "99", "0")
		if err != nil {
			t.Fatal(err)
		}
		// The condition is the truncation itself, not a byte count. Breaking on
		// `total >= 64<<10` was a race with the flag: the buffer can hold exactly
		// the cap with Truncated still false, because the flag is what the next
		// write past the cap sets - so the loop could stop one read too early and
		// then assert a flag the pump had not set yet (CI on ae338c1). Waiting for
		// the flag is the stronger condition, not a weaker one: if the pump never
		// truncates, this now fails with the counts instead of passing on them.
		if res.Truncated {
			break
		}
		if time.Now().After(deadline) {
			total := 0
			for _, c := range res.Chunks {
				total += len(c.Text)
			}
			t.Fatalf("output never truncated: total=%d chunks=%d (expected truncated=true for >64KB output)",
				total, len(res.Chunks))
		}
		time.Sleep(5 * time.Millisecond)
	}
	total := 0
	for _, c := range res.Chunks {
		total += len(c.Text)
	}
	if total > 64<<10 {
		t.Fatalf("cap exceeded: %d bytes", total)
	}
	if len(res.Chunks) == 0 || !strings.Contains(res.Chunks[0].Text, "x") {
		t.Fatalf("truncated result must still include a prefix: %+v", res.Chunks)
	}
}

// --- pane protocol compatibility ------------------------------------------

type recordSink struct {
	resizes [][2]int
	inputs  []string
	pongs   []int64
}

func (r *recordSink) Resize(c, rows int) { r.resizes = append(r.resizes, [2]int{c, rows}) }
func (r *recordSink) Input(d string)     { r.inputs = append(r.inputs, d) }
func (r *recordSink) Pong(t int64)       { r.pongs = append(r.pongs, t) }

func TestPaneProtocolCompatibility(t *testing.T) {
	sink := &recordSink{}
	frames := []string{
		`{"type":"resize","cols":120,"rows":30}`,
		`{"type":"input","data":"pwd\r\n"}`,
		`{"type":"ping"}`,
	}
	for _, f := range frames {
		if !applyPTYControl([]byte(f), sink) {
			t.Fatalf("control frame not handled: %s", f)
		}
	}
	if len(sink.resizes) != 1 || sink.resizes[0] != [2]int{120, 30} {
		t.Fatalf("resize shape changed: %v", sink.resizes)
	}
	if len(sink.inputs) != 1 || sink.inputs[0] != "pwd\r\n" {
		t.Fatalf("input shape changed: %q", sink.inputs)
	}
	if len(sink.pongs) != 1 || sink.pongs[0] <= 0 {
		t.Fatalf("ping/pong shape changed: %v", sink.pongs)
	}
	// unknown and malformed frames are ignored, as before
	if applyPTYControl([]byte(`{"type":"bogus"}`), sink) || applyPTYControl([]byte(`not json`), sink) {
		t.Fatal("unknown/malformed frame must be ignored")
	}

	// wire shapes marshal identically
	b, _ := json.Marshal(ptyControl{Type: "resize", Cols: 120, Rows: 30})
	if string(b) != `{"type":"resize","cols":120,"rows":30}` {
		t.Fatalf("resize wire shape changed: %s", b)
	}
	b, _ = json.Marshal(ptyControl{Type: "input", Data: "x"})
	if string(b) != `{"type":"input","data":"x"}` {
		t.Fatalf("input wire shape changed: %s", b)
	}

	// binary output frames carry the exact bytes and are tagged operator
	h := newTermHarness(t)
	sess, err := h.mgr.Open("", h.root, "operator", pty.Spec{Command: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	out, unsub, err := h.mgr.Subscribe(sess.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	defer unsub()
	payload := "raw shell bytes \x00\xff"
	h.shell(0).Emit(payload)
	select {
	case got := <-out:
		if string(got) != payload {
			t.Fatalf("binary frame changed: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no binary frame delivered")
	}
	res, _ := h.mgr.Read(sess.ID, "", "0")
	if len(res.Chunks) == 0 || res.Chunks[0].Actor != "operator" {
		t.Fatalf("operator tag missing: %+v", res.Chunks)
	}

	// profile query shape unchanged
	w := httptest.NewRecorder()
	(&Server{}).ptyProfiles(w, httptest.NewRequest("GET", "/api/pty/profiles", nil))
	var body struct {
		Profiles []struct {
			ID string `json:"id"`
		} `json:"profiles"`
		OS string `json:"os"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.OS != runtime.GOOS || len(body.Profiles) == 0 {
		t.Fatalf("profiles shape changed: %s", w.Body.String())
	}
}

// --- audit -----------------------------------------------------------------

type termAuditSink struct {
	mu      sync.Mutex
	records []toolaudit.Record
}

func (s *termAuditSink) WriteAudit(_ context.Context, rec toolaudit.Record) error {
	s.mu.Lock()
	s.records = append(s.records, rec)
	s.mu.Unlock()
	return nil
}

func TestTermAuditOneRowPerCall(t *testing.T) {
	h := newTermHarness(t)
	ctx := termCtx(77)
	sink := &termAuditSink{}
	audit := toolaudit.Deps{Actor: "model", TaskID: taskIDFromContext, Writer: sink}
	tools := make([]actool.CoreTool, 0, 5)
	for _, base := range ptysession.Tools(h.deps) {
		tools = append(tools, toolaudit.Wrap(base, audit))
	}
	call := func(name string, args map[string]any) string {
		t.Helper()
		return callTermOK(t, findTermTool(tools, name), ctx, args)
	}
	sid := openSessionIDFromOut(t, call("term_open", map[string]any{}))
	call("term_run", map[string]any{"session": sid, "command": "pwd"})
	call("term_read", map[string]any{"session": sid})
	call("term_resize", map[string]any{"session": sid, "cols": 80, "rows": 24})
	call("term_close", map[string]any{"session": sid})

	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.records) != 5 {
		t.Fatalf("audit rows=%d want 5 (one per call)", len(sink.records))
	}
	want := map[string]bool{"term_open": true, "term_run": true, "term_read": true, "term_resize": true, "term_close": true}
	for _, rec := range sink.records {
		delete(want, rec.Tool)
		if rec.Actor != "model" || rec.TaskID != "77" || rec.Outcome != "success" {
			t.Fatalf("audit record = %+v", rec)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing audit rows for: %v", want)
	}
}

// --- registration ----------------------------------------------------------

func TestTermToolsRegisteredAndSeededNames(t *testing.T) {
	// termTools() builds without touching the DB (writer is lazy), so we can
	// assert the exact registered names here.
	s := &Server{}
	tools := s.termTools()
	want := []string{"term_open", "term_run", "term_read", "term_resize", "term_close"}
	for _, name := range want {
		if findTermTool(tools, name) == nil {
			t.Fatalf("%s not registered in termTools()", name)
		}
	}
	if len(tools) != len(want) {
		t.Fatalf("termTools count=%d want %d", len(tools), len(want))
	}
}
