package ptysession

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/pty"
)

// Sessioner is the shared PTY session contract. *Manager is the single
// implementation; the pane and the agent tools both drive it.
type Sessioner interface {
	Open(taskID, cwd, actor string, spec pty.Spec) (*Session, error)
	Write(id, taskID, data, actor string) error
	Read(id, taskID, since string) (ReadResult, error)
	Resize(id, taskID string, cols, rows int) error
	Close(id, taskID string) error
	Run(id, taskID, command string, timeout time.Duration, prompt *regexp.Regexp) (ReadResult, error)
	Subscribe(id, taskID string) (<-chan []byte, func(), error)
	Find(id, taskID string) (*Session, error)
	HasCapacity() bool
	Len() int
}

var _ Sessioner = (*Manager)(nil)

var defaultPrompt = regexp.MustCompile(`(?m)[>$#%]\s*$`)

const maxRunTimeout = 60 * time.Second

// Deps injects the server's single resolver and task attribution. Every cwd
// flows through Resolve (server.failClosedJoin), never through local path logic.
type Deps struct {
	Manager Sessioner
	Resolve func(taskID, cwd string) (string, error)
	TaskID  func(context.Context) string
	Prompt  *regexp.Regexp
}

func (d Deps) taskID(ctx context.Context) string {
	if d.TaskID != nil {
		return d.TaskID(ctx)
	}
	return ""
}

func (d Deps) prompt() *regexp.Regexp {
	if d.Prompt != nil {
		return d.Prompt
	}
	return defaultPrompt
}

func (d Deps) manager() Sessioner {
	if d.Manager != nil {
		return d.Manager
	}
	return nil
}

