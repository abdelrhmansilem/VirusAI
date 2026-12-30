package report

// 020b T018 / FR-014: the deterministic half of duplicate detection.
//
// The key is target plus a root-cause signature: the vulnerability class and the
// finding's name, folded so that "SQL Injection" and "sql  injection" and
// "Union injection in id" and "union injection in id" land together. It is
// deliberately crude and explainable - it produces candidates, not verdicts, and
// the verdict is either a model's or "same key, take the first".
//
// The key never decides on its own that two findings are the same: a key match
// means "these two might be one defect", which is the question a reader wants
// asked, not answered.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// RootCauseKey folds a finding's target, class and name into a stable key.
func RootCauseKey(target, vulnClass, name string) string {
	fold := func(s string) string {
		var b strings.Builder
		dash := false
		for _, r := range strings.ToLower(strings.TrimSpace(s)) {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
				b.WriteRune(r)
				dash = false
			case r >= 0x80: // non-ASCII letters are content, not separators
				b.WriteRune(r)
				dash = false
			default:
				if !dash && b.Len() > 0 {
					b.WriteByte('-')
					dash = true
				}
			}
		}
		return strings.Trim(b.String(), "-")
	}
	parts := []string{fold(target), fold(vulnClass), fold(name)}
	joined := strings.Join(parts, "|")
	if strings.Trim(joined, "|") == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(joined))
	return hex.EncodeToString(sum[:16])
}

// DedupeCandidatesPrompt is the question a model is asked about candidates. It
// names the new finding, lists the candidates with the fields that matter for a
// root-cause judgement, and demands JSON so the answer can be parsed rather than
// scraped.
func DedupeCandidatesPrompt(newTitle, newClass, newTarget, newEvidence string, candidates []DedupeCandidate) string {
	var b strings.Builder
	b.WriteString("You are deciding whether a newly reported vulnerability is the same defect as one already in this report.\n\n")
	b.WriteString("Judge on technical root cause: the same mechanism reaching the same sink in the same component is a duplicate even if the payload, the parameter name or the severity differ. A different entry point, a different parameter, or a different privilege level is a separate finding even when it shares a narrative.\n\n")
	b.WriteString("NEW FINDING\n")
	b.WriteString("class: " + newClass + "\n")
	b.WriteString("title: " + newTitle + "\n")
	b.WriteString("target: " + newTarget + "\n")
	if trimmed := strings.TrimSpace(newEvidence); trimmed != "" {
		if len(trimmed) > 1200 {
			trimmed = trimmed[:1200] + "..."
		}
		b.WriteString("evidence: " + trimmed + "\n")
	}
	b.WriteString("\nCANDIDATES\n")
	for _, c := range candidates {
		b.WriteString("- id " + itoa(c.ID) + " | class: " + c.VulnClass + " | title: " + c.Name + " | severity: " + c.Severity + "\n")
		if strings.TrimSpace(c.Summary) != "" {
			summary := strings.TrimSpace(c.Summary)
			if len(summary) > 300 {
				summary = summary[:300] + "..."
			}
			b.WriteString("  summary: " + summary + "\n")
		}
	}
	b.WriteString("\nAnswer with JSON only, no prose: {\"canonical_id\": <the id of the finding this duplicates, or 0 if none does>, \"reason\": \"<one sentence naming the shared or different root cause>\"}\n")
	return b.String()
}

// DedupeCandidate is the little a judge needs to know about an existing finding.
type DedupeCandidate struct {
	ID        int64
	VulnClass string
	Name      string
	Severity  string
	Summary   string
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
