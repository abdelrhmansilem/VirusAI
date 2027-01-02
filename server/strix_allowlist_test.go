package server

// 021 T006: the allowlist is the fence, so the tests are about what it refuses.
// The private-address cases are the ones that matter: "it is only a lab box" is
// exactly the assumption that would put a scanner on a network nobody authorized.

import (
	"strings"
	"testing"
)

func mustAllowlist(t *testing.T, entries ...string) LabAllowlist {
	t.Helper()
	a, err := ParseLabAllowlist(entries)
	if err != nil {
		t.Fatalf("ParseLabAllowlist(%v): %v", entries, err)
	}
	return a
}

func TestLabAllowlistEmptyAuthorizesNothing(t *testing.T) {
	a := mustAllowlist(t)
	for _, host := range []string{"example.com", "10.0.0.5", "127.0.0.1", "169.254.169.254", "::1", "fd00::1"} {
		if a.Allows(host) {
			t.Fatalf("an empty allowlist allowed %s", host)
		}
	}
	if a.Len() != 0 {
		t.Fatalf("empty list reports %d entries", a.Len())
	}
}

func TestLabAllowlistPrivateAddressesAreNotImplicit(t *testing.T) {
	a := mustAllowlist(t, "lab.example.test")
	private := []string{"10.1.2.3", "172.16.5.5", "192.168.1.10", "127.0.0.1", "169.254.169.254", "fd00::1", "::1"}
	for _, host := range private {
		if a.Allows(host) {
			t.Fatalf("%s was allowed without being listed", host)
		}
		reason := a.RefusalReason(host)
		if !strings.Contains(reason, "private or reserved") {
			t.Fatalf("%s: the refusal does not say what kind of address it is: %q", host, reason)
		}
	}
}

func TestLabAllowlistExactHostsAndCIDRs(t *testing.T) {
	a := mustAllowlist(t, "lab.example.test", "10.20.0.0/16", "192.168.5.7")

	if !a.Allows("lab.example.test") {
		t.Fatal("a listed host was refused")
	}
	// Normalisation is the same one the rest of the product uses: case and a
	// trailing dot do not change identity.
	if !a.Allows("LAB.Example.Test.") {
		t.Fatal("case or a trailing dot changed the match")
	}
	if !a.Allows("10.20.9.9") {
		t.Fatal("an address inside a listed CIDR was refused")
	}
	if a.Allows("10.21.0.1") {
		t.Fatal("an address outside the CIDR was allowed")
	}
	if !a.Allows("192.168.5.7") {
		t.Fatal("a listed address was refused")
	}
	if a.Allows("lab.example.test.evil.test") {
		t.Fatal("a lookalike host was allowed")
	}
	// A CIDR authorizes addresses, never names that might resolve into it.
	if a.Allows("inside.example.test") {
		t.Fatal("a name was allowed by a CIDR entry")
	}
	if a.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", a.Len())
	}
}

func TestLabAllowlistRefusesEntriesItCannotHonour(t *testing.T) {
	for _, entry := range []string{
		"*.example.test",           // wildcard: authorizes more than was written
		"lab.example.test:443",     // a port would never match a host
		"https://lab.example.test", // a URL is not a host
		"10.0.0.0/33",              // not a prefix
		"not a host",               // a space
		"0.0.0.0/0",                // every address: no lab is the whole internet
		"::/0",                     // the same for v6
		"0.0.0.0/0 # copied",       // still a zero-length prefix, not a comment
	} {
		if _, err := ParseLabAllowlist([]string{entry}); err == nil {
			t.Fatalf("entry %q was accepted", entry)
		}
	}
	// A blank entry is skipped, not refused: a textarea leaves trailing lines.
	a, err := ParseLabAllowlist([]string{"", "  ", "lab.example.test"})
	if err != nil {
		t.Fatalf("blank entries were refused: %v", err)
	}
	if !a.Allows("lab.example.test") || a.Len() != 1 {
		t.Fatalf("blank entries changed the list: len=%d", a.Len())
	}
}

func TestNormalizeStrixTarget(t *testing.T) {
	cases := map[string]string{
		"https://Lab.Example.Test/path?q=1": "lab.example.test",
		"http://10.20.0.5:8080/admin":       "10.20.0.5",
		"lab.example.test:443":              "lab.example.test",
		"lab.example.test":                  "lab.example.test",
		"10.20.0.5":                         "10.20.0.5",
		"[fd00::1]:443":                     "fd00::1",
		"lab.example.test/":                 "lab.example.test",
	}
	for raw, want := range cases {
		got, err := NormalizeStrixTarget(raw)
		if err != nil {
			t.Fatalf("NormalizeStrixTarget(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("NormalizeStrixTarget(%q) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"", "   ", "https://", "not a host"} {
		if _, err := NormalizeStrixTarget(raw); err == nil {
			t.Fatalf("target %q was accepted", raw)
		}
	}
}

// The two halves compose: what an operator types as a target is matched against
// what they wrote on the list, with no special case in between.
func TestAllowlistMatchesNormalisedTarget(t *testing.T) {
	a := mustAllowlist(t, "lab.example.test", "10.20.0.0/16")
	for _, raw := range []string{"https://lab.example.test/app", "LAB.EXAMPLE.TEST:8443", "http://10.20.7.7:80"} {
		host, err := NormalizeStrixTarget(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !a.Allows(host) {
			t.Fatalf("%q normalised to %q and was refused", raw, host)
		}
	}
	host, err := NormalizeStrixTarget("https://public.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if a.Allows(host) {
		t.Fatal("a public target off the list was allowed")
	}
}
