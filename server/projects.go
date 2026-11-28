package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/abdelrhmansilem/virusai/db"
)

// ---------- projects & sessions (phase 004A) ----------
//
// A project owns sessions and project-bound memory facts; exactly one project
// is active at a time (partial unique index idx_projects_one_active). Notes stay
// markdown files in the workspace — this surface only carries the containers.

// projectByID resolves the {id} path value to a project (404 if absent).
func (s *Server) projectByID(w http.ResponseWriter, r *http.Request) (*db.DB, *db.Project, bool) {
	pg := s.pg(w)
	if pg == nil {
		return nil, nil, false
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad project id")
		return nil, nil, false
	}
	p, err := pg.GetProject(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return nil, nil, false
	}
	if p == nil {
		writeErr(w, 404, "project not found")
		return nil, nil, false
	}
	return pg, p, true
}

func (s *Server) pgListProjects(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	projects, err := pg.ListProjects()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"projects": projects})
}

func (s *Server) pgCreateProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Name          string `json:"name"`
		Description   string `json:"description"`
		WorkspaceRoot string `json:"workspace_root"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	p, err := pg.CreateProject(req.Name, req.Description, req.WorkspaceRoot)
	if errors.Is(err, db.ErrProjectNameEmpty) {
		writeErr(w, 400, "name cannot be empty")
		return
	}
	if errors.Is(err, db.ErrProjectNameDuplicate) {
		writeErr(w, 400, "project name already exists")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"project": p})
}

func (s *Server) pgActiveProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	p, err := pg.ActiveProject()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"project": p})
}

func (s *Server) pgGetProject(w http.ResponseWriter, r *http.Request) {
	_, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]any{"project": p})
}

func (s *Server) pgUpdateProject(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	var req struct {
		Name          *string `json:"name"`
		Description   *string `json:"description"`
		WorkspaceRoot *string `json:"workspace_root"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	updated, err := pg.UpdateProject(p.ID, db.ProjectPatch{
		Name: req.Name, Description: req.Description, WorkspaceRoot: req.WorkspaceRoot,
	})
	if errors.Is(err, db.ErrProjectNameEmpty) {
		writeErr(w, 400, "name cannot be empty")
		return
	}
	if errors.Is(err, db.ErrProjectNameDuplicate) {
		writeErr(w, 400, "project name already exists")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if updated == nil {
		writeErr(w, 404, "project not found")
		return
	}
	writeJSON(w, 200, map[string]any{"project": updated})
}

func (s *Server) pgActivateProject(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	active, err := pg.ActivateProject(p.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if active == nil {
		writeErr(w, 404, "project not found")
		return
	}
	writeJSON(w, 200, map[string]any{"project": active})
}

// pgDeleteProject is the explicit-confirmation delete: the caller must send the
// project's real session count AND real bound-task count, so a stray DELETE can
// never take sessions with it or silently un-bind tasks (015 confirm_tasks).
func (s *Server) pgDeleteProject(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	confirm := 0
	if raw := r.URL.Query().Get("confirm_sessions"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeErr(w, 400, "bad confirm_sessions")
			return
		}
		confirm = n
	}
	confirmTasks := 0
	if raw := r.URL.Query().Get("confirm_tasks"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeErr(w, 400, "bad confirm_tasks")
			return
		}
		confirmTasks = n
	}
	err := pg.DeleteProject(p.ID, confirm, confirmTasks)
	var mismatch *db.ProjectSessionMismatch
	if errors.As(err, &mismatch) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":         fmt.Sprintf("project has %d sessions", mismatch.Count),
			"session_count": mismatch.Count,
		})
		return
	}
	var taskMismatch *db.ProjectTaskMismatch
	if errors.As(err, &taskMismatch) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":      fmt.Sprintf("project has %d tasks", taskMismatch.Count),
			"task_count": taskMismatch.Count,
		})
		return
	}
	if errors.Is(err, db.ErrProjectNotFound) {
		writeErr(w, 404, "project not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}

// pgProjectOverview is the per-project dashboard snapshot (015 FR-009):
// GET /api/projects/{id}/overview
func (s *Server) pgProjectOverview(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	ov, err := pg.ProjectOverviewCounts(p.ID)
	if errors.Is(err, db.ErrProjectNotFound) {
		writeErr(w, 404, "project not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, ov)
}

func (s *Server) pgListProjectSessions(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	sessions, err := pg.ListProjectSessions(p.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"sessions": sessions})
}

// pgCreateProjectSession opens a session and freezes the scope snapshot taken
// from the active task's task_scope rows ({} when no task is active).
func (s *Server) pgCreateProjectSession(w http.ResponseWriter, r *http.Request) {
	pg, p, ok := s.projectByID(w, r)
	if !ok {
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if r.ContentLength != 0 {
		if !decodeConversationRequest(w, r, &req) {
			return
		}
	}
	snapshot := pg.SessionScopeSnapshot(s.activeTaskID())
	session, err := pg.CreateProjectSession(p.ID, req.Title, snapshot)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"session": session})
}

// activeTaskID returns the numeric id of the manager's active task, or 0.
func (s *Server) activeTaskID() int64 {
	t := s.m.ActiveTask()
	if t == nil {
		return 0
	}
	id, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func (s *Server) pgUpdateSession(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad session id")
		return
	}
	var req struct {
		Title   *string `json:"title"`
		Summary *string `json:"summary"`
		Close   bool    `json:"close"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	session, err := pg.UpdateProjectSession(id, db.ProjectSessionPatch{
		Title: req.Title, Summary: req.Summary, Close: req.Close,
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if session == nil {
		writeErr(w, 404, "session not found")
		return
	}
	writeJSON(w, 200, map[string]any{"session": session})
}

func (s *Server) pgDeleteSession(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad session id")
		return
	}
	deleted, err := pg.DeleteProjectSession(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !deleted {
		writeErr(w, 404, "session not found")
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}
