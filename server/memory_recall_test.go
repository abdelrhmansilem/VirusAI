package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMemoryRecallBlockScopedToActiveProject(t *testing.T) {
	s, m, request := p4aHarness(t)
	p4aClearActive(t, m)
	// Drop leftovers from an interrupted earlier run so the 1400-char budget is
	// spent on this test's facts.
	if _, err := m.pg.Exec(`DELETE FROM memory_facts WHERE project_id IS NULL AND text LIKE 'p4a-%'`); err != nil {
		t.Fatal(err)
	}

	identityText := p4aName("identity")
	code, out := request(http.MethodPost, "/api/memory", fmt.Sprintf(`{"text":%q}`, identityText))
	if code != http.StatusOK {
		t.Fatalf("create identity status=%d body=%v", code, out)
	}
	identityID := int64(out["fact"].(map[string]any)["id"].(float64))
	t.Cleanup(func() { _, _ = m.pg.Exec(`DELETE FROM memory_facts WHERE id=$1`, identityID) })

	aID, _ := p4aNewProject(t, m, request, "recall-a")
	bID, _ := p4aNewProject(t, m, request, "recall-b")
	markerA := p4aName("marker-a")
	markerB := p4aName("marker-b")
	for _, fact := range []struct {
		projectID int64
		marker    string
	}{{aID, markerA}, {bID, markerB}} {
		code, out := request(http.MethodPost, fmt.Sprintf("/api/projects/%d/memory", fact.projectID),
			fmt.Sprintf(`{"layer":"engagement","state":"confirmed","text":%q}`, fact.marker))
		if code != http.StatusOK {
			t.Fatalf("create fact status=%d body=%v", code, out)
		}
	}

	if code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/activate", aID), ""); code != http.StatusOK {
		t.Fatalf("activate a status=%d body=%v", code, out)
	}

	block := s.memoryBlock(context.Background())
	if block == "" {
		t.Fatal("recall block is empty for an active project with facts")
	}
	if !strings.Contains(block, markerA) {
		t.Fatalf("recall block missing active project fact %q:\n%s", markerA, block)
	}
	if !strings.Contains(block, identityText) {
		t.Fatalf("recall block missing global identity fact %q:\n%s", identityText, block)
	}
	if strings.Contains(block, markerB) {
		t.Fatalf("recall block leaked project B fact %q:\n%s", markerB, block)
	}
	if len(block) > memoryRecallBudget {
		t.Fatalf("recall block is %d bytes, budget %d", len(block), memoryRecallBudget)
	}

	var used *time.Time
	if err := m.pg.QueryRow(`SELECT last_used_at FROM memory_facts WHERE project_id=$1 AND text=$2`, aID, markerA).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used == nil {
		t.Fatal("recalled fact was not stamped with last_used_at")
	}

	if code, out = request(http.MethodPost, fmt.Sprintf("/api/projects/%d/activate", bID), ""); code != http.StatusOK {
		t.Fatalf("activate b status=%d body=%v", code, out)
	}
	block = s.memoryBlock(context.Background())
	if strings.Contains(block, markerA) {
		t.Fatalf("switching projects still recalled project A fact:\n%s", block)
	}
	if !strings.Contains(block, markerB) {
		t.Fatalf("recall block missing project B fact %q:\n%s", markerB, block)
	}
}

func TestMemoryRecallWithoutActiveProject(t *testing.T) {
	s, m, _ := p4aHarness(t)
	p4aClearActive(t, m)
	if block := s.memoryBlock(context.Background()); block != "" {
		t.Fatalf("recall without an active project returned %q", block)
	}
}
