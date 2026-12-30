package server

// 019e T018/T019: the run's notes and todos, as tools.
//
// Both stores exist from 019b (db/threat_model.go): notes are appended with the
// author and read back in order; todos carry an owner, a target surface and a
// state from a closed set. The tools are thin on purpose - what they add is the
// run scope, the attribution, and refusals that say what is missing.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	actool "github.com/Autumn-27/norma/tool"
)

// runTaskID resolves the run from the context, refusing a call that has none:
// a note or a todo with no run is not a record of anything.
func (s *Server) runTaskID(ctx context.Context) (int64, error) {
	taskID, _, _ := reviewActor(ctx, s.m.PG())
	if taskID <= 0 {
		return 0, fmt.Errorf("this tool requires a task run")
	}
	return taskID, nil
}

// callerAgentID is the attribution written on a note: the calling agent vertex,
// or the role when a vertex cannot be resolved, never an empty string.
func (s *Server) callerAgentID(ctx context.Context) string {
	if node, _, err := s.callerSquadNode(ctx); err == nil && node != nil && node.ID != "" {
		return node.ID
	}
	if _, _, role := reviewActor(ctx, s.m.PG()); role != "" {
		return role
	}
	return "unknown"
}

func (s *Server) toolNoteAdd() actool.CoreTool {
	return wrTool("note_add",
		"Append a note to this run: something the next agent needs and the report will not say - a dead end, a hunch with its reason, an environment quirk. Notes are attributed to you and append-only; there is no edit, so add a correction rather than rewriting history.",
		objSchema(map[string]any{
			"body": strParam("the note: what you learned, and why it matters to the next agent"),
		}, "task_id", "body"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Body string `json:"body"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, err := s.runTaskID(ctx)
			if err != nil {
				return actool.Errorf("note_add refused: " + err.Error()), nil
			}
			if strings.TrimSpace(a.Body) == "" {
				return actool.Errorf("note_add refused: the note body is empty"), nil
			}
			note, err := s.m.pg.AddNote(ctx, taskID, s.callerAgentID(ctx), a.Body)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"note": note})
		})
}

func (s *Server) toolNoteList() actool.CoreTool {
	return wrTool("note_list",
		"Read this run's notes in the order they were written, each with the agent that wrote it. Use it before starting work another agent may already have done, and before finishing, to check nothing was left hanging.",
		objSchema(map[string]any{}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			taskID, err := s.runTaskID(ctx)
			if err != nil {
				return actool.Errorf("note_list refused: " + err.Error()), nil
			}
			notes, err := s.m.pg.ListNotes(ctx, taskID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"task_id": taskID, "notes": notes, "count": len(notes)})
		})
}

func (s *Server) toolTodoAdd() actool.CoreTool {
	return wrTool("todo_add",
		"Add a todo to this run: one unit of work with an owner, the surface it is about and a body saying what has to happen. A todo with no owner is a wish; give it one.",
		objSchema(map[string]any{
			"owner":   strParam("who does it: an agent id, a role, or the operator"),
			"surface": strParam("the target surface it is about"),
			"body":    strParam("what has to happen"),
		}, "task_id", "owner", "surface", "body"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Owner   string `json:"owner"`
				Surface string `json:"surface"`
				Body    string `json:"body"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, err := s.runTaskID(ctx)
			if err != nil {
				return actool.Errorf("todo_add refused: " + err.Error()), nil
			}
			if strings.TrimSpace(a.Owner) == "" {
				return actool.Errorf("todo_add refused: owner is required; a todo nobody owns is a wish"), nil
			}
			if strings.TrimSpace(a.Surface) == "" {
				return actool.Errorf("todo_add refused: surface is required; say what the work is about"), nil
			}
			if strings.TrimSpace(a.Body) == "" {
				return actool.Errorf("todo_add refused: body is required; say what has to happen"), nil
			}
			todo, err := s.m.pg.AddTodo(ctx, taskID, a.Owner, a.Surface, a.Body)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"todo": todo})
		})
}

func (s *Server) toolTodoList() actool.CoreTool {
	return wrTool("todo_list",
		"Read this run's todos with their owners, surfaces and states. Open and in_progress items are work still to do; done and dropped are history.",
		objSchema(map[string]any{}, "task_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			taskID, err := s.runTaskID(ctx)
			if err != nil {
				return actool.Errorf("todo_list refused: " + err.Error()), nil
			}
			todos, err := s.m.pg.ListTodos(ctx, taskID)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"task_id": taskID, "todos": todos, "count": len(todos)})
		})
}

func (s *Server) toolTodoUpdate() actool.CoreTool {
	return wrTool("todo_update",
		"Change the state of a todo in this run: open, in_progress, done or dropped. Use it when work starts and when it finishes, so the list stays a picture of the run rather than a wishlist.",
		objSchema(map[string]any{
			"todo_id": map[string]any{"type": "integer", "description": "the todo id from todo_add or todo_list"},
			"state":   strParam("open, in_progress, done or dropped"),
		}, "task_id", "todo_id", "state"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				TodoID json.RawMessage `json:"todo_id"`
				State  string          `json:"state"`
			}
			_ = json.Unmarshal(in, &a)
			taskID, err := s.runTaskID(ctx)
			if err != nil {
				return actool.Errorf("todo_update refused: " + err.Error()), nil
			}
			todoID, err := parseTodoID(a.TodoID)
			if err != nil {
				return actool.Errorf("todo_update refused: " + err.Error()), nil
			}
			todo, err := s.m.pg.SetTodoState(ctx, todoID, strings.TrimSpace(a.State))
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			// A todo of another run must not be reachable through this one.
			if todo.TaskID != taskID {
				return actool.Errorf(fmt.Sprintf("todo_update refused: todo %d belongs to another run", todoID)), nil
			}
			return jsonResult(map[string]any{"todo": todo})
		})
}

// parseTodoID accepts the number or its string form, the way the other tools
// accept ids the model may quote from a previous result.
func parseTodoID(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 {
		return 0, fmt.Errorf("todo_id is required")
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil && n > 0 {
		return n, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && v > 0 {
			return v, nil
		}
	}
	return 0, fmt.Errorf("todo_id must be a positive number")
}

// toolThink is the private scratchpad (FR-018). It writes nothing: its whole
// point is that a model can lay out a line of reasoning without it landing in the
// run's notes, the report or the audit trail of a target action. The tool exists
// so "think first" has somewhere to go that is not a note.
func (s *Server) toolThink() actool.CoreTool {
	return wrTool("think",
		"Reason about what you are about to do, privately: this writes nothing to the run's notes, the report or the activity log. Use it to lay out a hypothesis or plan before acting. It is not a note - if the next agent needs it, write it with note_add.",
		objSchema(map[string]any{
			"thought": strParam("what you are working through"),
		}, "task_id", "thought"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Thought string `json:"thought"`
			}
			_ = json.Unmarshal(in, &a)
			if strings.TrimSpace(a.Thought) == "" {
				return actool.Errorf("think refused: there is nothing to think about"), nil
			}
			// Deliberately no store, no log, no event: the response confirms the
			// tool ran and nothing else.
			return actool.Text("noted privately; nothing was written"), nil
		})
}
