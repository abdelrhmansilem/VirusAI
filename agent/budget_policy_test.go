package agent

import "testing"

// 018 T-024 / FR-013: the exhaustion policy is a configured choice, not a
// constant. `stop` ends the run through the wrap-up; `pause` parks the graph and
// waits for an explicit resume. These pin the policy and resume contracts the
// server's park/resume paths depend on.
func TestBudgetPolicyDefaultsToStop(t *testing.T) {
	l := NewBudgetLedger(NewBudget(100_000, 20), NewBudget(0, 0))
	if l == nil {
		t.Fatal("nil ledger for a capped task budget")
	}
	if got := l.Policy(); got != BudgetPolicyStop {
		t.Fatalf("default policy=%q want %q", got, BudgetPolicyStop)
	}
	l.SetPolicy(BudgetPolicyPause)
	if got := l.Policy(); got != BudgetPolicyPause {
		t.Fatalf("policy=%q want %q", got, BudgetPolicyPause)
	}
	// Anything that is not "pause" is stop: an unset or garbled env must never
	// silently park a run.
	for _, v := range []string{"", "PAUSE?", "stop", "pause-ish"} {
		l.SetPolicy(v)
		if v == "PAUSE?" || v == "pause-ish" {
			if got := l.Policy(); got != BudgetPolicyStop {
				t.Fatalf("SetPolicy(%q) left policy=%q, want stop", v, got)
			}
		}
	}
	l.SetPolicy("PAUSE")
	if got := l.Policy(); got != BudgetPolicyPause {
		t.Fatalf("case-insensitive pause: policy=%q", got)
	}
}

// ResumeBudget is a ceiling change, not a reset: spend is kept, the wrap-up
// latch is cleared, and a dimension passed as <=0 keeps its current cap.
func TestResumeBudgetKeepsSpendAndClearsWrapup(t *testing.T) {
	l := NewBudgetLedger(NewBudget(100_000, 10), NewBudget(0, 0))
	l.SetPolicy(BudgetPolicyPause)
	spend(l, 90_000)
	if !l.BeginWrapup() {
		t.Fatal("first BeginWrapup should win")
	}
	if l.BeginWrapup() {
		t.Fatal("wrap-up latch must be one-shot")
	}

	l.ResumeBudget(200_000, 0)
	// The latch was cleared, so the next wrap-up can run once more (and only once).
	if !l.BeginWrapup() {
		t.Fatal("resume did not clear the wrap-up latch: the run could never wrap up again")
	}
	if l.BeginWrapup() {
		t.Fatal("wrap-up latch is not one-shot after resume")
	}
	st := l.State()
	if st.Spent.Tokens != 90_000 {
		t.Fatalf("spent tokens=%d want 90_000 (resume must not reset spend)", st.Spent.Tokens)
	}
	if st.Task.Tokens != 200_000 {
		t.Fatalf("cap tokens=%d want 200_000", st.Task.Tokens)
	}
	if st.Task.Turns != 10 {
		t.Fatalf("cap turns=%d want the unchanged 10", st.Task.Turns)
	}
	if l.Policy() != BudgetPolicyPause {
		t.Fatalf("resume changed the policy to %q", l.Policy())
	}
}

// The env reader is the only place a deployment chooses the policy.
func TestBudgetPolicyFromEnv(t *testing.T) {
	cases := map[string]string{
		"":       BudgetPolicyStop,
		"stop":   BudgetPolicyStop,
		"pause":  BudgetPolicyPause,
		" PAUSE": BudgetPolicyPause,
		"paused": BudgetPolicyStop,
	}
	for in, want := range cases {
		t.Setenv("VIRUSAI_BUDGET_POLICY", in)
		if got := BudgetPolicyFromEnv(); got != want {
			t.Fatalf("BudgetPolicyFromEnv(%q)=%q want %q", in, got, want)
		}
	}
}
