package server

import (
	"net/http"

	"github.com/abdelrhmansilem/virusai/agent/families"
)

// Phase 024 T014: the family roster the web view reads.
//
// The manifest is the only source: the roster reports what the engine enforces,
// including the class count per family, so a view can never show a family the
// gate would not recognise. Nothing here is cached or editable: the manifest is
// embedded in the binary and versioned.

type familyRosterEntry struct {
	Role       string   `json:"role"`
	Family     string   `json:"family"`
	ClassCount int      `json:"class_count"`
	Classes    []string `json:"classes"`
}

type familyRoster struct {
	Version      int                 `json:"version"`
	Source       string              `json:"source"`
	TotalClasses int                 `json:"total_classes"`
	Families     []familyRosterEntry `json:"families"`
	Shared       []families.Shared   `json:"shared"`
}

// familiesRoster serves GET /api/families.
func (s *Server) familiesRoster(w http.ResponseWriter, _ *http.Request) {
	m, err := families.Load()
	if err != nil {
		// The manifest is embedded, so a load failure means the binary was built
		// with a broken manifest. Say so instead of serving an empty roster that
		// reads like "there are no families".
		writeErr(w, http.StatusInternalServerError, "family manifest could not be loaded: "+err.Error())
		return
	}
	out := familyRoster{
		Version:      m.Version,
		Source:       m.Source,
		TotalClasses: len(m.Classes()),
		Families:     make([]familyRosterEntry, 0, len(m.Families)),
		Shared:       m.Shared,
	}
	if out.Shared == nil {
		out.Shared = []families.Shared{}
	}
	for _, f := range m.Families {
		out.Families = append(out.Families, familyRosterEntry{
			Role:       f.Role,
			Family:     f.Family,
			ClassCount: len(f.Classes),
			Classes:    f.Classes,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
