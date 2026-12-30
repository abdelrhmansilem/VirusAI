package report

// 020b T019 / FR-020: nothing secret reaches an artifact.
//
// The engine's config holds provider keys and its own session tokens, and a run's
// report quotes traffic, headers and command output - any of which can carry
// them. Redaction runs on every artifact on its way out, so a file that gets
// shared never contains a live credential.
//
// This is a scrubber, not a guarantee: it removes the shapes that are known to be
// secrets, and the finding report still tells an operator to check before
// publishing. A scrubber that claims completeness would be worse than none,
// because people would stop checking.

import "regexp"

// redactionRule is one pattern and the label left in its place.
type redactionRule struct {
	label string
	re    *regexp.Regexp
}

// redactionRules are ordered: the specific provider shapes first, the generic
// key/value shape last so it cannot eat a more precise label.
var redactionRules = []redactionRule{
	{"openai-key", regexp.MustCompile(`sk-[A-Za-z0-9_\-]{20,}`)},
	{"anthropic-key", regexp.MustCompile(`sk-ant-[A-Za-z0-9_\-]{20,}`)},
	{"github-token", regexp.MustCompile(`(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`)},
	{"aws-access-key", regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{"slack-token", regexp.MustCompile(`xox[baprs]-[A-Za-z0-9\-]{10,}`)},
	{"google-api-key", regexp.MustCompile(`AIza[0-9A-Za-z_\-]{35}`)},
	{"jwt", regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}`)},
	{"bearer-token", regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-]{16,}`)},
	{"private-key", regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)},
	{"credential-pair", regexp.MustCompile(`(?i)(api[_-]?key|secret|token|password)["']?\s*[:=]\s*["']?[A-Za-z0-9._\-]{16,}`)},
}

// Redact replaces every recognised secret with a labelled marker.
func Redact(body []byte) []byte {
	out := body
	for _, rule := range redactionRules {
		out = rule.re.ReplaceAll(out, []byte("[REDACTED:"+rule.label+"]"))
	}
	return out
}

// RedactString is Redact for text that is not already a byte slice.
func RedactString(s string) string { return string(Redact([]byte(s))) }
