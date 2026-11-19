// Package tools_ide implements the two IDE tools for phase 014 (US5 / FR-009):
// ide_open_file and ide_show_diff.
//
// INVARIANT — same as tools_fs: none of these tools contains path-resolution or
// path-validation logic. Every path is resolved through Deps.Resolve, which the
// server wires to workspaceRootFor + safeJoin (s.failClosedJoin). A refused path
// yields the single 015 error body (tools_fs.EscapeMessage).
//
// The tools do NOT talk to the editor. They emit a renderer-facing event through
// the injected Deps.Emit callback; the host wires that callback to the engine's
// existing activity bus (engine.emitActivity -> Broadcaster -> activity SSE), so
// there is no second transport and no editor behaviour change in this package.
package tools_ide

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"

	"github.com/abdelrhmansilem/virusai/server/tools_fs"
)

// EscapeMessage is the shared canonical refusal body. It aliases tools_fs's
// constant so an escape from an ide_* tool is byte-identical to an fs_* escape.
const EscapeMessage = tools_fs.EscapeMessage

// Action identifies the renderer operation carried by an Event.
const (
	ActionOpen = "open" // focus/reveal the file in the editor
	ActionDiff = "diff" // open the before/after diff view for the file
)

// Event is the renderer-facing payload emitted on a successful call. It carries
// everything the renderer needs: the operation, the absolute path (post-resolve)
// and the task id, plus the raw argument for display.
type Event struct {
	Action  string `json:"action"`   // ActionOpen | ActionDiff
	Tool    string `json:"tool"`     // ide_open_file | ide_show_diff
	Path    string `json:"path"`     // absolute, root-resolved path
	RawPath string `json:"raw_path"` // the path argument supplied by the model
	TaskID  string `json:"task_id"`
}

// Emitter publishes a renderer event. The host wires it to the existing engine
// activity bus; unit tests inject a recorder. Returning an error means "the IDE
// could not be reached" and is surfaced to the model as a typed tool error.
type Emitter func(ctx context.Context, ev Event) error

// Deps injects the resolver, emitter and task-id derivation. Resolve MUST be
// safeJoin(workspaceRootFor(taskID), rel) — wired from the server as
// s.failClosedJoin.
type Deps struct {
	Resolve func(taskID, rel string) (string, error)
	Emit    Emitter
	TaskID  func(context.Context) string
}

func (d Deps) taskID(ctx context.Context) string {
	if d.TaskID != nil {
		return d.TaskID(ctx)
	}
	return ""
}

// Tools returns exactly the two ide_* CoreTools.
func Tools(deps Deps) []actool.CoreTool {
	return []actool.CoreTool{newOpenFile(deps), newShowDiff(deps)}
}

func escapeResult() (actool.Result, error) { return actool.Errorf(EscapeMessage), nil }

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func pathSchema(desc string) map[string]any {
	return map[string]any{
		"type":       "object",
		"properties": map[string]any{"path": strParam(desc)},
		"required":   []any{"path"},
	}
}

func build(name, desc string, s map[string]any, run func(context.Context, json.RawMessage) (actool.Result, error)) actool.CoreTool {
	return actool.Build(actool.Spec{
		Name: name, Description: desc, Schema: s,
		ReadOnly:   func(json.RawMessage) bool { return true },
		Concurrent: func(json.RawMessage) bool { return true },
		Permissions: func(context.Context, json.RawMessage, permission.Context) permission.Decision {
			return permission.Allowed()
		},
		Run: func(ctx context.Context, in json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			return run(ctx, in)
		},
	})
}

// resolveAndEmit is the shared body: parse -> root-check -> stat -> emit. On a
// refused path it returns the canonical escape body (US5 acceptance 1).
func resolveAndEmit(d Deps, ctx context.Context, action, tool string, in json.RawMessage) (actool.Result, error) {
	var a struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(in, &a); err != nil {
		return actool.Errorf("invalid arguments: " + err.Error()), nil
	}
	rel := strings.TrimSpace(a.Path)
	if rel == "" {
		return actool.Errorf("path is required"), nil
	}
	if d.Resolve == nil {
		return escapeResult()
	}
	taskID := d.taskID(ctx)
	abs, err := d.Resolve(taskID, rel)
	if err != nil {
		return escapeResult()
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return actool.Errorf("not found: " + rel), nil
	}
	if fi.IsDir() {
		return actool.Errorf("is a directory: " + rel), nil
	}
	if d.Emit != nil {
		if err := d.Emit(ctx, Event{
			Action: action, Tool: tool, Path: abs, RawPath: rel, TaskID: taskID,
		}); err != nil {
			return actool.Errorf("IDE unavailable: " + err.Error()), nil
		}
	}
	return actool.Text("Opened " + rel + " in IDE"), nil
}

// --- ide_open_file ----------------------------------------------------------

func newOpenFile(d Deps) actool.CoreTool {
	return build("ide_open_file",
		"Open a file inside the resolved workspace root in the IDE so the operator can follow along. Path must be relative to that root.",
		pathSchema("relative file path inside the root"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return resolveAndEmit(d, ctx, ActionOpen, "ide_open_file", in)
		})
}

// --- ide_show_diff ----------------------------------------------------------

func newShowDiff(d Deps) actool.CoreTool {
	return build("ide_show_diff",
		"Open the before/after diff view in the IDE for an edited file inside the resolved workspace root. Path must be relative to that root.",
		pathSchema("relative path of the edited file inside the root"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			return resolveAndEmit(d, ctx, ActionDiff, "ide_show_diff", in)
		})
}
