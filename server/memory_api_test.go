package server

import (
	"fmt"
	"net/http"
	"testing"
)

func TestMemoryIdentityAPI(t *testing.T) {
	_, m, request := p4aHarness(t)

	code, out := request(http.MethodGet, "/api/memory", "")
	if code != http.StatusOK {
		t.Fatalf("list identity status=%d body=%v", code, out)
	}
	if _, ok := out["facts"].([]any); !ok {
		t.Fatalf("list identity body=%v want a facts array", out)
	}

	text := p4aName("identity")
	code, out = request(http.MethodPost, "/api/memory", fmt.Sprintf(`{"text":%q}`, text))
	if code != http.StatusOK {
		t.Fatalf("create identity status=%d body=%v", code, out)
	}
	fact := out["fact"].(map[string]any)
	id := int64(fact["id"].(float64))
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM memory_facts WHERE id=$1`, id) })
	if fact["layer"] != "identity" || fact["state"] != "confirmed" || fact["project_id"] != nil {
		t.Fatalf("identity fact=%v", fact)
	}
	if fact["text"] != text {
		t.Fatalf("text=%v want %q", fact["text"], text)
	}

	code, out = request(http.MethodPost, "/api/memory", `{"text":"   "}`)
	if code != http.StatusBadRequest || out["error"] != "text cannot be empty" {
		t.Fatalf("blank identity status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodPost, "/api/memory", `{nope`); code != http.StatusBadRequest {
		t.Fatalf("bad json status=%d", code)
	}

	code, out = request(http.MethodPatch, fmt.Sprintf("/api/memory/%d", id), `{"state":"hypothesis"}`)
	if code != http.StatusBadRequest || out["error"] != "identity facts are always confirmed" {
		t.Fatalf("downgrade identity status=%d body=%v", code, out)
	}
	code, out = request(http.MethodPatch, fmt.Sprintf("/api/memory/%d", id), `{"text":"edited identity"}`)
	if code != http.StatusOK || out["fact"].(map[string]any)["text"] != "edited identity" {
		t.Fatalf("edit identity status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodPatch, "/api/memory/abc", `{"text":"x"}`); code != http.StatusBadRequest {
		t.Fatalf("bad fact id status=%d", code)
	}
	if code, _ = request(http.MethodPatch, "/api/memory/999999999", `{"text":"x"}`); code != http.StatusNotFound {
		t.Fatalf("missing fact status=%d", code)
	}

	if code, out = request(http.MethodDelete, fmt.Sprintf("/api/memory/%d", id), ""); code != http.StatusOK || out["deleted"] != true {
		t.Fatalf("delete identity status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodDelete, fmt.Sprintf("/api/memory/%d", id), ""); code != http.StatusNotFound {
		t.Fatalf("delete identity twice status=%d", code)
	}
}

func TestProjectMemoryAPIGate(t *testing.T) {
	_, m, request := p4aHarness(t)
	projectID, _ := p4aNewProject(t, m, request, "mem")

	// The generic create path must refuse a lesson; only promote may write one.
	code, out := request(http.MethodPost, fmt.Sprintf("/api/projects/%d/memory", projectID),
		`{"layer":"lesson","text":"only from a confirmed finding"}`)
	if code != http.StatusBadRequest || out["error"] != "lessons are promoted from confirmed findings" {
		t.Fatalf("lesson create status=%d body=%v", code, out)
	}
	code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/memory", projectID),
		`{"layer":"identity","text":"identity is global"}`)
	if code != http.StatusBadRequest {
		t.Fatalf("identity via project status=%d body=%v", code, out)
	}

	code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/memory", projectID),
		`{"layer":"engagement","text":"target runs ASP.NET ViewState"}`)
	if code != http.StatusOK {
		t.Fatalf("create engagement status=%d body=%v", code, out)
	}
	fact := out["fact"].(map[string]any)
	factID := int64(fact["id"].(float64))
	if fact["state"] != "hypothesis" || int64(fact["project_id"].(float64)) != projectID {
		t.Fatalf("engagement fact=%v", fact)
	}

	code, out = request(http.MethodPatch, fmt.Sprintf("/api/memory/%d", factID), `{"state":"confirmed"}`)
	if code != http.StatusOK || out["fact"].(map[string]any)["state"] != "confirmed" {
		t.Fatalf("confirm fact status=%d body=%v", code, out)
	}
	if code, out = request(http.MethodPatch, fmt.Sprintf("/api/memory/%d", factID), `{"state":"bogus"}`); code != http.StatusBadRequest {
		t.Fatalf("bogus state status=%d body=%v", code, out)
	}

	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/memory", projectID), "")
	if facts, _ := out["facts"].([]any); code != http.StatusOK || len(facts) != 1 {
		t.Fatalf("list memory status=%d body=%v", code, out)
	}
	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/memory?layer=lesson", projectID), "")
	if facts, _ := out["facts"].([]any); code != http.StatusOK || len(facts) != 0 {
		t.Fatalf("lesson filter status=%d body=%v", code, out)
	}
	if code, _ = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/memory?layer=bogus", projectID), ""); code != http.StatusBadRequest {
		t.Fatalf("bogus layer status=%d", code)
	}
	if code, _ = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/memory?state=bogus", projectID), ""); code != http.StatusBadRequest {
		t.Fatalf("bogus state filter status=%d", code)
	}
	if code, _ = request(http.MethodGet, "/api/projects/999999999/memory", ""); code != http.StatusNotFound {
		t.Fatalf("memory of missing project status=%d", code)
	}
	if code, _ = request(http.MethodPost, "/api/projects/999999999/memory", `{"layer":"engagement","text":"x"}`); code != http.StatusNotFound {
		t.Fatalf("fact on missing project status=%d", code)
	}

	if code, out = request(http.MethodDelete, fmt.Sprintf("/api/memory/%d", factID), ""); code != http.StatusOK || out["deleted"] != true {
		t.Fatalf("delete fact status=%d body=%v", code, out)
	}
}

func TestMemoryPromoteAPI(t *testing.T) {
	_, m, request := p4aHarness(t)
	projectID, _ := p4aNewProject(t, m, request, "promote")

	var findingID int64
	if err := m.pg.QueryRow(`INSERT INTO findings(vulnclass, summary, status)
VALUES ('TEST', 'p4a promote api', 'pending') RETURNING id`).Scan(&findingID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM findings WHERE id=$1`, findingID) })
	promote := func(body string) (int, map[string]any) {
		return request(http.MethodPost, fmt.Sprintf("/api/projects/%d/memory/promote", projectID), body)
	}

	code, out := promote(fmt.Sprintf(`{"finding_id":%d,"text":"too early"}`, findingID))
	if code != http.StatusConflict || out["error"] != "finding is not confirmed" {
		t.Fatalf("unconfirmed promote status=%d body=%v", code, out)
	}
	code, out = promote(`{"text":"no finding id"}`)
	if code != http.StatusBadRequest || out["error"] != "finding_id is required" {
		t.Fatalf("missing finding_id status=%d body=%v", code, out)
	}
	code, out = promote(`{"finding_id":999999999,"text":"ghost"}`)
	if code != http.StatusNotFound || out["error"] != "finding not found" {
		t.Fatalf("unknown finding status=%d body=%v", code, out)
	}

	if _, err := m.pg.Exec(`UPDATE findings SET status='confirmed' WHERE id=$1`, findingID); err != nil {
		t.Fatal(err)
	}
	code, out = promote(fmt.Sprintf(`{"finding_id":%d,"text":"confirmed findings only make lessons"}`, findingID))
	if code != http.StatusOK {
		t.Fatalf("promote status=%d body=%v", code, out)
	}
	fact := out["fact"].(map[string]any)
	if fact["layer"] != "lesson" || fact["state"] != "confirmed" || fact["source_kind"] != "finding" {
		t.Fatalf("lesson fact=%v", fact)
	}
	if int64(fact["source_id"].(float64)) != findingID || int64(fact["project_id"].(float64)) != projectID {
		t.Fatalf("lesson provenance=%v", fact)
	}

	code, out = promote(fmt.Sprintf(`{"finding_id":%d,"text":"again"}`, findingID))
	if code != http.StatusConflict || out["error"] != "finding is already promoted to a lesson in this project" {
		t.Fatalf("duplicate promote status=%d body=%v", code, out)
	}

	code, out = request(http.MethodGet, fmt.Sprintf("/api/projects/%d/memory?layer=lesson", projectID), "")
	if facts, _ := out["facts"].([]any); code != http.StatusOK || len(facts) != 1 {
		t.Fatalf("lesson list status=%d body=%v", code, out)
	}
}
