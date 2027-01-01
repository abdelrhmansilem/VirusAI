package strix

// 021 T018 slice 3: spawn, ownership, stop and the audit row.
//
// The engine is replaced by a fake `strix` on PATH - a shell script that records
// its argv, starts a child of its own and sleeps. That is enough to prove the
// three things that matter without Docker: the scope check runs before anything
// starts, the process gets its own group, and cancel stops the group and writes
// the row.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeStrix writes a script named `strix` into dir and returns dir.
func fakeStrix(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// printf, not echo: `echo -n ...` would eat the -n the bridge passes.
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > fake-start.marker\n" +
		"sleep 60 &\n" +
		"echo $! > fake-child.pid\n" +
		"sleep 60\n"
	path := filepath.Join(dir, "strix")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// scanEnv is the environment one bridge process needs to be able to start a scan.
func scanEnv(t *testing.T, root, binDir, allowlist string) map[string]string {
	t.Helper()
	return map[string]string{
		"STRIX_BRIDGE_RUN_ROOT":  root,
		"STRIX_BRIDGE_POLICY":    "lab-only",
		"STRIX_BRIDGE_ALLOWLIST": allowlist,
		"STRIX_BINARY":           filepath.Join(binDir, "strix"),
		"PATH":                   binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
}

func writeAllowlist(t *testing.T, entries ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "allowlist.txt")
	body := "# lab\n" + strings.Join(entries, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitForFile(t *testing.T, path string, within time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		body, err := os.ReadFile(path)
		if err == nil && len(body) > 0 {
			return string(body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s did not appear within %s", path, within)
	return ""
}

// waitUntilDead polls for a pid to go away, for the asynchronous part of a signal.
func waitUntilDead(pid int, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return !processAlive(pid)
}

// processAlive asks the kernel: signal 0 is the existence check, and ESRCH is the
// only answer that means "gone".
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	// A zombie answers signal 0 as if it were running: a killed descendant whose
	// parent is gone is exactly that, so the state letter decides. The command
	// name sits in parentheses and may contain spaces, so the state is the first
	// field after the last closing paren.
	if body, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		if rest := strings.SplitN(string(body), ")", 2); len(rest) == 2 {
			if fields := strings.Fields(rest[1]); len(fields) > 0 {
				return fields[0] != "Z"
			}
		}
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// The scope check runs before anything is created or started (021 FR-006): a
// refused start leaves no run directory and no process.
func TestBridgeScanStartRefusedStartsNothing(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")

	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"https://public.example.com"}, "scope_assertion": "lab box",
	})
	if !isErr {
		t.Fatalf("an out-of-scope scan was started: %s", text)
	}
	if !strings.Contains(text, "not on the lab allowlist") {
		t.Fatalf("refusal = %q, want the allowlist reason", text)
	}
	if _, err := os.Stat(filepath.Join(root, "scan-1")); !os.IsNotExist(err) {
		t.Fatalf("a refused start created a run directory (err=%v)", err)
	}
}

func TestBridgeScanStartAndCancel(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")

	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box 10.20.0.5",
	})
	if isErr {
		t.Fatalf("an in-scope scan was refused: %s", text)
	}
	var started struct {
		ScanID string `json:"scan_id"`
		PID    int    `json:"pid"`
		PGID   int    `json:"pgid"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	runDir := filepath.Join(root, "scan-1")
	t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })

	args := waitForFile(t, filepath.Join(runDir, "fake-start.marker"), 10*time.Second)
	if !strings.Contains(args, "-n") || !strings.Contains(args, "lab.example.test") {
		t.Fatalf("the engine was started with %q, want -n and the target", args)
	}
	if started.PGID != started.PID {
		t.Fatalf("pgid %d != pid %d: the engine is not its own process group leader", started.PGID, started.PID)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(waitForFile(t, filepath.Join(runDir, "fake-child.pid"), 10*time.Second)))
	if err != nil {
		t.Fatalf("unreadable child pid: %v", err)
	}
	if !processAlive(childPID) {
		t.Fatal("the engine's own child is not running, so the stop below would prove nothing")
	}

	// Cancel stops the group, the grandchild included, and writes the row.
	auditText, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("cancel refused an owned scan: %s", auditText)
	}
	var audit struct {
		ScanID  string `json:"scan_id"`
		Action  string `json:"action"`
		Signal  string `json:"signal"`
		Stopped bool   `json:"stopped"`
	}
	if err := json.Unmarshal([]byte(auditText), &audit); err != nil {
		t.Fatalf("audit payload is not JSON: %s", auditText)
	}
	if audit.ScanID != "scan-1" || audit.Action != "cancel" || !audit.Stopped {
		t.Fatalf("audit = %+v, want a completed cancel of scan-1", audit)
	}
	// SIGTERM delivery to the group is asynchronous, so the descendants are given
	// a moment: the claim is that they die, not that they die in the same instant.
	if !waitUntilDead(started.PID, 5*time.Second) {
		t.Fatal("the engine is still alive after cancel")
	}
	if !waitUntilDead(childPID, 5*time.Second) {
		t.Fatal("the engine's child survived cancel: the process group was not stopped")
	}
	rows := strings.Split(strings.TrimSpace(readFile(t, filepath.Join(runDir, "audit.jsonl"))), "\n")
	if len(rows) != 1 {
		t.Fatalf("%d audit rows, want 1: %v", len(rows), rows)
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(rows[0]), &row); err != nil {
		t.Fatalf("audit row is not JSON: %v", err)
	}
	if row["signal"] == nil || row["at"] == nil {
		t.Fatalf("audit row lacks the signal or the time: %v", row)
	}

	// A second cancel has nothing of ours to stop any more.
	if text, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"}); !isErr {
		t.Fatalf("a second cancel was accepted: %s", text)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A run directory that already exists is not reused: the id is the operator's
// handle on one run, and two runs under it would share an audit log.
func TestBridgeScanStartRefusesAnExistingRunDirectory(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")
	if err := os.MkdirAll(filepath.Join(root, "scan-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	})
	if !isErr || !strings.Contains(text, "already has a run directory") {
		t.Fatalf("existing run dir = %q/%v, want a refusal", text, isErr)
	}
}

// After a restart the bridge owns nothing: the scan is reported and never
// stopped, because a pid it did not start is not its to kill.
func TestBridgeRestartDoesNotStopAForeignScan(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")

	first := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	first.initialize()
	text, isErr := first.callTool("scan_start", map[string]any{
		"scan_id": "scan-2", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	})
	if isErr {
		t.Fatalf("scan_start refused: %s", text)
	}
	var started struct {
		PID int `json:"pid"`
	}
	_ = json.Unmarshal([]byte(text), &started)
	t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })
	waitForFile(t, filepath.Join(root, "scan-2", "fake-start.marker"), 10*time.Second)

	// A second bridge process: its OWNED_SCANS is empty by construction.
	second := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	second.initialize()
	status, isErr := second.callTool("scan_status", map[string]any{"scan_id": "scan-2"})
	if isErr {
		t.Fatalf("scan_status refused: %s", status)
	}
	var got struct {
		Process struct {
			Alive bool `json:"alive"`
			Owned bool `json:"owned"`
		} `json:"process"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(status), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Process.Alive || got.Process.Owned {
		t.Fatalf("process = %+v, want alive and not owned by this bridge", got.Process)
	}
	if !strings.Contains(strings.Join(got.Notes, " "), "did not start it") {
		t.Fatalf("notes = %v, want the unowned process named", got.Notes)
	}
	if text, isErr := second.callTool("cancel", map[string]any{"scan_id": "scan-2"}); !isErr {
		t.Fatalf("the restarted bridge cancelled a scan it did not start: %s", text)
	}
	if !processAlive(started.PID) {
		t.Fatal("the scan was stopped by a bridge that did not start it")
	}
}
