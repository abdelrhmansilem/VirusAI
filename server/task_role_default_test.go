package server

// 016 follow-up: every operator-created task carries a role. The point of the
// test below is not that the default role grants "enough" tools - it is that the
// tool set a normally created task gets is EXACTLY the set a role-less task gets
// today, name for name. Anything less moves the regression instead of fixing it.

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/abdelrhmansilem/virusai/agent"
)

// workerToolList is the tool list a worker run assembles, before any role gate.
func workerToolList() []actool.CoreTool {
	ts := agent.NewToolSet(nil, "")
	return append(ts.WorkerTools(), actool.DefaultTools()...)
}

func toolNames(tools []actool.CoreTool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name())
	}
	sort.Strings(out)
	return out
}

func TestOperatorTaskGetsDefaultRoleWithIdenticalTools(t *testing.T) {
	s, _, request := trafficEvidenceServer(t)
	wireTools(s.m.PG(), nil)
	t.Cleanup(func() { agent.SetToolResolve(nil) })

	// The normal creation path: POST /api/tasks with no role in the body.
	var created struct {
		ID string `json:"id"`
	}
	resp := request("POST", "/api/tasks", `{
		"description": "default role test",
		"goal": "Against http://127.0.0.1:9/v1, confirm that a normally created task keeps exactly the tools it has today: the tool list a worker run assembles must match the role-less list name for name."
	}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create failed, HTTP %d: %s", resp.Code, resp.Body.String())
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("bad create response: %s", resp.Body.String())
	}
	taskID, err := strconv.ParseInt(created.ID, 10, 64)
	if err != nil || taskID == 0 {
		t.Fatalf("bad task id %q in %s", created.ID, resp.Body.String())
	}
	t.Cleanup(func() { _, _ = s.m.PG().Exec(`DELETE FROM tasks WHERE id=$1`, taskID) })

	// The stored role is the default, not empty.
	var stored string
	if err := s.m.PG().QueryRow(`SELECT COALESCE(role,'') FROM tasks WHERE id=$1`, taskID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != DefaultTaskRole {
		t.Fatalf("stored role = %q, want %q", stored, DefaultTaskRole)
	}

	// The run header a task run would see, and the tools that header yields.
	ri := agent.RunInfoFor(taskID, 0, 0)
	if ri.Role != DefaultTaskRole || ri.RoleMissing {
		t.Fatalf("run header = (%q, missing=%v), want (%q, false)", ri.Role, ri.RoleMissing, DefaultTaskRole)
	}
	withRole := toolNames(filterToolsForRun(agent.WithRunInfo(context.Background(), ri), s.m.PG(), workerToolList()))

	// The baseline is what a role-less run got before roles existed at all: the
	// unfiltered list. It is deliberately NOT "what a role-less run gets now",
	// because a role-less row now falls to the floor role - comparing against
	// that would let the floor silently redefine the baseline.
	legacy := toolNames(workerToolList())

	if len(withRole) != len(legacy) {
		t.Fatalf("default role changed the tool set: %d tools with the role, %d without", len(withRole), len(legacy))
	}
	for i := range legacy {
		if withRole[i] != legacy[i] {
			t.Fatalf("tool set differs at %d: %q with the role, %q without", i, withRole[i], legacy[i])
		}
	}
	t.Logf("identical tool sets: %d tools", len(withRole))
}

func TestTaskCreateRoleValidation(t *testing.T) {
	s, _, request := trafficEvidenceServer(t)

	// An explicit role is stored as given.
	var created struct {
		ID string `json:"id"`
	}
	resp := request("POST", "/api/tasks", `{"description":"explicit role","goal":"Against http://127.0.0.1:9/v1, confirm that a task created with an explicit role stores that role and refuses an unknown one, name for name against the seeded registry.","role":"recon"}`)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create with role failed, HTTP %d: %s", resp.Code, resp.Body.String())
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("bad create response: %s", resp.Body.String())
	}
	t.Cleanup(func() { _, _ = s.m.PG().Exec(`DELETE FROM tasks WHERE id=$1`, created.ID) })
	var stored string
	if err := s.m.PG().QueryRow(`SELECT COALESCE(role,'') FROM tasks WHERE id=$1`, created.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "recon" {
		t.Fatalf("stored role = %q, want recon", stored)
	}

	// An unknown role is refused at creation, not stored and left to fail later.
	resp = request("POST", "/api/tasks", `{"description":"bad role","goal":"Against http://127.0.0.1:9/v1, confirm that a task created with an unknown role is refused at creation rather than stored and left to fail later at run start.","role":"no-such-role"}`)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("unknown role: HTTP %d, want 400: %s", resp.Code, resp.Body.String())
	}
}
