package db

// 019d T014: the identity of a deterministic tool finding.
//
// Two ingests of the same scanner output, or a scanner run twice, must not
// produce two candidates for one hit. The key is one exported function so the
// 021 importer reuses it: two schemes would file the same nuclei result twice
// and no reviewer would notice until the report listed it.
//
// The key includes the match location. One template fires on five paths of the
// same host, and those are five findings, not one; collapsing them would hide
// four real results. Only when the scanner gives no matched-at does the key fall
// back to host plus template id, which is the coarser identity that is still
// better than a duplicate per ingest.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// ToolFindingKey is the dedupe key for a deterministic finding: host, template
// id and matched-at, normalised. Any empty part is skipped rather than written
// as a placeholder, so a scanner that omits matched-at and one that sends an
// empty string produce the same key.
func ToolFindingKey(host, templateID, matchedAt string) string {
	host = normaliseKeyPart(host)
	templateID = normaliseKeyPart(templateID)
	matchedAt = normaliseKeyPart(matchedAt)

	parts := make([]string, 0, 3)
	if host != "" {
		parts = append(parts, "host="+host)
	}
	if templateID != "" {
		parts = append(parts, "template="+templateID)
	}
	if matchedAt != "" {
		parts = append(parts, "at="+matchedAt)
	}
	if len(parts) == 0 {
		return ""
	}
	key := strings.Join(parts, "|")
	// Hashed so the column has one bounded width whatever a URL contains, and so
	// a query string full of credentials never lands in the findings table.
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("tool:%s", hex.EncodeToString(sum[:16]))
}

// normaliseKeyPart lowercases, trims, drops a trailing slash and collapses
// whitespace, because a scanner reporting "HTTPS://App.Example/login/" and
// "app.example/login" found the same thing.
func normaliseKeyPart(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimRight(s, "/")
	if strings.Contains(s, "://") {
		if i := strings.Index(s, "://"); i >= 0 {
			s = s[i+3:]
		}
	}
	s = strings.TrimSuffix(s, ":443")
	s = strings.TrimSuffix(s, ":80")
	return strings.Join(strings.Fields(s), " ")
}
