package strix

// 021 T018: the python side of the scope check, run from `go test ./...` so CI
// covers it. The repo has no python test runner, and a fence nobody runs is a
// fence nobody has.

import (
	"os/exec"
	"regexp"
	"strconv"
	"testing"
)

// scopeTestCount is how many cases scope_test.py has. A collection that breaks,
// or a file replaced with an empty class, still exits 0 and prints "Ran 0 tests" -
// so the count is checked, not just the exit code.
const scopeTestCount = 20

func TestBridgeScopePythonTests(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed - skipping the scope tests")
	}
	cmd := exec.Command(python, "-m", "unittest", "-v", "scope_test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("scope_test failed: %v\n%s", err, out)
	}
	ran := regexp.MustCompile(`Ran (\d+) test`).FindStringSubmatch(string(out))
	if ran == nil {
		t.Fatalf("scope_test produced no test count:\n%s", out)
	}
	count, err := strconv.Atoi(ran[1])
	if err != nil {
		t.Fatalf("unreadable test count %q: %v", ran[1], err)
	}
	if count < scopeTestCount {
		t.Fatalf("scope_test ran %d cases, want at least %d - a suite that collected nothing still exits 0:\n%s", count, scopeTestCount, out)
	}
}
