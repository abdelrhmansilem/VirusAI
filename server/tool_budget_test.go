package server

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/abdelrhmansilem/virusai/server/toolaudit"
)

type budgetCtxKey struct{}

// budgetCountingTool records how many times its Run actually executed, so tests
// can assert the wrapped tool was NOT invoked after the breaker trips.
func budgetCountingTool(name string, calls *atomic.Int32) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:   name,
		Schema: map[string]any{"type": "object"},
		Run: func(context.Context, json.RawMessage, *actool.ToolContext) (actool.Result, error) {
			calls.Add(1)
			return actool.Text("ok"), nil
		},
	})
}

func budgetRowCodes(t *testing.T, rows []db.Activity) []string {
	t.Helper()
	codes := make([]string, 0, len(rows))
	for _, r := range rows {
		var meta map[string]any
		if err := json.Unmarshal(r.Metadata, &meta); err != nil {
			t.Fatalf("bad metadata: %v", err)
		}
		code, _ := meta["error_code"].(string)
		codes = append(codes, code)
	}
	return codes
}

// PerToolBudget=0 (zero value) must keep existing behaviour: unlimited calls.
// Also pins the FR-013 "constants with tests" requirement.
func TestToolBudgetDisabledByDefault(t *testing.T) {
	if toolaudit.DefaultPerToolBudget <= 0 {
		t.Fatalf("DefaultPerToolBudget=%d, want > 0", toolaudit.DefaultPerToolBudget)
	}
	if toolaudit.BudgetExceededErrorCode != "TOOL_BUDGET_EXCEEDED" {
		t.Fatalf("BudgetExceededErrorCode=%q", toolaudit.BudgetExceededErrorCode)
	}
	var calls atomic.Int32
	fake := &fakeAppender{}
	tool := toolaudit.Wrap(budgetCountingTool("loop", &calls), toolaudit.Deps{
		Writer: toolaudit.NewDBWriter(fake),
	})
	args, _ := json.Marshal(map[string]any{"x": 1})
	want := toolaudit.DefaultPerToolBudget + 5
	for i := 0; i < want; i++ {
		res, err := tool.Call(context.Background(), args, nil)
		if err != nil || res.IsError {
			t.Fatalf("call %d with budget disabled: res=%q err=%v", i, res.Flatten(), err)
		}
	}
	if got := int(calls.Load()); got != want {
		t.Fatalf("underlying calls=%d, want %d", got, want)
	}
	if len(fake.rows) != want {
		t.Fatalf("rows=%d, want %d (one per call)", len(fake.rows), want)
	}
}

// N calls allowed; call N+1 refused with a terminal typed error, the tool is
// invoked exactly N times, one row per call, hook fires once per refusal.
func TestToolBudgetRefusesAfterLimit(t *testing.T) {
	const n = 3
	var calls, hookFires atomic.Int32
	fake := &fakeAppender{}
	tool := toolaudit.Wrap(budgetCountingTool("failing_tool", &calls), toolaudit.Deps{
		PerToolBudget: n,
		TaskID:        func(context.Context) string { return "task-A" },
		Writer:        toolaudit.NewDBWriter(fake),
		OnBudgetExceeded: func(_ context.Context, tool, key string) {
			if tool != "failing_tool" || key != "task-A" {
				t.Errorf("hook tool/key = %q/%q, want failing_tool/task-A", tool, key)
			}
			hookFires.Add(1)
		},
	})
	args, _ := json.Marshal(map[string]any{"x": 1})
	for i := 0; i < n; i++ {
		res, err := tool.Call(context.Background(), args, nil)
		if err != nil || res.IsError {
			t.Fatalf("allowed call %d: res=%q err=%v", i, res.Flatten(), err)
		}
	}
	const refusals = 2
	for i := 0; i < refusals; i++ {
		res, err := tool.Call(context.Background(), args, nil)
		if err != nil {
			t.Fatalf("refused call returned a Go error: %v", err)
		}
		if !res.IsError {
			t.Fatalf("refused call must be a tool error: %q", res.Flatten())
		}
		out := res.Flatten()
		if !strings.Contains(out, toolaudit.BudgetExceededErrorCode) || !strings.Contains(out, "failing_tool") {
			t.Fatalf("terminal message = %q, want code + tool name", out)
		}
	}
	if got := calls.Load(); got != n {
		t.Fatalf("underlying calls=%d, want %d (never invoked after trip)", got, n)
	}
	if len(fake.rows) != n+refusals {
		t.Fatalf("rows=%d, want %d (one per call incl. refusals)", len(fake.rows), n+refusals)
	}
	codes := budgetRowCodes(t, fake.rows)
	for i, c := range codes {
		want := ""
		if i >= n {
			want = toolaudit.BudgetExceededErrorCode
		}
		if c != want {
			t.Errorf("row %d error_code=%q, want %q (all codes=%v)", i, c, want, codes)
		}
		if fake.rows[i].IsError != (i >= n) {
			t.Errorf("row %d IsError=%v, want %v", i, fake.rows[i].IsError, i >= n)
		}
	}
	if got := hookFires.Load(); got != refusals {
		t.Fatalf("OnBudgetExceeded fired %d times, want %d (once per refused call)", got, refusals)
	}
}

