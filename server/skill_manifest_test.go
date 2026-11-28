package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/skill"
)

// loadShippedLibrary loads the real skills/library.json shipped with the
// repository. Tests skip cleanly when the manifest has not been generated yet
// (pre-005A checkouts).
func loadShippedLibrary(t *testing.T) *LibraryManifest {
	t.Helper()
	m, err := LoadSkillLibrary(filepath.Join("..", "skills", "library.json"))
	if err != nil {
		t.Fatalf("load skills/library.json: %v", err)
	}
	if m == nil {
		t.Skip("skills/library.json not generated yet (pre-005A checkout)")
	}
	return m
}

// Every manifest row must agree with the disk: the directory exists, the
// canonical sha256 matches, name == dir base name, and trust/status stay in
// their vocabularies. This is the G-evidence hash check the Skills page
// modification state is derived from.
func TestShippedSkillLibraryManifestMatchesDisk(t *testing.T) {
	m := loadShippedLibrary(t)
	if len(m.Skills) < 50 {
		t.Fatalf("manifest has %d entries, want >= 50 (10 bundled + 40 curated)", len(m.Skills))
	}
	firstParty := 0
	reviewed := 0
	for _, e := range m.Skills {
		if reason := ValidateLibraryEntry(e); reason != "" {
			t.Errorf("entry %s invalid: %s", e.Name, reason)
			continue
		}
		if info, err := os.Stat(filepath.Join("..", "skills", e.Name)); err != nil || !info.IsDir() {
			t.Errorf("entry %s: directory missing under skills/", e.Name)
			continue
		}
		if SkillEntryModified(e, filepath.Join("..", "skills")) {
			t.Errorf("entry %s: sha256 does not match the SKILL.md on disk (locally modified or stale manifest)", e.Name)
		}
		switch e.Trust {
		case "first-party":
			firstParty++
		case "reviewed":
			reviewed++
		}
		// SC-004: every entry shows a real source and a real date, zero unknown.
		if e.Source == "" || strings.EqualFold(e.Source, "unknown") || e.SourceRef == "" || strings.EqualFold(e.SourceRef, "unknown") || e.ImportedAt == "" {
			t.Errorf("entry %s: provenance incomplete (source=%q source_ref=%q imported_at=%q)", e.Name, e.Source, e.SourceRef, e.ImportedAt)
		}
		if e.Status != "ok" && e.Status != "degraded" {
			t.Errorf("entry %s: status %q outside the recorded vocabulary", e.Name, e.Status)
		}
	}
	if firstParty != 10 {
		t.Errorf("first-party entries = %d, want the 10 bundled skills", firstParty)
	}
	if reviewed < 40 {
		t.Errorf("reviewed entries = %d, want the 40 curated imports", reviewed)
	}
}

// FR-006: the 200-skill cap trims deterministically in manifest order —
// the kept set is a prefix, the overflow set the tail.
func TestCapSkillsIsDeterministic(t *testing.T) {
	entries := make([]LibraryEntry, 0, 205)
	for i := 0; i < 205; i++ {
		entries = append(entries, LibraryEntry{Name: padNum("skill-", i, 3)})
	}
	kept, overflow := CapSkills(entries, 200)
	if len(kept) != 200 || len(overflow) != 5 {
		t.Fatalf("kept=%d overflow=%d, want 200/5", len(kept), len(overflow))
	}
	if kept[0].Name != "skill-000" || kept[199].Name != "skill-199" {
		t.Errorf("kept head/tail = %s/%s, want the manifest-order prefix", kept[0].Name, kept[199].Name)
	}
	if overflow[0].Name != "skill-200" {
		t.Errorf("overflow head = %s, want skill-200", overflow[0].Name)
	}
	// The shipped library is far below the cap: no warning path.
	m := loadShippedLibrary(t)
	keptReal, overflowReal := CapSkills(m.Skills, SkillLibraryCap)
	if len(keptReal) != len(m.Skills) || len(overflowReal) != 0 {
		t.Errorf("shipped library over the cap: kept=%d overflow=%d", len(keptReal), len(overflowReal))
	}
}

