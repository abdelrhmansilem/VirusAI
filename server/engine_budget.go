package server

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/llmrec"
)

// Hierarchical run budgets (agent/budget.go), off unless an VIRUSAI_*_BUDGET_* env
// var is set. Every helper here is a no-op when budgetFor returns nil.

// budgetFor returns the task's budget ledger, created on first use from the env;
// nil when no budget is configured (passthrough).
func (e *Engine) budgetFor(taskID string) *agent.BudgetLedger {
	if v, ok := e.budgets.Load(taskID); ok {
		return v.(*agent.BudgetLedger)
	}
	v, _ := e.budgets.LoadOrStore(taskID, newBudgetLedger())
	return v.(*agent.BudgetLedger)
}

// newBudgetLedger builds the ledger with the configured exhaustion policy.
func newBudgetLedger() *agent.BudgetLedger {
	l := agent.NewBudgetLedger(agent.BudgetsFromEnv())
	if l != nil {
		l.SetPolicy(agent.BudgetPolicyFromEnv())
	}
	return l
}

// budgetResume is the explicit resume of a policy=pause park (018 T024). The
// optional new cap comes from VIRUSAI_BUDGET_RESUME_{TOKENS,TURNS}.
func (e *Engine) budgetResume(taskID string) {
	l := e.budgetFor(taskID)
	if l == nil {
		return
	}
	env := func(k string) int64 {
		n, _ := strconv.ParseInt(strings.TrimSpace(os.Getenv(k)), 10, 64)
		return n
	}
	l.ResumeBudget(env("VIRUSAI_BUDGET_RESUME_TOKENS"), env("VIRUSAI_BUDGET_RESUME_TURNS"))
}

// budgetStop is the enforcement point of a planner round: it logs the remaining
// budget and, once no worker can be dispatched any more, starts the forced
// wrap-up (exactly once: the settle sequence with the budget words) and reports
// that the normal round must not run. ctx is the planner loop's context.
func (e *Engine) budgetStop(ctx context.Context, t *Task) bool {
	l := e.budgetFor(t.ID)
	if l == nil {
		return false
	}
	st := l.State()
	log.Printf("[budget] task %s planner round: %s", t.ID, st.Line())
	if st.Dispatch {
		return false
	}
	// FR-013 policy. stop (default): settle the task normally through the wrap-up.
	// pause: park the task and its graph nodes as budget_paused before this round's
	// LLM call and wait for an explicit resume.
	if l.Policy() == agent.BudgetPolicyPause {
		if l.BeginWrapup() {
			log.Printf("[budget] task %s budget exhausted (policy=pause), parking for an explicit resume", t.ID)
			if e.budgetPause != nil {
				e.budgetPause(t.ID, "budget exhausted (policy=pause)")
			}
		}
		return true
	}
	if l.BeginWrapup() {
		log.Printf("[budget] task %s cannot afford another worker (estimate %d tokens / %d turns), forced wrap-up",
			t.ID, st.Estimate.Tokens, st.Estimate.Turns)
		e.settleTask(ctx, t, true)
	}
	return true
}

// budgetRoundCtx attaches a planner round's budget (the one-line remaining
// budget, the wrap-up flag) and meters the round's own calls into the task.
func (e *Engine) budgetRoundCtx(ctx context.Context, t *Task, wrapup bool) context.Context {
	l := e.budgetFor(t.ID)
	if l == nil {
		return ctx
	}
	ctx = agent.WithBudgetRound(ctx, agent.BudgetRound{Line: l.State().Line(), WrapUp: wrapup})
	return llmrec.WithUsageSink(ctx, l.Record)
}

// budgetBlocksClaim reports whether a worker must not claim a new intent: the
// remaining task budget is below one worker's cost estimate, or the wrap-up started.
func (e *Engine) budgetBlocksClaim(taskID string) bool {
	l := e.budgetFor(taskID)
	return l != nil && !l.State().Dispatch
}

// budgetIntent opens the meter of one worker run: ctx meters its calls and
// clamps its turns; the returned meter feeds the tool hook. nil = no budget.
func (e *Engine) budgetIntent(ctx context.Context, taskID string) (context.Context, *agent.IntentMeter) {
	l := e.budgetFor(taskID)
	if l == nil {
		return ctx, nil
	}
	m := l.StartIntent()
	return llmrec.WithUsageSink(agent.WithIntentMeter(ctx, m), m.Record), m
}
