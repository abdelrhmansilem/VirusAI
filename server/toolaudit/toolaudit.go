// Package toolaudit is the single audit wrapper for every agent tool family
// (phase 014 T-07). One Call == one activity row. A failed audit write logs
// loudly but never changes the tool's result.
package toolaudit

import (
	"context"
	"encoding/json"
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
	Outcome   string // "success" | "error"
	ErrorCode string
	Duration  time.Duration
	Detail    string // capped flattened tool output
}

// Writer persists one audit Record. Implementations live in the host (server)
// package so this family stays reusable by proxy/term/browser/ide.
type Writer interface {
	WriteAudit(context.Context, Record) error
}

// Deps configures Wrap.
type Deps struct {
	Actor  string                          // default "model"
	TaskID func(context.Context) string     // default ""
	Target func(json.RawMessage) string     // default TargetFromInput
	Writer Writer                          // nil = audit disabled (used in unit tests)
	Log    func(format string, args ...any) // default log.Printf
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
	deps Deps
}

func (w *wrapped) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (res actool.Result, err error) {
	start := time.Now()
	defer func() {
		rec := Record{
			StartedAt: start,
			Tool:      w.Name(),
			Actor:     w.deps.Actor,
			Target:    w.deps.Target(in),
			Outcome:   "success",
			Duration:  time.Since(start),
		}
		if w.deps.TaskID != nil {
			rec.TaskID = w.deps.TaskID(ctx)
		}
		if err != nil {
			rec.Outcome, rec.ErrorCode = "error", "tool_error"
		} else if res.IsError {
			rec.Outcome = "error"
			rec.ErrorCode = errorCode(res.Flatten())
		}
		rec.Detail = truncate(res.Flatten(), 2000)
		if w.deps.Writer == nil {
			return
		}
		if werr := w.deps.Writer.WriteAudit(ctx, rec); werr != nil {
			// Loud, but the tool's own result is returned untouched.
			w.deps.Log("[toolaudit] write failed tool=%s task=%s target=%q: %v", rec.Tool, rec.TaskID, rec.Target, werr)
		}
	}()
	return w.CoreTool.Call(ctx, in, tc)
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