// Two tools wrapped with the same Deps must have independent counters.
func TestToolBudgetPerToolIndependent(t *testing.T) {
	const n = 2
	var aCalls, bCalls atomic.Int32
	fake := &fakeAppender{}
	deps := toolaudit.Deps{
		PerToolBudget: n,
		TaskID:        func(context.Context) string { return "task-A" },
		Writer:        toolaudit.NewDBWriter(fake),
	}
	a := toolaudit.Wrap(budgetCountingTool("tool_a", &aCalls), deps)
	b := toolaudit.Wrap(budgetCountingTool("tool_b", &bCalls), deps)
	args, _ := json.Marshal(map[string]any{"x": 1})
	for i := 0; i < n+1; i++ {
		ra, _ := a.Call(context.Background(), args, nil)
		rb, _ := b.Call(context.Background(), args, nil)
		wantErr := i >= n
		if ra.IsError != wantErr || rb.IsError != wantErr {
			t.Fatalf("iter %d: tool_a.IsError=%v tool_b.IsError=%v, want %v", i, ra.IsError, rb.IsError, wantErr)
		}
	}
	if aCalls.Load() != n || bCalls.Load() != n {
		t.Fatalf("underlying calls a/b = %d/%d, want %d/%d", aCalls.Load(), bCalls.Load(), n, n)
	}
	if len(fake.rows) != 2*(n+1) {
		t.Fatalf("rows=%d, want %d", len(fake.rows), 2*(n+1))
	}
}

// One tool, two task keys: counters are scoped per (tool, key), and an explicit
// BudgetKey takes precedence over Deps.TaskID.
func TestToolBudgetPerKeyIndependent(t *testing.T) {
	const n = 2
	var calls atomic.Int32
	fake := &fakeAppender{}
	tool := toolaudit.Wrap(budgetCountingTool("shared", &calls), toolaudit.Deps{
		PerToolBudget: n,
		TaskID:        func(context.Context) string { return "SAME-TASK" },
		BudgetKey: func(ctx context.Context) string {
			v, _ := ctx.Value(budgetCtxKey{}).(string)
			return v
		},
		Writer: toolaudit.NewDBWriter(fake),
	})
	args, _ := json.Marshal(map[string]any{"x": 1})
	call := func(key string, times int) {
		ctx := context.WithValue(context.Background(), budgetCtxKey{}, key)
		for i := 0; i < times; i++ {
			res, _ := tool.Call(ctx, args, nil)
			if res.IsError != (i >= n) {
				t.Errorf("key %q iter %d: IsError=%v, want %v", key, i, res.IsError, i >= n)
			}
		}
	}
	call("K1", n+1) // one refusal
	call("K2", n)   // no refusal: independent counter
	// K1 still tripped on a later call.
	resK1, _ := tool.Call(context.WithValue(context.Background(), budgetCtxKey{}, "K1"), args, nil)
	if !resK1.IsError {
		t.Error("K1 counter should stay tripped")
	}
	if got := calls.Load(); got != 2*n {
		t.Fatalf("underlying calls=%d, want %d (each key allowed %d)", got, 2*n, n)
	}
	codes := budgetRowCodes(t, fake.rows)
	// order: K1 (n ok, 1 refused), K2 (n ok), K1 (1 refused).
	want := []string{"", "", toolaudit.BudgetExceededErrorCode, "", "", toolaudit.BudgetExceededErrorCode}
	if len(codes) != len(want) {
		t.Fatalf("codes=%v, want %v", codes, want)
	}
	for i := range want {
		if codes[i] != want[i] {
			t.Errorf("codes[%d]=%q, want %q (all=%v)", i, codes[i], want[i], codes)
		}
	}
}

// A failed audit write must stay loud-but-non-fatal even on a refused call.
func TestToolBudgetFailedAuditWriteStillTerminal(t *testing.T) {
	var calls atomic.Int32
	var logs []string
	fake := &fakeAppender{fail: true}
	tool := toolaudit.Wrap(budgetCountingTool("boom", &calls), toolaudit.Deps{
		PerToolBudget: 1,
		Writer:        toolaudit.NewDBWriter(fake),
		Log: func(format string, _ ...any) {
			logs = append(logs, format)
		},
	})
	args, _ := json.Marshal(map[string]any{"x": 1})
	if res, err := tool.Call(context.Background(), args, nil); err != nil || res.IsError {
		t.Fatalf("precondition allowed call failed: res=%q err=%v", res.Flatten(), err)
	}
	res, err := tool.Call(context.Background(), args, nil)
	if err != nil || !res.IsError || !strings.Contains(res.Flatten(), toolaudit.BudgetExceededErrorCode) {
		t.Fatalf("refused call must stay terminal despite audit failure: res=%q err=%v", res.Flatten(), err)
	}
	if len(logs) == 0 || !strings.Contains(logs[len(logs)-1], "[toolaudit] write failed") {
		t.Fatalf("expected loud audit log, got %v", logs)
	}
}

// The counter must be concurrency-safe: under a burst, exactly N calls reach
// the tool and every other call is refused exactly once.
func TestToolBudgetConcurrentCalls(t *testing.T) {
	const n = 5
	const goroutines = 50
	var calls, resultRefused, hookFires atomic.Int32
	tool := toolaudit.Wrap(budgetCountingTool("race", &calls), toolaudit.Deps{
		PerToolBudget:    n,
		BudgetKey:        func(context.Context) string { return "task-race" },
		OnBudgetExceeded: func(context.Context, string, string) { hookFires.Add(1) },
	})
	args, _ := json.Marshal(map[string]any{"x": 1})
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := tool.Call(context.Background(), args, nil)
			if err == nil && res.IsError {
				resultRefused.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := calls.Load(); got != n {
		t.Fatalf("underlying calls=%d, want %d", got, n)
	}
	wantRefused := int32(goroutines - n)
	if resultRefused.Load() != wantRefused || hookFires.Load() != wantRefused {
		t.Fatalf("refused=%d hookFires=%d, want %d each", resultRefused.Load(), hookFires.Load(), wantRefused)
	}
}