// FR-005: a skill whose requirements are unmet is filtered out of the agent
// list entirely, and the reason names the concrete missing requirement.
func TestFilterSkillsForRunDropsDegraded(t *testing.T) {
	entries := []LibraryEntry{
		{Name: "needs-nothing", Requires: LibraryRequires{}},
		{Name: "needs-browser", Requires: LibraryRequires{MCPs: []string{"browser"}}},
		{Name: "cloud-iam-deep", Requires: LibraryRequires{Binaries: []string{"aws", "az"}}},
	}
	mcps := map[string]bool{"browser": true, "scopesentry": true}
	binaries := map[string]bool{"curl": true}
	available, degraded := FilterSkillsForRun(entries, mcps, binaries)
	if len(available) != 2 || len(degraded) != 1 {
		t.Fatalf("available=%d degraded=%d, want 2/1", len(available), len(degraded))
	}
	if degraded[0].Name != "cloud-iam-deep" {
		t.Errorf("degraded[0]=%s", degraded[0].Name)
	}
	if reason := SkillUnavailableReason(degraded[0], mcps, binaries); !strings.Contains(reason, "binary aws") || !strings.Contains(reason, "binary az") || !strings.HasPrefix(reason, "unmet:") {
		t.Errorf("reason=%q, want unmet: binary aws; binary az", reason)
	}
	if reason := SkillUnavailableReason(entries[0], mcps, binaries); reason != "" {
		t.Errorf("fully available skill has reason %q", reason)
	}
	// MCP case-insensitivity: the manifest records "ScopeSentry", the runtime
	// registry is matched lowercase.
	entries2 := []LibraryEntry{{Name: "api-recon", Requires: LibraryRequires{MCPs: []string{"ScopeSentry", "browser"}}}}
	avail2, deg2 := FilterSkillsForRun(entries2, map[string]bool{"scopesentry": true, "browser": true}, nil)
	if len(avail2) != 1 || len(deg2) != 0 {
		t.Errorf("case-insensitive MCP match failed: avail=%d degraded=%d", len(avail2), len(deg2))
	}
	// The real shipped library: cloud-iam-deep is degraded on a machine
	// without aws/az, everything else resolves.
	m := loadShippedLibrary(t)
	availReal, degReal := FilterSkillsForRun(m.Skills,
		map[string]bool{"browser": true, "scopesentry": true, "rea": true},
		binariesWithCurl())
	for _, e := range degReal {
		if e.Name != "cloud-iam-deep" {
			t.Errorf("unexpected degraded skill on the shipped library: %s (%v)", e.Name, e.Requires.Binaries)
		}
	}
	if len(availReal) != len(m.Skills)-len(degReal) {
		t.Errorf("filter lost entries: avail=%d degraded=%d total=%d", len(availReal), len(degReal), len(m.Skills))
	}
}

// binariesWithCurl returns the PATH view of the machine that shipped the
// manifest for the binaries the library actually declares. aws and az are
// absent from that PATH — exactly why cloud-iam-deep ships degraded.
func binariesWithCurl() map[string]bool {
	out := map[string]bool{}
	for _, b := range []string{"curl", "jadx", "gcloud", "kubectl", "docker", "git", "python3"} {
		out[b] = true
	}
	return out
}

// padNum formats a zero-padded name.
func padNum(prefix string, n, width int) string {
	return prefix + fmt.Sprintf("%0*d", width, n)
}

// SC-001 / plan §8: the shipped library loads through the real parser, every
// description is non-empty, and the aggregated description bytes stay under
// the prompt budget.
func TestSkillDescriptionsUnderBudget(t *testing.T) {
	dir := filepath.Join("..", "skills")
	reg, err := skill.LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir on shipped skills: %v", err)
	}
	list := reg.List()
	if len(list) < 50 {
		t.Fatalf("loader found %d skills, want >= 50", len(list))
	}
	for _, s := range list {
		if s.Description == "" {
			t.Errorf("skill %s has an empty description after parse", s.Name)
		}
	}
	total := SkillDescriptionsBytes(list)
	if SkillDescriptionBudgetExceeded(total) {
		t.Errorf("rendered description bytes %d exceed the %d prompt budget (plan §8)", total, 24*1024)
	}
	// Record the actual number so drift is visible in -v output.
	t.Logf("shipped skill descriptions: %d rendered bytes across %d skills (budget 24576)", total, len(list))
}
