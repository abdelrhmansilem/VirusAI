package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFamiliesRoster covers 024 T014's data path: the roster reports every
// family in the manifest with its class count, and the counts add up to the
// taxonomy the gate enforces.
func TestFamiliesRoster(t *testing.T) {
	s := &Server{}
	rec := httptest.NewRecorder()
	s.familiesRoster(rec, httptest.NewRequest(http.MethodGet, "/api/families", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: want 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var got familyRoster
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not the roster JSON: %v", err)
	}
	if got.Version != 1 {
		t.Errorf("version: want 1, got %d", got.Version)
	}
	if len(got.Families) != 9 {
		t.Fatalf("families: want 9, got %d", len(got.Families))
	}
	sum := 0
	for _, f := range got.Families {
		if f.Role != "family-"+f.Family {
			t.Errorf("family %q: role %q is not family-%s", f.Family, f.Role, f.Family)
		}
		if f.ClassCount == 0 || f.ClassCount != len(f.Classes) {
			t.Errorf("family %q: class_count %d does not match %d classes", f.Family, f.ClassCount, len(f.Classes))
		}
		sum += f.ClassCount
	}
	if sum != got.TotalClasses {
		t.Errorf("total_classes %d does not match the sum of the families (%d)", got.TotalClasses, sum)
	}
	if got.TotalClasses != 89 {
		t.Errorf("total_classes: want 89, got %d", got.TotalClasses)
	}
	// The view shows the source, so an operator can see where the taxonomy came
	// from without opening the manifest.
	if got.Source == "" {
		t.Error("the roster does not carry the manifest source")
	}
	// An empty shared list must be an empty array, not null: a client rendering
	// it should not have to special-case the common case.
	if got.Shared == nil {
		t.Error("shared is null; it should be an empty array when no class is shared")
	}
}

// The route is mounted, so the page has something to call.
func TestFamiliesRouteIsMounted(t *testing.T) {
	s := &Server{}
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/families", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/families: want 200, got %d", rec.Code)
	}
}
