package agent

import (
	"context"
	"sync"

	"github.com/abdelrhmansilem/virusai/db"
)

// RunInfo identifies WHICH run a tool call belongs to. Tool assembly only receives
// (ctx, agentKey) — the task/exploration ids live in the caller's arguments, not the
// ctx — so anything wired at assembly time (currently the Skill ledger in
// server/assembly.go) has no way to attribute a call to a task. Each run attaches
// its own RunInfo before calling AugmentTools; the wiring closure reads it once and
// captures it, so per-run attribution stays correct without threading parameters
// through the tool layer. Same pattern as TaskClock (see taskclock.go).
//
// Phase 016 adds the role header: Role is the task's role (loaded from the DB at
// run start), and RoleMissing flags a legacy task with no role row. The role
// header is the single source for the run's tool manifest — a model cannot set
// either field.
//
// Zero value = attribution unknown; every consumer must treat it as optional.
type RunInfo struct {
	TaskID        int64  // task registry id; 0 for non-task runs (chat sessions)
	ExplorationID int64  // exploration id; 0 when unknown
	IntentID      int64  // worker's intent node; 0 for planner/mainagent/chat
	SessionID     string // chat conversation id; empty for task runs
	Role          string // task role from the DB; empty when the task has no role row
	RoleMissing   bool   // true when the task has no role row (legacy behavior kept)
}

// explorationID reads a store's exploration id, tolerating a nil store (planner and
// worker runs can be driven without one in tests).
func explorationID(ts *db.ExplorationStore) int64 {
	if ts == nil {
		return 0
	}
	return ts.ID()
}

type runInfoKey struct{}

// WithRunInfo attaches run attribution to ctx.
func WithRunInfo(ctx context.Context, ri RunInfo) context.Context {
	return context.WithValue(ctx, runInfoKey{}, ri)
}

// RunInfoFrom reads the RunInfo (zero value if none attached).
func RunInfoFrom(ctx context.Context) RunInfo {
	if v, ok := ctx.Value(runInfoKey{}).(RunInfo); ok {
		return v
	}
	return RunInfo{}
}

// RoleResolver resolves a task's phase-016 role header from the DB. The server
// installs one at wiring time; with no resolver (unit tests, chat runs) a task is
// treated as role-missing, which keeps the pre-016 tool behavior.
type RoleResolver func(taskID int64) (role string, missing bool)

var (
	roleResolverMu sync.RWMutex
	roleResolver   RoleResolver
)

// SetRoleResolver installs (or, with nil, removes) the run-header role resolver.
func SetRoleResolver(f RoleResolver) {
	roleResolverMu.Lock()
	roleResolver = f
	roleResolverMu.Unlock()
}

// ResolveTaskRole returns the role header for a task. Unknown task / no resolver
// → missing=true (legacy behavior: keep all tools, flag role_missing).
func ResolveTaskRole(taskID int64) (role string, missing bool) {
	roleResolverMu.RLock()
	f := roleResolver
	roleResolverMu.RUnlock()
	if taskID <= 0 || f == nil {
		return "", true
	}
	return f(taskID)
}

// RunInfoFor builds a run header and fills the role fields from the installed
// resolver. All run sites use it so role attribution is identical across planner,
// worker and mainagent runs.
func RunInfoFor(taskID, explorationID, intentID int64) RunInfo {
	role, missing := ResolveTaskRole(taskID)
	return RunInfo{
		TaskID: taskID, ExplorationID: explorationID, IntentID: intentID,
		Role: role, RoleMissing: missing,
	}
}
