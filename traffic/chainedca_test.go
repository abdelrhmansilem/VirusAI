package traffic

import (
	"path/filepath"
	"testing"

	mcert "github.com/lqqyt2423/go-mitmproxy/cert"
)

// The desktop shell's certpin (specs/002 FR-012..FR-014) accepts a MITM
// connection only when the presented chain carries the pinned CA. go-mitmproxy
// serves the leaf alone, so the CA must be appended — verify chainedCA does
// that for every served leaf, on top of the underlying cache behaviour.
func TestChainedCAServesLeafPlusRoot(t *testing.T) {
	ca, err := mcert.NewSelfSignCA(filepath.Join(t.TempDir(), "_ca"))
	if err != nil {
		t.Fatal(err)
	}
	chained := chainedCA{ca}

	leaf, err := chained.GetCert("example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(leaf.Certificate) != 2 {
		t.Fatalf("chain length = %d, want 2 (leaf + issuing CA)", len(leaf.Certificate))
	}
	if root := chained.GetRootCA(); string(leaf.Certificate[1]) != string(root.Raw) {
		t.Fatal("second chain element is not the root CA DER")
	}

	// Cached path: the same wrapped chain must come back from the inner LRU.
	cached, err := chained.GetCert("example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(cached.Certificate) != 2 {
		t.Fatalf("cached chain length = %d, want 2", len(cached.Certificate))
	}

	if _, err := chained.GetCert("other.host"); err != nil {
		t.Fatal(err)
	}
}
