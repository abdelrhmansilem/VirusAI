package report

// CVSS 3.1 base scoring (spec §7.1 and Appendix A of the CVSS v3.1
// specification). Only the eight base metrics are modelled: temporal and
// environmental metrics are not collected by the engine, and the base score is
// the number a report states. The score is computed here, never supplied by the
// model, so a finding cannot claim a severity it did not earn.
//
// The rounding follows Appendix A exactly: the score is rounded up to one
// decimal, not to the nearest one, and the arithmetic is done on scaled
// integers because the floating-point form of the rule disagrees with the
// published examples at the boundaries.

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// CVSSMetrics holds the eight CVSS 3.1 base metrics. Each field carries the
// single-letter value used in a vector string (AV:N, AC:L, ...).
type CVSSMetrics struct {
	AV string // Attack Vector: N, A, L, P
	AC string // Attack Complexity: L, H
	PR string // Privileges Required: N, L, H
	UI string // User Interaction: N, R
	S  string // Scope: U, C
	C  string // Confidentiality: N, L, H
	I  string // Integrity: N, L, H
	A  string // Availability: N, L, H
}

// cvssWeights are the metric weights from the specification's table 4.
var cvssWeights = map[string]map[string]float64{
	"AV": {"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2},
	"AC": {"L": 0.77, "H": 0.44},
	"UI": {"N": 0.85, "R": 0.62},
	"C":  {"H": 0.56, "L": 0.22, "N": 0.0},
	"I":  {"H": 0.56, "L": 0.22, "N": 0.0},
	"A":  {"H": 0.56, "L": 0.22, "N": 0.0},
}

// cvssPrivilegesRequired depends on Scope, which is why it is not in the table
// above.
var cvssPrivilegesRequired = map[string]map[string]float64{
	"U": {"N": 0.85, "L": 0.62, "H": 0.27},
	"C": {"N": 0.85, "L": 0.68, "H": 0.5},
}

// cvssMetricOrder is the order the metrics appear in a vector string.
var cvssMetricOrder = []string{"AV", "AC", "PR", "UI", "S", "C", "I", "A"}

// cvssMetricValues lists the allowed values per metric, for validation and for
// the error message a caller shows the model.
var cvssMetricValues = map[string][]string{
	"AV": {"N", "A", "L", "P"},
	"AC": {"L", "H"},
	"PR": {"N", "L", "H"},
	"UI": {"N", "R"},
	"S":  {"U", "C"},
	"C":  {"N", "L", "H"},
	"I":  {"N", "L", "H"},
	"A":  {"N", "L", "H"},
}

// metricValue returns one metric's value by its vector name.
func (m CVSSMetrics) metricValue(name string) string {
	switch name {
	case "AV":
		return m.AV
	case "AC":
		return m.AC
	case "PR":
		return m.PR
	case "UI":
		return m.UI
	case "S":
		return m.S
	case "C":
		return m.C
	case "I":
		return m.I
	case "A":
		return m.A
	}
	return ""
}

// Validate reports the first metric that is missing or carries a value outside
// its allowed set. The error names the metric and the values it accepts, which
// is what the model needs to correct itself.
func (m CVSSMetrics) Validate() error {
	for _, name := range cvssMetricOrder {
		value := strings.ToUpper(strings.TrimSpace(m.metricValue(name)))
		if value == "" {
			return fmt.Errorf("CVSS metric %s is required (allowed: %s)", name, strings.Join(cvssMetricValues[name], ", "))
		}
		ok := false
		for _, allowed := range cvssMetricValues[name] {
			if value == allowed {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("CVSS metric %s=%s is not valid (allowed: %s)", name, value, strings.Join(cvssMetricValues[name], ", "))
		}
	}
	return nil
}

// Vector renders the canonical CVSS 3.1 vector string.
func (m CVSSMetrics) Vector() string {
	var b strings.Builder
	b.WriteString("CVSS:3.1")
	for _, name := range cvssMetricOrder {
		b.WriteString("/")
		b.WriteString(name)
		b.WriteString(":")
		b.WriteString(strings.ToUpper(strings.TrimSpace(m.metricValue(name))))
	}
	return b.String()
}

// ParseVector reads a CVSS 3.1 base vector string. The "CVSS:3.1/" prefix is
// required; a 3.0 prefix is refused rather than silently scored with the 3.1
// table, because the two differ in how Privileges Required is weighted when the
// scope changes.
func ParseVector(vector string) (CVSSMetrics, error) {
	var m CVSSMetrics
	v := strings.TrimSpace(vector)
	const prefix = "CVSS:3.1"
	if !strings.HasPrefix(strings.ToUpper(v), prefix) {
		return m, fmt.Errorf("vector %q must start with %s", vector, prefix)
	}
	rest := strings.TrimPrefix(strings.ToUpper(v), prefix)
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		return m, fmt.Errorf("vector %q carries no metrics", vector)
	}
	seen := map[string]bool{}
	for _, part := range strings.Split(rest, "/") {
		if part == "" { // tolerate a trailing slash, which models emit routinely
			continue
		}
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			return m, fmt.Errorf("vector segment %q is not METRIC:VALUE", part)
		}
		name, value := kv[0], kv[1]
		if _, known := cvssMetricValues[name]; !known {
			return m, fmt.Errorf("vector metric %q is not a CVSS 3.1 base metric", name)
		}
		if seen[name] {
			return m, fmt.Errorf("vector metric %s appears twice", name)
		}
		seen[name] = true
		switch name {
		case "AV":
			m.AV = value
		case "AC":
			m.AC = value
		case "PR":
			m.PR = value
		case "UI":
			m.UI = value
		case "S":
			m.S = value
		case "C":
			m.C = value
		case "I":
			m.I = value
		case "A":
			m.A = value
		}
	}
	var missing []string
	for _, name := range cvssMetricOrder {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return m, fmt.Errorf("vector %q is missing %s", vector, strings.Join(missing, ", "))
	}
	if err := m.Validate(); err != nil {
		return m, err
	}
	return m, nil
}

