package report

// 020b T020 / FR-016: SARIF 2.1.0 for the findings of one run.
//
// SARIF is the format the rest of the security tooling speaks: a code scanning
// dashboard, a CI gate, an editor. Emitting it means a VirusAI finding can be
// triaged where the fix is made instead of in a Markdown file nobody opens. The
// output is deliberately small - one run, one driver, one rule per finding class,
// one result per finding - because a consumer that has to guess which of our
// fields matter will guess wrong.
//
// Level mapping follows the finding's severity, not its status: a confirmed
// critical is an error, a medium is a warning, a low is a note. Status is carried
// in the result properties instead, so a dashboard can filter on it without
// losing the severity signal.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
)

// SarifLog is the document root of SARIF 2.1.0.
type SarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []SarifRun `json:"runs"`
}

// SarifRun is one tool invocation's results.
type SarifRun struct {
	Tool        SarifTool         `json:"tool"`
	Invocations []SarifInvocation `json:"invocations,omitempty"`
	Results     []SarifResult     `json:"results"`
}

type SarifTool struct {
	Driver SarifDriver `json:"driver"`
}

type SarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri,omitempty"`
	Rules          []SarifRule `json:"rules,omitempty"`
}

type SarifRule struct {
	ID                   string           `json:"id"`
	Name                 string           `json:"name,omitempty"`
	ShortDescription     SarifText        `json:"shortDescription"`
	DefaultConfiguration SarifRuleDefault `json:"defaultConfiguration"`
	Properties           map[string]any   `json:"properties,omitempty"`
}

type SarifRuleDefault struct {
	Level string `json:"level"`
}

type SarifText struct {
	Text string `json:"text"`
}

type SarifResult struct {
	RuleID              string            `json:"ruleId"`
	RuleIndex           int               `json:"ruleIndex"`
	Level               string            `json:"level"`
	Message             SarifText         `json:"message"`
	Locations           []SarifLocation   `json:"locations,omitempty"`
	PartialFingerprints map[string]string `json:"partialFingerprints"`
	Properties          map[string]any    `json:"properties,omitempty"`
}

type SarifLocation struct {
	PhysicalLocation SarifPhysicalLocation `json:"physicalLocation"`
}

type SarifPhysicalLocation struct {
	ArtifactLocation SarifArtifactLocation `json:"artifactLocation"`
	Region           *SarifRegion          `json:"region,omitempty"`
}

type SarifArtifactLocation struct {
	URI string `json:"uri"`
}

type SarifRegion struct {
	StartLine int `json:"startLine,omitempty"`
	EndLine   int `json:"endLine,omitempty"`
}

type SarifInvocation struct {
	ExecutionSuccessful bool   `json:"executionSuccessful"`
	StartTimeUTC        string `json:"startTimeUtc,omitempty"`
}

// SarifOptions carries what a finding does not know about the run it came from.
type SarifOptions struct {
	// Version is the product version reported as the driver version.
	Version string
	// InformationURI points at the project.
	InformationURI string
	// GeneratedAt is stamped on the invocation; zero leaves it out.
	GeneratedAt time.Time
}

// sarifSchema is the published schema URI for the version this emits.
const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

// SarifLevel maps a finding's severity to a SARIF level.
func SarifLevel(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "high":
		return "error"
	case "medium":
		return "warning"
	case "low":
		return "note"
	default:
		// An unlabelled finding is still a finding: a note keeps it visible
		// without claiming a severity nobody assigned.
		return "note"
	}
}

// SarifRuleID turns a finding class into a stable rule id: lowercase, with runs
// of anything that is not a letter or digit collapsed to a dash.
func SarifRuleID(vulnClass string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(vulnClass)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		return "virusai-finding"
	}
	return id
}

// SARIF renders findings as a SARIF 2.1.0 document. Results are ordered by rule
// id and then by finding id so two runs over the same data produce the same file.
func SARIF(findings []*db.DBFinding, opts SarifOptions) ([]byte, error) {
	driver := SarifDriver{
		Name:           "VirusAI",
		Version:        opts.Version,
		InformationURI: opts.InformationURI,
	}
	run := SarifRun{Tool: SarifTool{Driver: driver}, Results: []SarifResult{}}
	if !opts.GeneratedAt.IsZero() {
		run.Invocations = []SarifInvocation{{
			ExecutionSuccessful: true,
			StartTimeUTC:        opts.GeneratedAt.UTC().Format(time.RFC3339),
		}}
	}

	// Rules first, in a stable order: a rule's index is part of the output, so
	// building it in input order would make the file change when the findings
	// arrive in a different order.
	ruleName := map[string]string{}
	for _, f := range findings {
		if f == nil {
			continue
		}
		id := SarifRuleID(f.VulnClass)
		if _, ok := ruleName[id]; ok {
			continue
		}
		name := strings.TrimSpace(f.VulnClass)
		if name == "" {
			name = "VirusAI finding"
		}
		ruleName[id] = name
	}
	ruleIDs := make([]string, 0, len(ruleName))
	for id := range ruleName {
		ruleIDs = append(ruleIDs, id)
	}
	sort.Strings(ruleIDs)
	ruleIndex := make(map[string]int, len(ruleIDs))
	for i, id := range ruleIDs {
		ruleIndex[id] = i
		run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, SarifRule{
			ID:                   id,
			Name:                 id,
			ShortDescription:     SarifText{Text: ruleName[id]},
			DefaultConfiguration: SarifRuleDefault{Level: "warning"},
		})
	}

	results := make([]SarifResult, 0, len(findings))
	for _, f := range findings {
		if f == nil {
			continue
		}
		ruleID := SarifRuleID(f.VulnClass)
		level := SarifLevel(f.Severity)
		message := strings.TrimSpace(f.Name)
		if message == "" {
			message = strings.TrimSpace(f.Summary)
		}
		if message == "" {
			message = ruleName[ruleID]
		}
		result := SarifResult{
			RuleID:              ruleID,
			RuleIndex:           ruleIndex[ruleID],
			Level:               level,
			Message:             SarifText{Text: message},
			PartialFingerprints: map[string]string{"virusaiFindingId/v1": fmt.Sprintf("%d", f.ID)},
			Properties: map[string]any{
				"findingId": f.ID,
				"severity":  f.Severity,
				"status":    f.Status,
			},
		}
		if f.VerificationStatus != "" {
			result.Properties["verificationStatus"] = f.VerificationStatus
		}
		if loc := sarifLocationFor(f); loc != nil {
			result.Locations = []SarifLocation{*loc}
		}
		results = append(results, result)
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].RuleID != results[j].RuleID {
			return results[i].RuleID < results[j].RuleID
		}
		return results[i].Properties["findingId"].(int64) < results[j].Properties["findingId"].(int64)
	})
	run.Results = results

	doc := SarifLog{Version: "2.1.0", Schema: sarifSchema, Runs: []SarifRun{run}}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("render SARIF: %w", err)
	}
	return append(out, '\n'), nil
}

// sarifLocationFor points the result at something a reader can open. Findings
// carry no file location of their own yet (that is 020b's code_locations work),
// so the task description is used when there is one - it names the target the
// finding belongs to - and nothing is invented when there is not.
func sarifLocationFor(f *db.DBFinding) *SarifLocation {
	target := strings.TrimSpace(f.TaskDescription)
	if target == "" {
		return nil
	}
	return &SarifLocation{PhysicalLocation: SarifPhysicalLocation{
		ArtifactLocation: SarifArtifactLocation{URI: target},
	}}
}
