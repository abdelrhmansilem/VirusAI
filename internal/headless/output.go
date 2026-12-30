package headless

// Output and exit codes (specs/022-headless-ci T006, T007).
//
// A pipeline reads two things from a run: the exit code, which decides whether
// the job goes green, and the artifacts, which decide what a person sees. The
// JSON lines on stdout are the third reader - a wrapper that wants progress
// without parsing prose - and they exist only when stdout is not a terminal,
// because a terminal shows the summary instead and a prompt would be a hang.

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Exit codes (FR-004, as rewritten by the owner on 2026-12-30). The scope
// refusal (ExitNoScope) lives in scope.go with the refusal that produces it, and
// sits above these four.
//
// Two properties the numbers have to hold at once: 0 is the only code a consumer
// may trust without reading anything else, and a wrapper written against Strix's
// contract - 1 fatal, 2 findings - still reads the right thing. So the numbers
// that already meant something keep their meaning, and the one genuinely new
// state, "finished and clean but did not close its coverage", gets a number that
// did not exist before.
const (
	// ExitClean means the run finished, covered what it set out to cover, and
	// found nothing. Nothing else may produce it.
	ExitClean = 0
	// ExitNotFinished means the run itself did not finish (timeout, fatal error),
	// so there is no verdict to trust.
	ExitNotFinished = 1
	// ExitNotPass means the run finished and found at least one validated finding.
	// Findings plus open coverage is this code too: the finding is the more
	// specific answer, and both are non-zero.
	ExitNotPass = 2
	// ExitIncomplete means the run finished and found nothing, but did not close
	// the coverage it declared - a budget that ran out, gaps it did not follow up.
	// It exists because a run that analyzed half its scope is not a pass, and a
	// gate that reads only 0 must never be handed one.
	ExitIncomplete = 3
)

// Event is one line of non-interactive output (FR-003): the four fields a
// wrapper can rely on, with the payload in data.
type Event struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	RunID     string `json:"run_id"`
	Data      any    `json:"data"`
}

// Output is where a run's progress and summary go.
type Output struct {
	// Lines is stdout. When JSON is true each event is one line here.
	Lines io.Writer
	// Summary is stderr, and is written in both modes: a terminal shows the
	// summary, and a pipeline captures it without polluting the JSON stream.
	Summary io.Writer
	RunID   string
	// JSON is true when stdout is not a terminal.
	JSON bool
	// Now is the clock, so a test can pin timestamps.
	Now func() time.Time
}

func (o *Output) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now().UTC()
}

// Event writes one JSON line. In terminal mode it writes nothing: the summary is
// the interface there, and a mixed stream is unreadable to a person.
func (o *Output) Event(kind string, data any) error {
	if o == nil || !o.JSON || o.Lines == nil {
		return nil
	}
	if data == nil {
		data = struct{}{}
	}
	line, err := json.Marshal(Event{
		Type:      kind,
		Timestamp: o.now().Format(time.RFC3339),
		RunID:     o.RunID,
		Data:      data,
	})
	if err != nil {
		return fmt.Errorf("headless: encode %s event: %w", kind, err)
	}
	if _, err := o.Lines.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("headless: write %s event: %w", kind, err)
	}
	return nil
}

// Summaryf writes one line of the human summary. It goes to stderr in both
// modes so that a pipeline's JSON stream stays one object per line.
func (o *Output) Summaryf(format string, args ...any) {
	if o == nil || o.Summary == nil {
		return
	}
	fmt.Fprintf(o.Summary, format+"\n", args...)
}

// Outcome is how a run ended, in the terms the exit code and the summary need.
type Outcome struct {
	// Findings counts validated findings: a candidate that has not passed the
	// validator is not a finding, and counting it would fail a pipeline on a
	// guess.
	Findings int
	// TimedOut means the run's deadline passed before the task settled.
	TimedOut bool
	// Failed means the run aborted on an error.
	Failed bool
	// BudgetExhausted means the run stopped because it could not afford another
	// worker. The run itself completed; what it covered is what it could afford.
	BudgetExhausted bool
	// CoverageIncomplete means the coverage ledger records gaps the run did not
	// close.
	CoverageIncomplete bool
}

// ExitCode maps an outcome to FR-004's codes.
func (o Outcome) ExitCode() int {
	switch {
	case o.Failed, o.TimedOut:
		return ExitNotFinished
	case o.Findings > 0:
		return ExitNotPass
	case o.BudgetExhausted, o.CoverageIncomplete:
		return ExitIncomplete
	default:
		return ExitClean
	}
}

// Incomplete reports whether the run's result covers less than it appears to,
// with the reason a job summary can print. It is the check the CI action applies
// to a green run (FR-011) and the one the human summary states out loud.
func (o Outcome) Incomplete() (bool, string) {
	switch {
	case o.TimedOut:
		return true, "the run did not finish inside its timeout"
	case o.BudgetExhausted:
		return true, "the run stopped when its budget was exhausted"
	case o.CoverageIncomplete:
		return true, "the run left coverage gaps it did not close"
	}
	return false, ""
}

// Summarize writes the human summary and returns the exit code, so a caller
// cannot print one thing and exit with another.
func (o Outcome) Summarize(out *Output) int {
	code := o.ExitCode()
	switch code {
	case ExitNotPass:
		out.Summaryf("%d finding(s) in what was analyzed.", o.Findings)
	case ExitNotFinished:
		if o.TimedOut {
			out.Summaryf("The run did not finish inside its timeout; its artifacts cover only what ran.")
		} else {
			out.Summaryf("The run failed; its artifacts record what it reached.")
		}
	default:
		out.Summaryf("No findings in what was analyzed.")
	}
	if incomplete, reason := o.Incomplete(); incomplete {
		out.Summaryf("Incomplete: %s.", reason)
	}
	return code
}
