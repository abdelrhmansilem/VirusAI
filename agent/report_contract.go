package agent

// 020b T005-T010: the strict report contract, as the tool sees it.
//
// report.ParsePayload decides what a complete report is; this file is how the
// tool reaches the two facts the payload cannot answer itself - where the
// workspace is, so a code location can be resolved, and whether an http
// exchange id is real traffic of this task. Both are injected by the host, the
// same way the finding recorder is: the agent package must not reach into the
// traffic store or the project layout on its own.

// ReportValidation carries the host-provided checks for a report payload. A
// nil function skips that check, which is what a caller with no task context
// (a bare ToolSet in a test, an offline tool listing) gets.
type ReportValidation struct {
	// WorkspaceRoot returns the absolute root code paths must resolve inside.
	WorkspaceRoot func() string
	// ExchangeExists reports whether the id is a traffic row of this task.
	ExchangeExists func(id string) (bool, error)
}

func (t *ToolSet) SetReportValidation(v ReportValidation)   { t.reportValidation = v }
func (w *Worker) SetReportValidation(v ReportValidation)    { w.reportValidation = v }
func (p *Planner) SetReportValidation(v ReportValidation)   { p.reportValidation = v }
func (m *MainAgent) SetReportValidation(v ReportValidation) { m.reportValidation = v }
