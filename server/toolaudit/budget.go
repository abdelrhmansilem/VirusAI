package toolaudit

import (
	"context"
	"sync"
)

// FR-013. The per-tool call budget is a circuit breaker against a model that
// loops on a failing tool: after PerToolBudget calls to ONE tool within ONE
// budget key (default: the task id), the wrapped tool stops being invoked and
// the call returns a terminal TOOL_BUDGET_EXCEEDED error instead of retrying
// forever.
//
// This is deliberately a different mechanism from the intent token/turn budget
// (agent/budget.go, server/engine_budget.go) and the LLM-failover circuit
// breaker (server/llmpool.go). It counts calls to a single tool within a task.
const (
	// DefaultPerToolBudget is the recommended cap a host can opt into by setting
	// Deps.PerToolBudget. It is NOT enabled by default: Deps.PerToolBudget == 0
	// (the zero value) keeps every existing call site unlimited.
	DefaultPerToolBudget = 32

	// BudgetExceededErrorCode is both the ErrorCode written to the activity row
	// for a refused call and the typed token embedded in its terminal result.
	BudgetExceededErrorCode = "TOOL_BUDGET_EXCEEDED"
)

// budgetKey scopes a counter to one tool within one budget key (task).
type budgetKey struct{ tool, key string }

// budgetCounter is a concurrency-safe set of per-(tool, key) call counters.
// Exactly one instance lives on each wrapped tool; nothing is shared across
// wraps and there is no process-global counter across tasks.
type budgetCounter struct {
	mu sync.Mutex
	n  map[budgetKey]int
}

// take increments the (tool, key) counter and reports whether the limit has
// been exceeded (i.e. this call must be refused). The refused call is counted
// too, so once the breaker trips it stays open for the rest of the task.
func (b *budgetCounter) take(tool, key string, limit int) (exceeded bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.n == nil {
		b.n = make(map[budgetKey]int)
	}
	k := budgetKey{tool: tool, key: key}
	b.n[k]++
	return b.n[k] > limit
}

// budgetKey resolves the counter key: an explicit BudgetKey wins, otherwise
// the task id from Deps.TaskID, otherwise "" (one anonymous bucket).
func (d Deps) budgetKey(ctx context.Context) string {
	if d.BudgetKey != nil {
		return d.BudgetKey(ctx)
	}
	if d.TaskID != nil {
		return d.TaskID(ctx)
	}
	return ""
}
