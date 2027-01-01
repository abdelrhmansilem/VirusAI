package speccheck

// A citation in a spec is a claim about a line of code: `file:SYMBOL:line`. The
// claim rots the moment the file above it grows, and a rotted claim is worse than
// no claim - it sends a reader to a line that says something else.
//
// This test reads every citation in specs/ and fails when the symbol is not on
// the line it names, so a spec edit that moves code has to carry its numbers with
// it. It runs under `go test ./...`, which is what CI runs.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var citationRE = regexp.MustCompile(`([A-Za-z0-9_./-]+\.(?:go|py|ts|tsx|md|sql|json|sh)):([A-Za-z_][A-Za-z0-9_.]*):(\d+)`)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test's working directory")
		}
		dir = parent
	}
}

func TestSpecCitationsPointAtTheirSymbol(t *testing.T) {
	root := repoRoot(t)
	specsDir := filepath.Join(root, "specs")

	var checked int
	var problems []string

	err := filepath.Walk(specsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for i, line := range strings.Split(string(body), "\n") {
			for _, m := range citationRE.FindAllStringSubmatch(line, -1) {
				file, symbol, number := m[1], m[2], m[3]
				checked++
				where := fmt.Sprintf("%s:%d cites %s:%s:%s", rel, i+1, file, symbol, number)

				code, err := os.ReadFile(filepath.Join(root, file))
				if err != nil {
					problems = append(problems, where+" - no such file")
					continue
				}
				lines := strings.Split(string(code), "\n")
				n, err := strconv.Atoi(number)
				if err != nil || n < 1 || n > len(lines) {
					problems = append(problems, fmt.Sprintf("%s - line %s is outside the file (%d lines)", where, number, len(lines)))
					continue
				}
				if !strings.Contains(lines[n-1], symbol) {
					problems = append(problems, fmt.Sprintf("%s - that line is: %q", where, strings.TrimSpace(lines[n-1])))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no citations found under specs/ - the pattern or the path is wrong, and a check that checks nothing always passes")
	}
	if len(problems) > 0 {
		t.Fatalf("%d of %d citations do not point at their symbol:\n  %s", len(problems), checked, strings.Join(problems, "\n  "))
	}
	t.Logf("%d citations checked", checked)
}
