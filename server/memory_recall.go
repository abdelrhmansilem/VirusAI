package server

import (
	"context"
	"log"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// memoryRecallBudget is the hard cap on the recalled memory block appended to
// the worker/planner system prompts. Memory is context, not a second prompt.
const memoryRecallBudget = 1400

// memoryBlock renders durable memory for the active project: the global
// identity facts plus that project's own facts (identity, lesson, engagement),
// with hypothesis lines labelled UNCONFIRMED. No active project, no facts or a
// read failure all mean an empty block — recall never fails a run. The recalled
// ids get a best-effort last_used_at stamp.
func (s *Server) memoryBlock(ctx context.Context) string {
	pg := s.m.PG()
	if pg == nil {
		return ""
	}
	project, err := pg.ActiveProject()
	if err != nil || project == nil {
		return ""
	}
	facts, err := pg.RecallMemory(project.ID)
	if err != nil || len(facts) == 0 {
		return ""
	}
	block := db.RenderMemory(memoryValues(facts), memoryRecallBudget)
	if block == "" {
		return ""
	}
	ids := make([]int64, 0, len(facts))
	for _, f := range facts {
		ids = append(ids, f.ID)
	}
	if err := pg.TouchMemoryFacts(ctx, ids); err != nil {
		log.Printf("[memory] last_used_at stamp failed for project %d: %v", project.ID, err)
	}
	return block
}

// memoryValues dereferences recalled facts for db.RenderMemory, which takes
// values so rendering is a pure function of the data.
func memoryValues(facts []*db.MemoryFact) []db.MemoryFact {
	out := make([]db.MemoryFact, 0, len(facts))
	for _, f := range facts {
		out = append(out, *f)
	}
	return out
}

// wireTaskMemory attaches the recall block to the task's worker and planner at
// task start, next to wireTaskLessons. Nothing to recall => no block, no error.
func (s *Server) wireTaskMemory(wk *agent.Worker, pl *agent.Planner) {
	block := s.memoryBlock(context.Background())
	if block == "" {
		return
	}
	wk.SetMemoryBlock(block)
	pl.SetMemoryBlock(block)
}
