package agent

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/egress"
	"github.com/abdelrhmansilem/virusai/intercept"
)

// TestWebFetchStampsTaskFromContextScope proves FR-A production wiring on the
// WebFetch path (SC-002): a task ID carried by the run's target scope is stamped
// into the proxy URL by the same withWebFetch function the task agents use, and
// Go's http.Transport surfaces that userinfo as Proxy-Authorization. The test
// injects no task header: the marker originates in the run context.
func TestWebFetchStampsTaskFromContextScope(t *testing.T) {
	pinNoiseOff(t)

	var mu sync.Mutex
	var gotAuth, gotURL string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Proxy-Authorization")
		gotURL = r.URL.String()
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>ok</body></html>")
	}))
	defer proxy.Close()

	ctx := intercept.WithTargetScope(t.Context(), intercept.TargetScope{TaskID: "task-42"})
	// Non-empty caCert switches capture on; norma tolerates a missing CA file.
	tools := withWebFetch(ctx, nil, proxy.URL, "/nonexistent-ca.pem")
	if len(tools) == 0 {
		t.Fatal("withWebFetch returned no tool")
	}
	if _, err := tools[0].Call(ctx, json.RawMessage(fetchInputJSON("http://target.example/page")), &actool.ToolContext{}); err != nil {
		t.Fatalf("WebFetch through proxy: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(egress.PaceUser+":task-42"))
	if gotAuth != want {
		t.Fatalf("proxy saw Proxy-Authorization %q, want %q (request %q)", gotAuth, want, gotURL)
	}
	if got := egress.TaskIDFromProxyAuthorization(gotAuth); got != "task-42" {
		t.Fatalf("task ID decoded from WebFetch marker = %q, want task-42", got)
	}
}

// TestWebFetchLiveScopeGate is the live e2e half of SC-002/FR-A. When the
// VIRUSAI_FRA_* env vars are set it drives the real withWebFetch from a
// task-scoped context through the isolated engine's recording proxy and asserts
// per-task ALLOW/DENY. The task ID comes from the run context (production
// wiring), never from a header the test sets. It skips in a normal test run.
func TestWebFetchLiveScopeGate(t *testing.T) {
	proxy := os.Getenv("VIRUSAI_FRA_PROXY")
	ca := os.Getenv("VIRUSAI_FRA_CA")
	hostA := os.Getenv("VIRUSAI_FRA_HOST_A")
	hostB := os.Getenv("VIRUSAI_FRA_HOST_B")
	taskA := os.Getenv("VIRUSAI_FRA_TASK_A")
	taskB := os.Getenv("VIRUSAI_FRA_TASK_B")
	if proxy == "" || ca == "" || hostA == "" || hostB == "" || taskA == "" || taskB == "" {
		t.Skip("live FR-A env not set")
	}
	pinNoiseOff(t)

	fetch := func(scopeTask, target string) string {
		t.Helper()
		ctx := intercept.WithTargetScope(t.Context(), intercept.TargetScope{TaskID: scopeTask})
		tools := withWebFetch(ctx, nil, proxy, ca)
		res, err := tools[0].Call(ctx, json.RawMessage(fetchInputJSON(target)), &actool.ToolContext{})
		if err != nil {
			t.Fatalf("WebFetch task %s -> %s: %v", scopeTask, target, err)
		}
		return res.Flatten()
	}
	urlA, urlB := "http://"+hostA+"/", "http://"+hostB+"/"

	// A -> A allowed; B -> A denied while A is the active task.
	if out := fetch(taskA, urlA); !strings.Contains(out, "TARGET-A") {
		t.Fatalf("A -> %s: expected TARGET-A, got %q", hostA, out)
	}
	if out := fetch(taskB, urlA); !strings.Contains(out, "Blocked by VirusAI scope gate") {
		t.Fatalf("B -> %s: expected scope-gate 403, got %q", hostA, out)
	}
	// A -> B denied; B -> B allowed.
	if out := fetch(taskA, urlB); !strings.Contains(out, "Blocked by VirusAI scope gate") {
		t.Fatalf("A -> %s: expected scope-gate 403, got %q", hostB, out)
	}
	if out := fetch(taskB, urlB); !strings.Contains(out, "TARGET-B") {
		t.Fatalf("B -> %s: expected TARGET-B, got %q", hostB, out)
	}
}

// A session/chat agent's context has a target scope with no TaskID: the marker
// carries an empty password, which the scope loader treats as no attribution
// (fail closed). No global active task is consulted.
func TestWebFetchSessionScopeHasNoTaskAttribution(t *testing.T) {
	pinNoiseOff(t)

	var mu sync.Mutex
	var gotAuth string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Proxy-Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>ok</body></html>")
	}))
	defer proxy.Close()

	// A conversation scope has a ConversationID but no TaskID.
	ctx := intercept.WithTargetScope(t.Context(), intercept.TargetScope{ConversationID: 9})
	tools := withWebFetch(ctx, nil, proxy.URL, "/nonexistent-ca.pem")
	if _, err := tools[0].Call(ctx, json.RawMessage(fetchInputJSON("http://target.example/page")), &actool.ToolContext{}); err != nil {
		t.Fatalf("WebFetch through proxy: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if got := egress.TaskIDFromProxyAuthorization(gotAuth); got != "" {
		t.Fatalf("session WebFetch named task %q, want empty (fail closed)", got)
	}
}
