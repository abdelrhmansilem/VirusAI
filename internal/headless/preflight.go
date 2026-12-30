package headless

// Preflight (specs/022-headless-ci T004): what a run needs before the engine is
// built.
//
// FR-002 is the reason this exists at all: a provider profile, a maximum budget
// and a timeout are required, and there is no unlimited default. A run that
// starts without a bound is a run that spends a pipeline's time and a provider's
// credit until someone notices, and a run that starts on a profile the engine
// cannot drive is a run that fails at its first tool call with the budget
// already spent.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Autumn-27/norma/llm"
	"github.com/abdelrhmansilem/virusai/agent"
	"github.com/abdelrhmansilem/virusai/db"
)

// SetupError is a run that cannot start for a reason other than scope: the
// profile, the budget or the timeout. It maps to exit code 1 - FR-004 keeps the
// scope refusal (3) distinct from a run that could not be set up at all.
type SetupError struct {
	Detail string
}

func (e *SetupError) Error() string {
	if e == nil {
		return "run cannot start"
	}
	return "run cannot start: " + e.Detail
}

// toolRunFormats are the wire formats this engine drives tool runs through: the
// formats agent.ConfigFrom resolves and the planner and workers build a provider
// from. A format missing here is refused at preflight rather than discovered
// mid-run, which is why this list is checked against the resolved format and not
// against the stored column (see resolvedFormat).
var toolRunFormats = map[llm.Format]bool{
	llm.FormatAnthropic:       true,
	llm.FormatOpenAI:          true,
	llm.FormatOpenAIResponses: true,
	agent.FormatOllama:        true,
}

// Preflight is one run's setup, checked before the engine is built.
type Preflight struct {
	Profile      *db.LLMProfile
	BudgetTokens int64
	BudgetTurns  int64
	Timeout      time.Duration
}

// Check reports the first thing missing, in the order an operator can act on it:
// the profile they chose, then the budget, then the timeout.
func (p Preflight) Check() error {
	if p.Profile == nil {
		return &SetupError{Detail: "no provider profile was given; a run needs the profile the planner and workers call"}
	}
	if err := checkProfileFormat(p.Profile); err != nil {
		return err
	}
	if p.BudgetTokens <= 0 {
		return &SetupError{Detail: fmt.Sprintf("no token budget was given for profile %q; a run needs a maximum budget (FR-002)", p.Profile.Name)}
	}
	if p.BudgetTurns <= 0 {
		return &SetupError{Detail: fmt.Sprintf("no turn budget was given for profile %q; a run needs a maximum budget (FR-002)", p.Profile.Name)}
	}
	if p.Timeout <= 0 {
		return &SetupError{Detail: fmt.Sprintf("no timeout was given for profile %q; a run needs a timeout (FR-002)", p.Profile.Name)}
	}
	return nil
}

// checkProfileFormat refuses a profile whose declared format the engine does not
// drive tool runs through, and names both the profile and the format so the
// operator knows which profile to replace and why.
//
// The empty column is allowed and is not a hole: it means "unset", and
// agent.ConfigFrom resolves it to anthropic, which is a format the engine
// drives. A non-empty format the engine does not know is the case worth
// refusing, because ConfigFrom does not fail on it either - it silently sends
// the profile to anthropic's wire format, and a run that starts there fails at
// its first tool call with the budget already spent.
func checkProfileFormat(p *db.LLMProfile) error {
	declared := strings.TrimSpace(p.Format)
	resolved := resolvedFormat(p)
	if declared == "" {
		return nil // unset: ConfigFrom's default applies, and the default is drivable
	}
	if toolRunFormats[llm.Format(declared)] {
		return nil
	}
	return &SetupError{Detail: fmt.Sprintf(
		"profile %q declares format %q, which this engine does not drive tool runs through (it would be sent as %q); pick a profile whose format this engine drives (%s)",
		p.Name, declared, resolved, strings.Join(knownFormats(), ", "))}
}

// resolvedFormat is the format the engine would actually use for this profile,
// not the stored column. agent.ConfigFrom applies a default for an empty or
// unrecognised format (anthropic), so the two differ exactly where a profile
// declares something the engine does not know - and the refusal says both, so
// the operator can see what would have happened.
func resolvedFormat(p *db.LLMProfile) llm.Format {
	return agent.ConfigFrom(p.Format, p.Model, p.BaseURL, p.APIKey, p.Proxy).Format
}

// knownFormats lists the drivable formats for the refusal message, sorted so the
// sentence reads the same on every run.
func knownFormats() []string {
	out := make([]string, 0, len(toolRunFormats))
	for f := range toolRunFormats {
		out = append(out, string(f))
	}
	sort.Strings(out)
	return out
}
