package report

// 020b T020/T023: conformance against the published SARIF 2.1.0 schema.
//
// The schema is vendored at testdata/sarif-schema-2.1.0.json and read from disk, so
// the check needs no network: CI never depends on raw.githubusercontent.com being up,
// and a slow or flaky remote cannot turn the go job red for a reason unrelated to the
// code. The file is byte-for-byte the document published by the OASIS SARIF TC at the
// commit below, and the test verifies its SHA-256 on every run.
//
// Updating it is deliberately visible: replace the file, and the hash constant in this
// test changes in the same commit, so the diff shows exactly which rules changed and
// who accepted them. The provenance constants stay next to the hash for that reason -
// they say where the vendored bytes came from, not what the test fetches.
//
// Note on provenance rather than licence: the upstream file carries the OASIS IPR
// notice (RF on RAND). Vendoring it here is the project owner's decision, taken to keep
// CI offline; if that decision changes, deleting the file and restoring a fetch is the
// whole revert.
//
// The two failure modes stay apart on purpose. "schema file missing or not the pinned
// bytes" is a problem with the vendored copy; "artifact does not conform" is a problem
// with our output. A red job should not make the reader guess which.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// sarifSchemaURL records where the vendored document came from: the commit that
// matches the Approved Errata of SARIF 2.1.0. Never a branch, never "latest".
const sarifSchemaURL = "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/ffa72eb4d4d7504ac43736489b0444aff7afdd74/Schemata/sarif-schema-2.1.0.json"

// sarifSchemaSHA256 is the hash of the vendored document. Replacing the file without
// replacing this constant fails the test, which is the point: a schema change is a
// decision, not a side effect.
const sarifSchemaSHA256 = "c3b4bb2d6093897483348925aaa73af03b3e3f4bd4ca38cef26dcb4212a2682e"

// sarifSchemaFile is the vendored copy, relative to this package.
const sarifSchemaFile = "testdata/sarif-schema-2.1.0.json"

// loadPinnedSchema reads the vendored schema and refuses anything but the pinned bytes.
func loadPinnedSchema(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(sarifSchemaFile)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("schema file unavailable: %v (the SARIF 2.1.0 schema is vendored at %s)", err, path)
	}
	sum := sha256.Sum256(body)
	if got := hex.EncodeToString(sum[:]); got != sarifSchemaSHA256 {
		t.Fatalf("schema file does not match the pinned hash: %s hashes to %s, not the pinned %s - someone changed the file, so decide deliberately whether to accept the new one", path, got, sarifSchemaSHA256)
	}
	return body
}

func compileSchema(t *testing.T, raw []byte) *jsonschema.Schema {
	t.Helper()
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("schema file is not JSON: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("sarif-2.1.0.json", doc); err != nil {
		t.Fatalf("schema does not load: %v", err)
	}
	schema, err := compiler.Compile("sarif-2.1.0.json")
	if err != nil {
		t.Fatalf("schema does not compile as a schema: %v", err)
	}
	return schema
}

// TestSarifConformsToPublishedSchema is the check CI runs.
func TestSarifConformsToPublishedSchema(t *testing.T) {
	schema := compileSchema(t, loadPinnedSchema(t))

	cases := map[string][]byte{}
	raw, err := SARIF(sarifFixture(), SarifOptions{Version: "0.2.0-beta.1", GeneratedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	cases["findings"] = raw
	if empty, err := SARIF(nil, SarifOptions{}); err != nil {
		t.Fatal(err)
	} else {
		cases["empty"] = empty
	}
	for name, body := range cases {
		var doc any
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatalf("%s: output is not JSON: %v", name, err)
		}
		if err := schema.Validate(doc); err != nil {
			t.Fatalf("artifact does not conform to SARIF 2.1.0 (%s): %v", name, err)
		}
	}
}

// The pin has to stay a pin: a branch name or a short hash would let the checked
// rules change without anyone deciding to.
func TestSarifSchemaPinIsACommit(t *testing.T) {
	if !regexp.MustCompile(`/oasis-tcs/sarif-spec/[0-9a-f]{40}/Schemata/sarif-schema-2\.1\.0\.json$`).MatchString(sarifSchemaURL) {
		t.Fatalf("the schema URL is not pinned to a commit: %s", sarifSchemaURL)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(sarifSchemaSHA256) {
		t.Fatalf("the schema hash is not a sha256: %s", sarifSchemaSHA256)
	}
}
