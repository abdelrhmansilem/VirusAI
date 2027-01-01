package strix

// 021 T018: the python side of the scope check, run from `go test ./...` so CI
// covers it. The repo has no python test runner, and a fence nobody runs is a
// fence nobody has.

import (
	"os/exec"
	"strings"
	"testing"
)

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
	// A run that collected nothing would also exit 0; say how many ran.
	if !strings.Contains(string(out), "Ran ") {
		t.Fatalf("scope_test produced no summary:\n%s", out)
	}
}
