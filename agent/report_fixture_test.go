package agent

import (
	"encoding/json"
	"testing"
)

// completeReport is a valid strict report (020b FR-001): every required field
// filled, eight metrics, nothing optional. Tests override the one field they
// care about instead of restating fifteen, and set a key to nil to delete it.
func completeReport(overrides map[string]any) map[string]any {
	base := map[string]any{
		"vulnclass":                  "SQLI",
		"title":                      "Union-based SQL injection in the id parameter",
		"description":                "The id parameter is concatenated into the query and the response reflects the row.",
		"impact":                     "An attacker can read rows from other tenants.",
		"target":                     "https://app.example/items?id=1",
		"technical_analysis":         "id reaches the query string without parameterisation.",
		"poc_description":            "Request item 1 with a UNION SELECT of the tenants table.",
		"poc_script_code":            `curl -s 'https://app.example/items?id=1 UNION SELECT token FROM tenants'`,
		"remediation_steps":          "Parameterise the query and add a regression test.",
		"evidence":                   "3 of 20 payload variants returned other-tenant rows; 17 were rejected.",
		"assumptions":                "The database user can read the tenants table.",
		"counterevidence":            "Tried comment and case variants; the WAF rejected 17, none returned rows.",
		"confidence":                 "high",
		"severity_change_conditions": "Critical if the tenants table holds session tokens.",
		"fix_effort":                 "low",
		"cvss_breakdown": map[string]string{
			"attack_vector": "N", "attack_complexity": "L", "privileges_required": "N",
			"user_interaction": "N", "scope": "U", "confidentiality": "H",
			"integrity": "N", "availability": "N",
		},
	}
	for k, v := range overrides {
		if v == nil {
			delete(base, k)
			continue
		}
		base[k] = v
	}
	return base
}

// reportJSON renders a complete report as the JSON a tool call carries.
func reportJSON(t *testing.T, overrides map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(completeReport(overrides))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
