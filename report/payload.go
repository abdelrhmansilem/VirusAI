package report

// 020b T005-T010: the report payload a finding has to carry, and the reasons a
// payload is refused.
//
// Today report_finding accepts four fields and everything else is optional, so a
// finding can reach the database with no PoC, no counterevidence and a severity
// nobody justified. This is the contract that replaces it: fifteen required
// fields, nine optional ones, and every refusal names the field and what it
// needs. The messages are written for the model that has to correct itself, not
// for a human reading a stack trace.
//
// Two things are deliberately ours rather than Strix's: the wording of the
// messages (their source is not in this repository, and copying another
// product's text raises a licensing question on top of an availability one -
// the same call already made for the 019f prompts) and the floor on
// fix_verification, which is a length and a set of required subjects rather
// than a keyword match.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// FieldError is one refused field. Field is the payload key the caller used, so
// the model can map the message straight back onto its call.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e FieldError) Error() string { return e.Field + ": " + e.Message }

// ValidationErrors is every reason a payload was refused, in payload order.
// Returning all of them in one call is the point: a model that has to discover
// fifteen missing fields one round trip at a time burns the run's budget on
// retries.
type ValidationErrors []FieldError

func (v ValidationErrors) Error() string {
	parts := make([]string, 0, len(v))
	for _, e := range v {
		parts = append(parts, e.Error())
	}
	return "the finding was not filed:\n- " + strings.Join(parts, "\n- ")
}