// cvssRoundUp implements the specification's Appendix A roundup(): the smallest
// number with one decimal place that is greater than or equal to input, using
// the scaled-integer form so 4.000000000000001 does not round to 4.1.
func cvssRoundUp(input float64) float64 {
	scaled := int(math.Round(input * 100000))
	if scaled%10000 == 0 {
		return float64(scaled) / 100000
	}
	return float64(scaled/10000+1) / 10
}

// BaseScore computes the CVSS 3.1 base score for the eight base metrics and
// returns it with the qualitative severity rating. An invalid metric set is an
// error, never a zero score.
func BaseScore(m CVSSMetrics) (float64, string, error) {
	if err := m.Validate(); err != nil {
		return 0, "", err
	}
	scope := strings.ToUpper(strings.TrimSpace(m.S))
	av := cvssWeights["AV"][strings.ToUpper(strings.TrimSpace(m.AV))]
	ac := cvssWeights["AC"][strings.ToUpper(strings.TrimSpace(m.AC))]
	ui := cvssWeights["UI"][strings.ToUpper(strings.TrimSpace(m.UI))]
	pr := cvssPrivilegesRequired[scope][strings.ToUpper(strings.TrimSpace(m.PR))]
	c := cvssWeights["C"][strings.ToUpper(strings.TrimSpace(m.C))]
	i := cvssWeights["I"][strings.ToUpper(strings.TrimSpace(m.I))]
	a := cvssWeights["A"][strings.ToUpper(strings.TrimSpace(m.A))]

	// Impact Sub-Score.
	iss := 1 - (1-c)*(1-i)*(1-a)
	var impact float64
	if scope == "U" {
		impact = 6.42 * iss
	} else {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	// Exploitability Sub-Score.
	exploitability := 8.22 * av * ac * pr * ui

	if impact <= 0 {
		return 0, SeverityRating(0), nil
	}
	var score float64
	if scope == "U" {
		score = cvssRoundUp(math.Min(impact+exploitability, 10))
	} else {
		score = cvssRoundUp(math.Min(1.08*(impact+exploitability), 10))
	}
	return score, SeverityRating(score), nil
}

// SeverityRating maps a base score to the specification's qualitative rating
// (table 14).
func SeverityRating(score float64) string {
	switch {
	case score <= 0:
		return "none"
	case score < 4.0:
		return "low"
	case score < 7.0:
		return "medium"
	case score < 9.0:
		return "high"
	default:
		return "critical"
	}
}

// ScoreVector validates, scores and canonicalises in one call: it is what the
// report tool needs, and it guarantees the stored vector and the stored score
// came from the same metric set.
func ScoreVector(vector string) (score float64, severity, canonical string, err error) {
	m, err := ParseVector(vector)
	if err != nil {
		return 0, "", "", err
	}
	score, severity, err = BaseScore(m)
	if err != nil {
		return 0, "", "", err
	}
	return score, severity, m.Vector(), nil
}

// FormatScore renders a score the way reports state it (one decimal, never
// "10" for ten).
func FormatScore(score float64) string {
	return strconv.FormatFloat(score, 'f', 1, 64)
}
