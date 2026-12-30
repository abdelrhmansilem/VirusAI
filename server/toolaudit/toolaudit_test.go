package toolaudit

import (
	"strings"
	"testing"
)

// The refusal marker is the contract between a tool that refuses and the audit
// row that records it (018 FR-004): the code has to survive the round trip, and
// an ordinary error must not be mistaken for a refusal.
func TestRefusalCodeRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		res  string
		want string
	}{
		{"code and detail", Refused("scope_widening", `root_domain "other.net" is not inside the parent scope`).Flatten(), "scope_widening"},
		{"code only", Refused("stop_self", "").Flatten(), "stop_self"},
		{"empty code falls back", Refused("", "no reason given").Flatten(), "refused"},
		{"ordinary error is not a refusal", "create_agent failed: connection refused", ""},
		{"unterminated marker is not a refusal", "refused(scope_widening", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := refusalCode(c.res); got != c.want {
				t.Fatalf("refusalCode(%q)=%q want %q", c.res, got, c.want)
			}
		})
	}
}

// A refusal is still an error result for the model and for existing consumers;
// only the audit outcome becomes a new value.
func TestRefusedIsAnErrorResult(t *testing.T) {
	res := Refused("scope_widening", "wider than the parent")
	if !res.IsError {
		t.Fatal("a refusal must still read as an error result")
	}
	if !strings.HasPrefix(res.Flatten(), RefusalPrefix) {
		t.Fatalf("refusal text=%q want the %q prefix", res.Flatten(), RefusalPrefix)
	}
}