// Tools returns the five term_* CoreTools (unaudited — the host wraps each
// with toolaudit.Wrap, like fsTools).
func Tools(d Deps) []actool.CoreTool {
	return []actool.CoreTool{
		newOpen(d), newRun(d), newRead(d), newResize(d), newClose(d),
	}
}

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func intParam(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func schema(props map[string]any, required ...string) map[string]any {
	req := make([]any, 0, len(required))
	for _, r := range required {
		req = append(req, r)
	}
	return map[string]any{"type": "object", "properties": props, "required": req}
}

func build(name, desc string, readOnly bool, s map[string]any, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: s,
		ReadOnly:   func(json.RawMessage) bool { return readOnly },
		Concurrent: func(json.RawMessage) bool { return false }, // sessions are stateful
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

func jsonResult(v any) (actool.Result, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return actool.Errorf("marshal result: " + err.Error()), nil
	}
	return actool.Text(string(b)), nil
}

func managerErr(err error) (actool.Result, error) {
	switch {
	case errors.Is(err, ErrTooMany):
		return actool.Errorf("too many open terminal sessions"), nil
	case errors.Is(err, ErrCrossTask):
		return actool.Errorf("access denied: terminal session belongs to another task"), nil
	case errors.Is(err, ErrNoSession):
		return actool.Errorf("terminal session not found"), nil
	case errors.Is(err, ErrClosed):
		return actool.Errorf("terminal session is closed"), nil
	default:
		return actool.Errorf(err.Error()), nil
	}
}

func sessionArg(in json.RawMessage) (string, error) {
	var a struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(in, &a); err != nil {
		return "", err
	}
	a.Session = strings.TrimSpace(a.Session)
	if a.Session == "" {
		return "", errors.New("session is required")
	}
	return a.Session, nil
}

// --- term_open -------------------------------------------------------------

func newOpen(d Deps) actool.CoreTool {
	return build("term_open",
		"Open one interactive terminal session for this task, bound to the resolved workspace root as cwd. Optional cwd must be relative to that root. The operator sees the same shell; reuse the returned session id for every other term_* call.",
		false,
		schema(map[string]any{
			"cwd": strParam("optional: working directory relative to the workspace root (default: the root itself)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m := d.manager()
			if m == nil {
				return actool.Errorf("terminal session manager unavailable"), nil
			}
			var a struct {
				Cwd string `json:"cwd"`
			}
			_ = json.Unmarshal(in, &a)
			taskID := d.taskID(ctx)
			rel := strings.TrimSpace(a.Cwd)
			if rel == "" {
				rel = "."
			}
			abs, err := d.Resolve(taskID, rel)
			if err != nil {
				return actool.Errorf(err.Error()), nil // same refusal shape as fs_*, via failClosedJoin
			}
			spec, err := SpecFromProfile("default", "", abs)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			sess, err := m.Open(taskID, abs, "model", spec)
			if err != nil {
				return managerErr(err)
			}
			return jsonResult(map[string]any{
				"session": sess.ID,
				"cwd":     sess.Cwd,
				"task_id": taskID,
				"actor":   "model",
			})
		})
}

// --- term_run --------------------------------------------------------------

func newRun(d Deps) actool.CoreTool {
	return build("term_run",
		"Write a command into an open terminal session and return the output produced until the shell prompt or timeout. The command runs in the session's workspace-root cwd and the operator can watch it in the terminal pane.",
		false,
		schema(map[string]any{
			"session": strParam("session id returned by term_open"),
			"command": strParam("command line to run in the shell"),
			"timeout": map[string]any{"type": "number", "description": "optional: seconds to wait for the prompt (default 10, cap 60)"},
		}, "session", "command"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m := d.manager()
			if m == nil {
				return actool.Errorf("terminal session manager unavailable"), nil
			}
			id, err := sessionArg(in)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			var a struct {
				Command string  `json:"command"`
				Timeout float64 `json:"timeout"`
			}
			_ = json.Unmarshal(in, &a)
			if strings.TrimSpace(a.Command) == "" {
				return actool.Errorf("command is required"), nil
			}
			timeout := time.Duration(a.Timeout * float64(time.Second))
			if timeout > maxRunTimeout {
				timeout = maxRunTimeout
			}
			res, err := m.Run(id, d.taskID(ctx), a.Command, timeout, d.prompt())
			if err != nil {
				return managerErr(err)
			}
			return jsonResult(res)
		})
}

// --- term_read -------------------------------------------------------------

func newRead(d Deps) actool.CoreTool {
	return build("term_read",
		"Read buffered terminal output with an actor tag on every chunk (model = agent command, operator = pane keystrokes). Pass since from the previous result to read only new output. Capped at 64 KB per call with an explicit truncated flag.",
		true,
		schema(map[string]any{
			"session": strParam("session id returned by term_open"),
			"since":   strParam("optional: cursor from a previous term_read / term_run (next_since)"),
		}, "session"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m := d.manager()
			if m == nil {
				return actool.Errorf("terminal session manager unavailable"), nil
			}
			id, err := sessionArg(in)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			var a struct {
				Since string `json:"since"`
			}
			_ = json.Unmarshal(in, &a)
			res, err := m.Read(id, d.taskID(ctx), strings.TrimSpace(a.Since))
			if err != nil {
				return managerErr(err)
			}
			return jsonResult(res)
		})
}

// --- term_resize -----------------------------------------------------------

func newResize(d Deps) actool.CoreTool {
	return build("term_resize",
		"Resize an open terminal session's terminal to cols x rows.",
		false,
		schema(map[string]any{
			"session": strParam("session id returned by term_open"),
			"cols":    intParam("terminal columns (1-1000)"),
			"rows":    intParam("terminal rows (1-400)"),
		}, "session", "cols", "rows"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m := d.manager()
			if m == nil {
				return actool.Errorf("terminal session manager unavailable"), nil
			}
			id, err := sessionArg(in)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			var a struct {
				Cols int `json:"cols"`
				Rows int `json:"rows"`
			}
			_ = json.Unmarshal(in, &a)
			if a.Cols <= 0 || a.Rows <= 0 {
				return actool.Errorf("cols and rows must be positive"), nil
			}
			if err := m.Resize(id, d.taskID(ctx), a.Cols, a.Rows); err != nil {
				return managerErr(err)
			}
			return actool.Text("terminal resized to " + strconv.Itoa(a.Cols) + "x" + strconv.Itoa(a.Rows)), nil
		})
}

// --- term_close ------------------------------------------------------------

func newClose(d Deps) actool.CoreTool {
	return build("term_close",
		"Close an open terminal session and free its shell.",
		false,
		schema(map[string]any{
			"session": strParam("session id returned by term_open"),
		}, "session"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			m := d.manager()
			if m == nil {
				return actool.Errorf("terminal session manager unavailable"), nil
			}
			id, err := sessionArg(in)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if err := m.Close(id, d.taskID(ctx)); err != nil {
				return managerErr(err)
			}
			return actool.Text("terminal session closed: " + id), nil
		})
}
