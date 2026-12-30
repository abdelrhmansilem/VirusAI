package server

// strictReport is a valid 020b report payload: every required field filled,
// eight metrics, nothing optional. A test overrides the one field it cares about
// instead of restating fifteen.
func strictReport(overrides map[string]any) map[string]any {
	base := map[string]any{
		"vulnclass":                  "TEST",
		"title":                      "Fixture vulnerability",
		"description":                "A fixture description of the vulnerability and where it lives.",
		"impact":                     "A fixture impact statement.",
		"target":                     "https://app.example/fixture",
		"technical_analysis":         "The fixture input reaches the fixture sink.",
		"poc_description":            "Run the fixture request.",
		"poc_script_code":            "curl -s 'https://app.example/fixture?x=1'",
		"remediation_steps":          "Fix the fixture and add a regression test.",
		"evidence":                   "The fixture response proved it.",
		"assumptions":                "The fixture host is reachable.",
		"counterevidence":            "Tried the benign variants; none reproduced it.",
		"confidence":                 "high",
		"severity_change_conditions": "Worse if the fixture data is reachable anonymously.",
		"fix_effort":                 "low",
		"cvss_breakdown": map[string]string{
			"attack_vector": "N", "attack_complexity": "L", "privileges_required": "N",
			"user_interaction": "N", "scope": "U", "confidentiality": "L",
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