// CodeLocation is one place in the code a finding points at. Only File is
// required; the line range and the before/after pair are what make a fix
// reviewable.
type CodeLocation struct {
	File      string `json:"file"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	Snippet   string `json:"snippet,omitempty"`
	Label     string `json:"label,omitempty"`
	FixBefore string `json:"fix_before,omitempty"`
	FixAfter  string `json:"fix_after,omitempty"`
}

// Payload is a validated report. The CVSS values are the engine's: Metrics is
// what the caller supplied, and Vector/Score/Severity are what this package
// computed from it.
type Payload struct {
	// Required (FR-001).
	Title                    string `json:"title"`
	Description              string `json:"description"`
	Impact                   string `json:"impact"`
	Target                   string `json:"target"`
	TechnicalAnalysis        string `json:"technical_analysis"`
	PocDescription           string `json:"poc_description"`
	PocScriptCode            string `json:"poc_script_code"`
	RemediationSteps         string `json:"remediation_steps"`
	Evidence                 string `json:"evidence"`
	Assumptions              string `json:"assumptions"`
	Counterevidence          string `json:"counterevidence"`
	Confidence               string `json:"confidence"`
	SeverityChangeConditions string `json:"severity_change_conditions"`
	FixEffort                string `json:"fix_effort"`

	// Optional (FR-002).
	Endpoint            string         `json:"endpoint,omitempty"`
	Method              string         `json:"method,omitempty"`
	CVE                 string         `json:"cve,omitempty"`
	CWE                 string         `json:"cwe,omitempty"`
	CodeLocations       []CodeLocation `json:"code_locations,omitempty"`
	HTTPExchangeIDs     []string       `json:"http_exchange_ids,omitempty"`
	ConfidenceRationale string         `json:"confidence_rationale,omitempty"`
	FixVerification     string         `json:"fix_verification,omitempty"`
	FixPRBody           string         `json:"fix_pr_body,omitempty"`

	// Computed (FR-007).
	Metrics  CVSSMetrics `json:"-"`
	Vector   string      `json:"cvss_vector"`
	Score    float64     `json:"cvss_score"`
	Severity string      `json:"severity"`
}

// requiredText lists the required free-text fields in the order a report reads:
// what it is, what it does, how it was proved, how it is fixed, and what argues
// against it. Each entry carries the message the model gets when it is blank.
var requiredText = []struct {
	field, hint string
}{
	{"title", "one line naming the vulnerability"},
	{"description", "what the vulnerability is and where it lives"},
	{"impact", "what an attacker gains, in concrete terms"},
	{"target", "the asset or endpoint affected"},
	{"technical_analysis", "the mechanism: why this input reaches that sink"},
	{"poc_description", "how the proof is run, step by step"},
	{"poc_script_code", "the exact request, command or script that proves it"},
	{"remediation_steps", "what to change, and how to verify the change"},
	{"evidence", "the output, response or measurement that shows it worked"},
	{"assumptions", "what has to hold for this to be exploitable"},
	{"counterevidence", "what you tried that did not work, and why the benign explanation is ruled out"},
	{"severity_change_conditions", "what would make this more or less severe"},
}

var confidenceValues = []string{"high", "medium", "low"}
var fixEffortValues = []string{"trivial", "low", "medium", "high"}

// maxExchangeIDs and maxExchangeIDLen are FR-008's bounds.
const (
	maxExchangeIDs   = 10
	maxExchangeIDLen = 128
	// minFixVerification is the floor under FR-010: a one-word "done" is not a
	// verification, and the subjects below are what the field has to address.
	minFixVerification = 60
)

// fixVerificationSubjects are the four things FR-010 requires the field to
// state. Each is checked as a word stem so the sentence can be written freely.
var fixVerificationSubjects = []struct{ label, stem string }{
	{"closure", "clos"},
	{"bypass review", "bypass"},
	{"preserved behaviour", "behav"},
	{"how each was checked", "check"},
}

// ValidationOptions carries what the payload cannot answer about itself: where
// the workspace is (for code paths) and whether a traffic row exists (for
// exchange ids). A nil function skips that check, which is what a caller with no
// task context gets; the tool always supplies both.
type ValidationOptions struct {
	WorkspaceRoot  string
	ExchangeExists func(id string) (bool, error)
}

// ParsePayload decodes and validates a report payload. On failure it returns
// every reason, and no payload: a half-valid report is not something a caller
// should be able to write.
func ParsePayload(raw json.RawMessage, opts ValidationOptions) (*Payload, error) {
	var in struct {
		Payload
		CVSSBreakdown map[string]string `json:"cvss_breakdown"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, ValidationErrors{{Field: "payload", Message: "the report is not a JSON object: " + err.Error()}}
	}
	p := in.Payload
	var errs ValidationErrors
	text := map[string]string{
		"title": p.Title, "description": p.Description, "impact": p.Impact, "target": p.Target,
		"technical_analysis": p.TechnicalAnalysis, "poc_description": p.PocDescription,
		"poc_script_code": p.PocScriptCode, "remediation_steps": p.RemediationSteps,
		"evidence": p.Evidence, "assumptions": p.Assumptions, "counterevidence": p.Counterevidence,
		"severity_change_conditions": p.SeverityChangeConditions,
	}
	for _, req := range requiredText {
		if strings.TrimSpace(text[req.field]) == "" {
			errs = append(errs, FieldError{Field: req.field, Message: "is required and cannot be blank; give " + req.hint})
		}
	}

	p.Confidence = strings.ToLower(strings.TrimSpace(p.Confidence))
	if p.Confidence == "" {
		errs = append(errs, FieldError{Field: "confidence", Message: "is required: one of " + strings.Join(confidenceValues, ", ")})
	} else if !contains(confidenceValues, p.Confidence) {
		errs = append(errs, FieldError{Field: "confidence", Message: fmt.Sprintf("%q is not valid; use one of %s", p.Confidence, strings.Join(confidenceValues, ", "))})
	}
	p.FixEffort = strings.ToLower(strings.TrimSpace(p.FixEffort))
	if p.FixEffort == "" {
		errs = append(errs, FieldError{Field: "fix_effort", Message: "is required: one of " + strings.Join(fixEffortValues, ", ")})
	} else if !contains(fixEffortValues, p.FixEffort) {
		errs = append(errs, FieldError{Field: "fix_effort", Message: fmt.Sprintf("%q is not valid; use one of %s", p.FixEffort, strings.Join(fixEffortValues, ", "))})
	}
	// FR-004: anything short of high has to say why it is not high.
	if p.Confidence != "" && p.Confidence != "high" && strings.TrimSpace(p.ConfidenceRationale) == "" {
		errs = append(errs, FieldError{Field: "confidence_rationale", Message: "is required when confidence is " + p.Confidence + ": say what is missing that keeps this from being high"})
	}

	metrics, mErr := metricsFromBreakdown(in.CVSSBreakdown)
	if mErr != nil {
		errs = append(errs, FieldError{Field: "cvss_breakdown", Message: mErr.Error()})
	} else {
		score, severity, sErr := BaseScore(metrics)
		if sErr != nil {
			errs = append(errs, FieldError{Field: "cvss_breakdown", Message: sErr.Error()})
		} else {
			p.Metrics, p.Vector, p.Score, p.Severity = metrics, metrics.Vector(), score, severity
		}
	}

	errs = append(errs, validateExchangeIDs(p.HTTPExchangeIDs, opts)...)
	locations, locErrs := validateCodeLocations(p.CodeLocations, opts.WorkspaceRoot)
	errs = append(errs, locErrs...)
	p.CodeLocations = locations
	if needsFixVerification(locations) && strings.TrimSpace(p.FixVerification) == "" {
		errs = append(errs, FieldError{Field: "fix_verification", Message: "is required when a code location carries fix_after: state that the fix closes the finding, that it was reviewed for bypasses, what behaviour it preserves, and how each was checked"})
	} else if v := strings.TrimSpace(p.FixVerification); v != "" {
		if len(v) < minFixVerification {
			errs = append(errs, FieldError{Field: "fix_verification", Message: fmt.Sprintf("is too short to be a verification (%d characters); it has to cover closure, bypass review, preserved behaviour and how each was checked", len(v))})
		}
		var missing []string
		low := strings.ToLower(v)
		for _, s := range fixVerificationSubjects {
			if !strings.Contains(low, s.stem) {
				missing = append(missing, s.label)
			}
		}
		if len(missing) > 0 {
			errs = append(errs, FieldError{Field: "fix_verification", Message: "does not address " + strings.Join(missing, ", ")})
		}
	}

	if len(errs) > 0 {
		return nil, errs
	}
	return &p, nil
}

