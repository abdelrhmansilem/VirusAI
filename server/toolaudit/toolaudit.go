// Package toolaudit is the single audit wrapper for every agent tool family
// (phase 014 T-07). One Call == one activity row. A failed audit write logs
// loudly but never changes the tool's result.
package toolaudit

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	actool "github.com/Autumn-27/norma/tool"
)

// Record is the audit payload for one tool call. It maps onto a db.Activity row
// without any schema change: fields that have no column live in metadata JSON.
type Record struct {
	StartedAt time.Time
	Tool      string
	TaskID    string
	Actor     string
	Target    string
	Outcome   string // "success" | "error" | "refused"
	ErrorCode string
	// Reason is the machine-readable reason code of a refused call (for example
	// "scope_widening"). It is set only when Outcome is "refused"; the existing
	// outcome values and their meaning are unchanged, so rows written before
	// this field existed keep reading exactly as they did.
	Reason   string
	Duration time.Duration
	Detail   string // capped flattened tool output
}

// RefusalPrefix marks a tool result as a structured refusal rather than a
// failure: "refused(<code>): <detail>". Only a result built by Refused carries
// it, so no existing tool's outcome changes meaning.
const RefusalPrefix = "refused("

// Refused builds the tool result for a refusal the tool can name: the caller
// did something the contract forbids (a wider scope, a terminal target, a
// depth limit). The audit row then records outcome=refused with reason=<code>,
// which is what makes "how often was an escalation attempt refused" a query.
func Refused(code, detail string) actool.Result {
	if code == "" {
		code = "refused"
	}
	if detail == "" {
		return actool.Errorf(RefusalPrefix + code + ")")
	}
	return actool.Errorf(RefusalPrefix + code + "): " + detail)
}

// refusalCode returns the code of a result built by Refused, or "".
func refusalCode(out string) string {
	s := strings.TrimSpace(out)
	if !strings.HasPrefix(s, RefusalPrefix) {
		return ""
	}
	s = strings.TrimPrefix(s, RefusalPrefix)
	if i := strings.Index(s, ")"); i > 0 {
		return s[:i]
	}
	return ""
}

// Writer persists one audit Record. Implementations live in the host (server)
// package so this family stays reusable by proxy/term/browser/ide.
type Writer interface {
	WriteAudit(context.Context, Record) error
}

// Deps configures Wrap.
type Deps struct {
	Actor  string                           // default "model"
	TaskID func(context.Context) string     // default ""
	Target func(json.RawMessage) string     // default TargetFromInput
	Writer Writer                           // nil = audit disabled (used in unit tests)
	Log    func(format string, args ...any) // default log.Printf

	// FR-013 per-tool call budget (circuit breaker). All three are optional;
	// the zero values keep every existing call site unchanged.
	PerToolBudget    int                                         // 0 = disabled (unlimited). See DefaultPerToolBudget.
	BudgetKey        func(context.Context) string                // counter scope; defaults to TaskID, then ""
	OnBudgetExceeded func(ctx context.Context, tool, key string) // optional host hook (log / mark step failed)
}

// TargetFromInput derives the audited target from common tool argument keys.
// Returning "" is fine; the row is still written.
func TargetFromInput(in json.RawMessage) string {
	var m map[string]json.RawMessage
	if len(in) == 0 || json.Unmarshal(in, &m) != nil {
		return ""
	}
	for _, key := range []string{"path", "file_path", "url", "host", "exchange_id", "target", "pattern", "glob", "session"} {
		if raw, ok := m[key]; ok {
			var s string
			if json.Unmarshal(raw, &s) == nil && s != "" {
				return s
			}
			var n json.Number
			if json.Unmarshal(raw, &n) == nil && n.String() != "" {
				return n.String()
			}
		}
	}
	return ""
}

// Wrap returns t decorated with exactly-one-row auditing.
func Wrap(t actool.CoreTool, deps Deps) actool.CoreTool {
	if t == nil {
		return nil
	}
	if deps.Actor == "" {
		deps.Actor = "model"
	}
	if deps.Target == nil {
		deps.Target = TargetFromInput
	}
	if deps.Log == nil {
		deps.Log = log.Printf
	}
	return &wrapped{CoreTool: t, deps: deps}
}

type wrapped struct {
	actool.CoreTool
	deps   Deps
	budget budgetCounter // FR-013: per-(tool, key) call counters; local to this wrap
}

func (w *wrapped) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (res actool.Result, err error) {
	start := time.Now()
	tool := w.Name()

	// FR-013 circuit breaker: increment BEFORE invoking the underlying tool.
	// On exceeding the budget the tool is not called at all; we still write
	// exactly one audit row and return a terminal, typed error.
	if w.deps.PerToolBudget > 0 {
		key := w.deps.budgetKey(ctx)
		if w.budget.take(tool, key, w.deps.PerToolBudget) {
			res = actool.Errorf(fmt.Sprintf("%s: tool %q exceeded its per-tool call budget of %d (key %q); terminal stop, the tool was not invoked",
				BudgetExceededErrorCode, tool, w.deps.PerToolBudget, key))
			w.writeAudit(ctx, start, in, tool, res, nil, BudgetExceededErrorCode)
			if w.deps.OnBudgetExceeded != nil {
				w.deps.OnBudgetExceeded(ctx, tool, key)
			}
			return res, nil
		}
	}

	defer func() { w.writeAudit(ctx, start, in, tool, res, err, "") }()
	return w.CoreTool.Call(ctx, in, tc)
}

// writeAudit persists exactly one row for a call. forceCode, when non-empty,
// overrides the derived error code (used for the terminal budget-refusal row).
// A failed write stays loud-but-non-fatal, exactly as before FR-013.
func (w *wrapped) writeAudit(ctx context.Context, start time.Time, in json.RawMessage, tool string, res actool.Result, callErr error, forceCode string) {
	rec := Record{
		StartedAt: start,
		Tool:      tool,
		Actor:     w.deps.Actor,
		Target:    w.deps.Target(in),
		Outcome:   "success",
		Duration:  time.Since(start),
	}
	if w.deps.TaskID != nil {
		rec.TaskID = w.deps.TaskID(ctx)
	}
	if callErr != nil {
		rec.Outcome, rec.ErrorCode = "error", "tool_error"
	} else if res.IsError {
		if code := refusalCode(res.Flatten()); code != "" {
			rec.Outcome, rec.Reason, rec.ErrorCode = "refused", code, code
		} else {
			rec.Outcome = "error"
			rec.ErrorCode = errorCode(res.Flatten())
		}
	}
	if forceCode != "" && rec.Outcome == "error" {
		rec.ErrorCode = forceCode
	}
	rec.Detail = truncate(res.Flatten(), 2000)
	if w.deps.Writer == nil {
		return
	}
	if werr := w.deps.Writer.WriteAudit(ctx, rec); werr != nil {
		// Loud, but the tool's own result is returned untouched.
		w.deps.Log("[toolaudit] write failed tool=%s task=%s target=%q: %v", rec.Tool, rec.TaskID, rec.Target, werr)
	}
}

func errorCode(out string) string {
	s := strings.TrimSpace(out)
	if s == "" {
		return "result_error"
	}
	if i := strings.IndexAny(s, " \n:"); i > 0 {
		return s[:i]
	}
	if len(s) > 48 {
		return s[:48]
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "... [truncated]"
}
