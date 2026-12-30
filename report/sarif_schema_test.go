package report

// 020b T020/T023: conformance against the published SARIF 2.1.0 schema.
//
// The schema is not vendored. It belongs to the OASIS SARIF TC, whose LICENSE.md
// is the OASIS IPR notice (RF on RAND) rather than a redistribution licence, so
// copying the file into this repository is a question for a lawyer, not for us.
// Instead the check fetches it from its canonical URL at a pinned commit and
// verifies its SHA-256 before using it: if the remote file ever changes, the job
// fails on the hash and someone decides deliberately rather than silently
// validating against different rules next month.
//
// The fetch is behind VIRUSAI_SARIF_SCHEMA_CHECK=1 so the suite still means
// something on a machine with no network: the structural tests in sarif_test.go
// run unconditionally, and this is an addition, not a replacement.
//
// The two failure modes are kept apart on purpose. "schema fetch failed" is a
// problem with the network or the pin; "artifact does not conform" is a problem
// with our output. A red job should not make the reader guess which.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// sarifSchemaURL is pinned to the commit that matches the Approved Errata of
// SARIF 2.1.0. Never a branch, never "latest": the pin is the point.
const sarifSchemaURL = "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/ffa72eb4d4d7504ac43736489b0444aff7afdd74/Schemata/sarif-schema-2.1.0.json"

// sarifSchemaSHA256 is the hash of that exact document.
const sarifSchemaSHA256 = "c3b4bb2d6093897483348925aaa73af03b3e3f4bd4ca38cef26dcb4212a2682e"

// schemaCheckEnabled reports whether the network check was asked for.
func schemaCheckEnabled() bool { return os.Getenv("VIRUSAI_SARIF_SCHEMA_CHECK") == "1" }

// fetchPinnedSchema downloads the schema and refuses anything but the pinned bytes.
func fetchPinnedSchema(t *testing.T) []byte {
	t.Helper()
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(sarifSchemaURL)
	if err != nil {
		t.Fatalf("schema fetch failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("schema fetch failed: %s returned %d", sarifSchemaURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		t.Fatalf("schema fetch failed: %v", err)
	}
	sum := sha256.Sum256(body)
	if got := hex.EncodeToString(sum[:]); got != sarifSchemaSHA256 {
		t.Fatalf("schema fetch failed: the document at the pinned URL hashes to %s, not the pinned %s - someone changed the file, so decide deliberately whether to accept the new one", got, sarifSchemaSHA256)
	}
	return body
}

func compileSchema(t *testing.T, raw []byte) *jsonschema.Schema {
	t.Helper()
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("schema fetch failed: the downloaded document is not JSON: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("sarif-2.1.0.json", doc); err != nil {
		t.Fatalf("schema fetch failed: %v", err)
	}
	schema, err := compiler.Compile("sarif-2.1.0.json")
	if err != nil {
		t.Fatalf("schema fetch failed: the downloaded document does not compile as a schema: %v", err)
	}
	return schema
}

// TestSarifConformsToPublishedSchema is the check CI runs.
func TestSarifConformsToPublishedSchema(t *testing.T) {
	if !schemaCheckEnabled() {
		t.Skip("set VIRUSAI_SARIF_SCHEMA_CHECK=1 to validate against the published SARIF 2.1.0 schema (fetches a pinned URL)")
	}
	schema := compileSchema(t, fetchPinnedSchema(t))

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