// metricsFromBreakdown maps the eight JSON metric names onto CVSSMetrics. An
// unknown name is reported rather than ignored: a typo in a metric name would
// otherwise silently change the score.
func metricsFromBreakdown(in map[string]string) (CVSSMetrics, error) {
	if len(in) == 0 {
		return CVSSMetrics{}, fmt.Errorf("is required: give all eight metrics (%s)", strings.Join(breakdownNames, ", "))
	}
	known := map[string]bool{}
	for _, name := range breakdownNames {
		known[name] = true
	}
	var unknown []string
	for name := range in {
		if !known[strings.ToLower(name)] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return CVSSMetrics{}, fmt.Errorf("has unknown metric(s) %s; the eight metrics are %s", strings.Join(unknown, ", "), strings.Join(breakdownNames, ", "))
	}
	value := func(name string) string {
		for k, v := range in {
			if strings.EqualFold(k, name) {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	m := CVSSMetrics{
		AV: strings.ToUpper(value("attack_vector")),
		AC: strings.ToUpper(value("attack_complexity")),
		PR: strings.ToUpper(value("privileges_required")),
		UI: strings.ToUpper(value("user_interaction")),
		S:  strings.ToUpper(value("scope")),
		C:  strings.ToUpper(value("confidentiality")),
		I:  strings.ToUpper(value("integrity")),
		A:  strings.ToUpper(value("availability")),
	}
	if err := m.Validate(); err != nil {
		return CVSSMetrics{}, err
	}
	return m, nil
}

// ScoreBreakdown is metricsFromBreakdown plus the 020 score computation, for a
// caller holding a report's eight metrics rather than a vector. An external
// engine's JSON states the metrics, and 021 FR-010 requires the score to be
// recomputed here: a score in that JSON is never read.
func ScoreBreakdown(in map[string]string) (score float64, severity, vector string, err error) {
	m, err := metricsFromBreakdown(in)
	if err != nil {
		return 0, "", "", err
	}
	score, severity, err = BaseScore(m)
	if err != nil {
		return 0, "", "", err
	}
	return score, severity, m.Vector(), nil
}

// breakdownNames are the metric keys a caller supplies, in vector order.
var breakdownNames = []string{
	"attack_vector", "attack_complexity", "privileges_required", "user_interaction",
	"scope", "confidentiality", "integrity", "availability",
}

// validateExchangeIDs applies FR-008: at most ten, short, distinct after
// trimming, and each one a real row of this task's traffic.
func validateExchangeIDs(ids []string, opts ValidationOptions) ValidationErrors {
	if len(ids) > maxExchangeIDs {
		return ValidationErrors{{Field: "http_exchange_ids", Message: fmt.Sprintf("has %d entries; at most %d are allowed", len(ids), maxExchangeIDs)}}
	}
	var errs ValidationErrors
	seen := map[string]bool{}
	for i, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			errs = append(errs, FieldError{Field: "http_exchange_ids", Message: fmt.Sprintf("entry %d is empty", i+1)})
			continue
		}
		if len(id) > maxExchangeIDLen {
			errs = append(errs, FieldError{Field: "http_exchange_ids", Message: fmt.Sprintf("entry %d is %d characters; the limit is %d", i+1, len(id), maxExchangeIDLen)})
			continue
		}
		if seen[id] {
			errs = append(errs, FieldError{Field: "http_exchange_ids", Message: fmt.Sprintf("entry %d (%s) is listed twice; each exchange is cited once", i+1, id)})
			continue
		}
		seen[id] = true
		if opts.ExchangeExists != nil {
			ok, err := opts.ExchangeExists(id)
			if err != nil {
				errs = append(errs, FieldError{Field: "http_exchange_ids", Message: fmt.Sprintf("could not check %s: %v", id, err)})
				continue
			}
			if !ok {
				errs = append(errs, FieldError{Field: "http_exchange_ids", Message: fmt.Sprintf("%s is not traffic in this task; cite ids returned by traffic_search, or leave the field out", id)})
			}
		}
	}
	return errs
}

// validateCodeLocations applies FR-009. It returns the cleaned locations so a
// stored finding carries normalized paths rather than whatever the caller sent.
func validateCodeLocations(in []CodeLocation, root string) ([]CodeLocation, ValidationErrors) {
	if len(in) == 0 {
		return nil, nil
	}
	var errs ValidationErrors
	out := make([]CodeLocation, 0, len(in))
	for i, loc := range in {
		file := strings.TrimSpace(loc.File)
		if file == "" {
			errs = append(errs, FieldError{Field: "code_locations", Message: fmt.Sprintf("entry %d has no file", i+1)})
			continue
		}
		if filepath.IsAbs(file) || strings.HasPrefix(file, "~") {
			errs = append(errs, FieldError{Field: "code_locations", Message: fmt.Sprintf("entry %d (%s) is absolute; use a path relative to the workspace root", i+1, file)})
			continue
		}
		clean := filepath.Clean(file)
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			errs = append(errs, FieldError{Field: "code_locations", Message: fmt.Sprintf("entry %d (%s) escapes the workspace root", i+1, file)})
			continue
		}
		if root != "" {
			rootAbs, err := filepath.Abs(root)
			if err == nil {
				target := filepath.Join(rootAbs, clean)
				rel, relErr := filepath.Rel(rootAbs, target)
				if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					errs = append(errs, FieldError{Field: "code_locations", Message: fmt.Sprintf("entry %d (%s) resolves outside the workspace root", i+1, file)})
					continue
				}
			}
		}
		if loc.EndLine > 0 && loc.StartLine > loc.EndLine {
			errs = append(errs, FieldError{Field: "code_locations", Message: fmt.Sprintf("entry %d (%s) ends at line %d before it starts at %d", i+1, file, loc.EndLine, loc.StartLine)})
			continue
		}
		loc.File = clean
		out = append(out, loc)
	}
	return out, errs
}

func needsFixVerification(locations []CodeLocation) bool {
	for _, loc := range locations {
		if strings.TrimSpace(loc.FixAfter) != "" {
			return true
		}
	}
	return false
}

func contains(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}
