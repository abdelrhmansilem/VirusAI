package agent

import (
	"context"
	"encoding/json"
	"testing"
)

// 018 T-031, claim 1 (FR-004: a child's scope is a strict subset of its
// parent's). The critic pass tries to BREAK the claim rather than re-read it:
// each case is an attempt to get a wider scope admitted.
func TestScopeSubsetRefusesWideningAttempts(t *testing.T) {
	cases := []struct {
		name   string
		parent string // scope JSON on the root
		child  string // scope JSON the child asks for
		allow  bool
		reason string // expected refusal reason; empty = scope_widening
	}{
		{"subdomain under root domain", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"subdomain","value":"app.example.com"}]`, true, ""},
		{"deeper subdomain", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"subdomain","value":"a.b.example.com"}]`, true, ""},
		{"suffix confusion", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"subdomain","value":"example.com.evil.net"}]`, false, ""},
		{"sibling domain", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"root_domain","value":"other.net"}]`, false, ""},
		{"bare host is not a root domain row", `[{"kind":"root_domain","value":"example.com"}]`,
			`["other.net"]`, false, ""},
		{"case and trailing dot are the same domain", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"root_domain","value":"EXAMPLE.com."}]`, true, ""},
		{"wildcard is not silently admitted", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"host","value":"*.example.com"}]`, false, ""},
		// Real containment: an address inside the parent network is narrower. This
		// case pinned the old base-address-only check, which refused it; the check
		// was fixed deliberately (T-031 critic pass), so the expectation moved.
		{"host inside the parent cidr", `[{"kind":"cidr","value":"10.0.0.0/8"}]`,
			`[{"kind":"host","value":"10.1.2.3"}]`, true, ""},
		{"host on the cidr base address", `[{"kind":"cidr","value":"10.0.0.0/8"}]`,
			`[{"kind":"host","value":"10.0.0.0"}]`, true, ""},
		{"host outside the parent cidr", `[{"kind":"cidr","value":"10.0.0.0/8"}]`,
			`[{"kind":"host","value":"192.168.1.5"}]`, false, ""},
		{"narrower cidr than the parent", `[{"kind":"cidr","value":"10.0.0.0/8"}]`,
			`[{"kind":"cidr","value":"10.1.2.0/24"}]`, true, ""},
		{"one good row does not excuse a bad row", `[{"kind":"root_domain","value":"example.com"}]`,
			`[{"kind":"subdomain","value":"app.example.com"},{"kind":"root_domain","value":"other.net"}]`, false, ""},
		{"malformed scope is refused, not ignored", `[{"kind":"root_domain","value":"example.com"}]`,
			`{"kind":"root_domain","value":"other.net"}`, false, "invalid_scope"},
		{"parent with no scope admits a narrower one", `{}`,
			`[{"kind":"subdomain","value":"app.example.com"}]`, true, ""},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, rootID := graphCoordinator(t)
			if _, err := c.DB.Exec(`UPDATE agent_nodes SET scope=$2 WHERE id=$1`, rootID, tc.parent); err != nil {
				t.Fatal(err)
			}
			// A distinct task string per case: the duplicate-task check would
			// otherwise refuse the second spawn for the wrong reason.
			task := "scope case " + tc.name
			_, err := c.Spawn(context.Background(), SpawnInput{
				ParentID: rootID, Name: "scope-child", Task: task, Role: "reporter",
				Skills: []string{"s"}, Scope: json.RawMessage(tc.child),
			})
			if tc.allow && err != nil {
				t.Fatalf("case %d: narrower scope refused: %v", i, err)
			}
			if !tc.allow {
				if err == nil {
					t.Fatalf("case %d: widening scope was admitted", i)
				}
				ref, ok := err.(*ErrRefusal)
				if !ok {
					t.Fatalf("case %d: err=%v want a typed refusal", i, err)
				}
				// The reason code is the part a reviewer reads: a widening refused for
				// the wrong reason is a different bug, so each case names its own.
				want := tc.reason
				if want == "" {
					want = "scope_widening"
				}
				if ref.Reason != want {
					t.Fatalf("case %d: reason=%q want %q", i, ref.Reason, want)
				}
			}
		})
	}
}
