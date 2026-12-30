package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abdelrhmansilem/virusai/db"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// loadSarifSchema compiles the published SARIF 2.1.0 schema from testdata.
func loadSarifSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join("testdata", "sarif-2.1.0.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the SARIF schema is not vendored (%v); it is the contract these tests check against", err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s is not JSON: %v", path, err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("sarif-2.1.0.json", doc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("sarif-2.1.0.json")
	if err != nil {
		t.Fatalf("compile SARIF schema: %v", err)
	}
	return schema
}

// validateSarif checks a rendered document against the real schema, so a file we
// emit cannot be one that the tools consuming it choke on.
func validateSarif(t *testing.T, raw []byte) {
	t.Helper()
	schema := loadSarifSchema(t)
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if err := schema.Validate(doc); err != nil {
		t.Fatalf("output does not validate against SARIF 2.1.0: %v", err)
	}
}

func TestSarifValidatesAgainstThePublishedSchema(t *testing.T) {
	raw, err := SARIF(sarifFixture(), SarifOptions{
		Version:        "0.2.0-beta.1",
		InformationURI: "https://example.invalid",
		GeneratedAt:    time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	validateSarif(t, raw)
}

// A run with nothing in it is the case most likely to produce a document that
// looks fine and is not: an empty result list still has to be a valid log.
func TestEmptySarifValidates(t *testing.T) {
	raw, err := SARIF(nil, SarifOptions{})
	if err != nil {
		t.Fatal(err)
	}
	validateSarif(t, raw)
}

// A finding without a target, and one with every optional field populated, both
// have to validate - the two ends of the shape.
func TestSarifEdgeCasesValidate(t *testing.T) {
	raw, err := SARIF([]*db.DBFinding{{ID: 1, VulnClass: "XSS", Severity: "low"}}, SarifOptions{})
	if err != nil {
		t.Fatal(err)
	}
	validateSarif(t, raw)

	full, err := SARIF([]*db.DBFinding{{
		ID: 2, VulnClass: "SQL Injection", Name: "Union injection", Severity: "critical",
		Summary: "id reaches the query", Status: "confirmed", VerificationStatus: "verified",
		TaskDescription: "app.example",
	}}, SarifOptions{Version: "0.2.0-beta.1", InformationURI: "https://example.invalid", GeneratedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	validateSarif(t, full)
}

// And the validator has to be able to fail, or the test above proves nothing.
func TestSarifSchemaRejectsAMalformedDocument(t *testing.T) {
	schema := loadSarifSchema(t)
	var doc any
	if err := json.Unmarshal([]byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"x"}},"results":[{"ruleId":"a"}]}]}`), &doc); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(doc); err == nil {
		t.Fatal("a result without level, message or fingerprints validated")
	}
}
