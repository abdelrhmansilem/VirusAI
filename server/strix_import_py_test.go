package server

// 021 T021: the bridge's report mapping, run from `go test ./...`.
//
// The importer has two halves - the python that reads Strix's files and the Go
// that writes rows - and only the Go half would be covered by a Go test. This
// runs the python half too, with a count floor, because a suite that collects
// nothing still exits 0.

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// importMapTestCount is how many cases bridge/strix/import_map_test.py has.
const importMapTestCount = 20

func TestStrixImportMapPythonTests(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed - skipping the importer's mapping tests")
	}
	dir, err := filepath.Abs(filepath.Join("..", "bridge", "strix"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "-m", "unittest", "-v", "import_map_test")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("import_map_test failed: %v\n%s", err, out)
	}
	ran := regexp.MustCompile(`Ran (\d+) test`).FindStringSubmatch(string(out))
	if ran == nil {
		t.Fatalf("import_map_test produced no test count:\n%s", out)
	}
	count, err := strconv.Atoi(ran[1])
	if err != nil {
		t.Fatalf("unreadable test count %q: %v", ran[1], err)
	}
	if count < importMapTestCount {
		t.Fatalf("import_map_test ran %d cases, want at least %d:\n%s", count, importMapTestCount, out)
	}
}
