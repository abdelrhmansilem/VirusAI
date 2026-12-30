package agent

// 019f T024b: a ceiling on what one agent's prompt may weigh.
//
// The phase exists because a run that copies another product's prompt wholesale
// arrives with a prompt nobody here can size: it is long, it is in a language
// the rest of the system does not use, and every added agent pays for it on every
// turn. A budget makes that a build failure instead of a slow, expensive run.

import (
	"os"
	"strconv"
	"strings"
)

// DefaultPromptBudgetTokens is the ceiling for one agent's system prompt: the
// editable prompt body plus every code-owned block appended to it, plus the
// schemas of the tools that role carries.
//
// Measured on 2026-12-30 against the built-in prompts and tool sets (see
// TestPromptBudgetHoldsForEveryRole, which prints the measurement when it runs
// with -v):
//
//	pentest body            3,413   worker body             2,186
//	planner body            3,094   mainagent body            686
//	worker tools            5,883   planner tools           4,701
//	mainagent tools         7,475
//
// The heaviest role today is the pentest agent at about 9,300 tokens (body plus
// a worker-sized tool set). 16,000 leaves roughly 6,700 tokens - about 27,000
// characters - of room for legitimate growth, so an ordinary prompt edit or a
// new tool does not trip the gate, while a prompt that doubles or a wholesale
// port of another product's text does.
//
// Raising it buys room for longer prompts at the cost of context and money on
// every turn of every agent that carries them; lowering it starts refusing
// prompts that are fine today. It is one line either way, and the environment
// override below exists so it can be changed without a rebuild.
const DefaultPromptBudgetTokens = 16000

// promptBudgetEnv overrides the default at runtime.
const promptBudgetEnv = "VIRUSAI_PROMPT_BUDGET_TOKENS"

// PromptBudgetTokens returns the active budget: the environment override when it
// is a positive integer, the default otherwise. An unreadable value is ignored
// rather than treated as zero - a typo in a deployment variable must not refuse
// every prompt.
func PromptBudgetTokens() int {
	if raw := strings.TrimSpace(os.Getenv(promptBudgetEnv)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return DefaultPromptBudgetTokens
}

// EstimateTokens is the cheap, conservative token estimate used for the budget:
// four characters per token, rounded up.
//
// It is deliberately not a real tokenizer. A tokenizer per model would make the
// budget depend on which model is configured, and the budget exists to catch a
// prompt that has grown out of hand, not to be exact to the token. English prose
// runs about 4 characters per token; JSON schemas and code run denser, so this
// estimate undercounts them slightly - which is why the budget carries headroom.
func EstimateTokens(s string) int { return (len(s) + 3) / 4 }
