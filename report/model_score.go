package report

// 020b T004: a score the model sent is evidence of an attempt, not a value.
//
// FR-007 says the engine computes the vector, score and severity from the eight
// metrics, and that any model-supplied score is ignored and logged. The tool
// schema does not offer those fields, but a model emits fields it was not given
// (the traffic parameters already taught us that), so ignoring them has to be
// explicit rather than a consequence of the schema: a finding whose severity the
// model chose is exactly the finding a report cannot be trusted on, and it would
// be indistinguishable from an honest one afterwards.
//
// Detection lives here, next to the scoring it protects, so the list of fields
// that count as "the model set a score" is one place and is tested.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SuppliedScore is one CVSS value a caller tried to set itself. Field is the
// payload path that carried it (nested values are dotted, e.g. cvss.score) and
// Value is the rendered value, truncated so an oversized payload cannot fill the
// audit trail.
type SuppliedScore struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// scoreFields are the top-level keys treated as a model-supplied score. A bare
// "score" is deliberately absent: it is too ambiguous to accuse a caller of
// overriding CVSS with it, and logging noise in the audit trail is its own kind
// of dishonesty.
var scoreFields = []string{"cvss", "cvss_score", "cvss_base_score", "cvss_vector", "cvss_breakdown_score"}

// nestedScoreKeys are the keys read inside a "cvss" object.
var nestedScoreKeys = []string{"score", "base_score", "base", "vector"}

// maxSuppliedValueLen bounds one recorded value.
const maxSuppliedValueLen = 200

// DetectSuppliedScores reports every CVSS value present in a report payload.
// An absent field, null and an empty string are not attempts: they are what a
// model that filled a form it was given would send. Anything with a value is.
func DetectSuppliedScores(raw json.RawMessage) ([]SuppliedScore, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("report payload is not a JSON object: %w", err)
	}
	var out []SuppliedScore
	for _, field := range scoreFields {
		value, ok := payload[field]
		if !ok {
			continue
		}
		rendered, empty := renderSupplied(value)
		if empty {
			continue
		}
		out = append(out, SuppliedScore{Field: field, Value: rendered})
		if field != "cvss" {
			continue
		}
		// A "cvss" object is the shape a caller reaches for when it means to
		// supply several values at once; record each one it actually carried.
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(value, &nested); err != nil {
			continue
		}
		for _, key := range nestedScoreKeys {
			inner, ok := nested[key]
			if !ok {
				continue
			}
			rendered, empty := renderSupplied(inner)
			if empty {
				continue
			}
			out = append(out, SuppliedScore{Field: "cvss." + key, Value: rendered})
		}
	}
	return out, nil
}

// renderSupplied turns one raw value into the string recorded in the audit row.
// It reports empty for the values that are not an attempt: null, "", and the
// zero score a model sends when it does not know (0 is a real score, so it is
// kept - the field being present at all is the attempt).
func renderSupplied(raw json.RawMessage) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == `""` {
		return "", true
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		asString = strings.TrimSpace(asString)
		if asString == "" {
			return "", true
		}
		return truncate(asString), false
	}
	return truncate(trimmed), false
}

func truncate(s string) string {
	if len(s) <= maxSuppliedValueLen {
		return s
	}
	return s[:maxSuppliedValueLen] + "…"
}
