package report

import (
	"encoding/json"
	"testing"
)

func TestDetectSuppliedScoresFindsEachShape(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		want    []SuppliedScore
	}{
		{"numeric score", `{"cvss_score": 9.8}`, []SuppliedScore{{"cvss_score", "9.8"}}},
		{"string score", `{"cvss_score": "9.8"}`, []SuppliedScore{{"cvss_score", "9.8"}}},
		{"vector", `{"cvss_vector": "CVSS:3.1/AV:N/AC:L"}`, []SuppliedScore{{"cvss_vector", "CVSS:3.1/AV:N/AC:L"}}},
		{"base score alias", `{"cvss_base_score": 7.5}`, []SuppliedScore{{"cvss_base_score", "7.5"}}},
		{"cvss object", `{"cvss": {"score": 9.8, "vector": "CVSS:3.1/AV:N"}}`, []SuppliedScore{{"cvss", `{"score": 9.8, "vector": "CVSS:3.1/AV:N"}`}, {"cvss.score", "9.8"}, {"cvss.vector", "CVSS:3.1/AV:N"}}},
		{"cvss number", `{"cvss": 6.1}`, []SuppliedScore{{"cvss", "6.1"}}},
		{"zero is an attempt", `{"cvss_score": 0}`, []SuppliedScore{{"cvss_score", "0"}}},
		{"absent", `{"summary": "x"}`, nil},
		{"null", `{"cvss_score": null}`, nil},
		{"empty string", `{"cvss_score": ""}`, nil},
		{"bare score is not cvss", `{"score": 9.8}`, nil},
		{"empty payload", ``, nil},
	}
	for _, tc := range cases {
		got, err := DetectSuppliedScores(json.RawMessage(tc.payload))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%s: item %d = %+v, want %+v", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

func TestDetectSuppliedScoresRefusesNonObject(t *testing.T) {
	if _, err := DetectSuppliedScores(json.RawMessage(`[1,2,3]`)); err == nil {
		t.Fatal("a non-object payload must be reported, not silently treated as clean")
	}
}

func TestDetectSuppliedScoresTruncates(t *testing.T) {
	long := make([]byte, 500)
	for i := range long {
		long[i] = 'a'
	}
	got, err := DetectSuppliedScores(json.RawMessage(`{"cvss_vector": "` + string(long) + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want one attempt, got %v", got)
	}
	if len(got[0].Value) > maxSuppliedValueLen+len("…") {
		t.Fatalf("recorded value is not truncated: %d bytes", len(got[0].Value))
	}
}
