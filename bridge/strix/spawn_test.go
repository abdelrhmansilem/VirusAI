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
	// The row lives under the run root, not inside the scan directory: the engine
	// can delete its own directory, and it must not be able to delete the record.
	rows := strings.Split(strings.TrimSpace(readFile(t, filepath.Join(root, ".audit", "scan-1.jsonl"))), "\n")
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

// The engine runs as the same user with its working directory inside its own run
// directory, so it can delete that directory. The stop must not depend on it: the
// process is killed anyway, and the payload says the audit row could not be
// written rather than pretending the cancellation did not happen.
func TestBridgeCancelStopsEvenWhenTheRunDirectoryIsGone(t *testing.T) {
	root := t.TempDir()
	binDir := t.TempDir()
	// This fake deletes its own working directory and then sleeps.
	script := "#!/bin/sh\n" +
		"rm -rf \"$PWD\"\n" +
		"sleep 60\n"
	if err := os.WriteFile(filepath.Join(binDir, "strix"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	allow := writeAllowlist(t, "lab.example.test")
	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	})
	if isErr {
		t.Fatalf("scan_start refused: %s", text)
	}
	var started struct {
		PID int `json:"pid"`
	}
	_ = json.Unmarshal([]byte(text), &started)
	t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })

	// Wait for the engine to remove the directory it is running in.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(root, "scan-1")); os.IsNotExist(err) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(root, "scan-1")); !os.IsNotExist(err) {
		t.Fatalf("the fake engine did not remove its run directory (err=%v)", err)
	}

	auditText, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("cancel refused because the engine deleted its own directory: %s", auditText)
	}
	var audit struct {
		Stopped      bool   `json:"stopped"`
		AuditWritten bool   `json:"audit_written"`
		AuditError   string `json:"audit_error"`
	}
	if err := json.Unmarshal([]byte(auditText), &audit); err != nil {
		t.Fatalf("audit payload is not JSON: %s", auditText)
	}
	if !audit.Stopped {
		t.Fatalf("the scan was not stopped: %s", auditText)
	}
	// The row goes under the run root, so it is written even now; if it ever is
	// not, the payload has to say so instead of staying silent.
	if !audit.AuditWritten && audit.AuditError == "" {
		t.Fatalf("a failed audit write said nothing about why: %s", auditText)
	}
	if !waitUntilDead(started.PID, 5*time.Second) {
		t.Fatal("the engine survived cancel after deleting its own run directory")
	}
}

// A binary that exits at once must not be reported as a running scan.
func TestBridgeScanStartReportsAnExitedEngine(t *testing.T) {
	root := t.TempDir()
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "strix"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	allow := writeAllowlist(t, "lab.example.test")
	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	})
	if isErr {
		t.Fatalf("scan_start refused: %s", text)
	}
	var started struct {
		State    string `json:"state"`
		ExitCode *int   `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil {
		t.Fatal(err)
	}
	if started.State == "running" {
		t.Fatalf("an engine that exited at once was reported as running: %s", text)
	}
	if started.ExitCode == nil || *started.ExitCode != 0 {
		t.Fatalf("exit code = %v, want 0: %s", started.ExitCode, text)
	}
	// And it is not owned, so there is nothing to cancel.
	if cancelText, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"}); !isErr {
		t.Fatalf("an exited engine was cancellable: %s", cancelText)
	}
}

// A failed audit write must not leave the stopped scan owned: ownership is
// released whatever happened after the stop.
func TestBridgeCancelReleasesOwnershipEvenWhenTheAuditFails(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")
	// A regular file where the audit directory should be makes the write fail.
	if err := os.WriteFile(filepath.Join(root, ".audit"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"lab.example.test"}, "scope_assertion": "x",
	})
	if isErr {
		t.Fatalf("scan_start refused: %s", text)
	}
	var started struct {
		PID int `json:"pid"`
	}
	_ = json.Unmarshal([]byte(text), &started)
	t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })

	auditText, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"})
	if isErr {
		t.Fatalf("cancel turned a failed audit write into a refusal: %s", auditText)
	}
	var audit struct {
		Stopped      bool   `json:"stopped"`
		AuditWritten bool   `json:"audit_written"`
		AuditError   string `json:"audit_error"`
	}
	if err := json.Unmarshal([]byte(auditText), &audit); err != nil {
		t.Fatal(err)
	}
	if !audit.Stopped || audit.AuditWritten || audit.AuditError == "" {
		t.Fatalf("audit = %+v, want stopped with an unwritten row and a reason", audit)
	}
	if second, isErr := c.callTool("cancel", map[string]any{"scan_id": "scan-1"}); !isErr {
		t.Fatalf("the stopped scan is still owned: %s", second)
	}
}

// 021 FR-007: one scan at a time by default. A second start is refused with the
// limit named, and nothing is created for it - and the limit is a configuration
// value, not a constant, so raising it lets the second one through.
func TestBridgeScanStartEnforcesTheConcurrencyLimit(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")
	env := scanEnv(t, root, binDir, allow)

	c := startBridgeEnv(t, env)
	c.initialize()
	first, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if isErr {
		t.Fatalf("the first scan was refused: %s", first)
	}
	var started struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal([]byte(first), &started); err != nil {
		t.Fatalf("payload is not JSON: %s", first)
	}
	t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })

	second, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-2", "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if !isErr {
		t.Fatalf("a second scan started while one was running: %s", second)
	}
	if !strings.Contains(second, "limit is 1") {
		t.Fatalf("refusal = %q, want the limit named", second)
	}
	if _, err := os.Stat(filepath.Join(root, "scan-2")); err == nil {
		t.Fatal("a refused start left a run directory behind")
	}
}

// The same start is allowed when the operator raised the limit, so the refusal
// above is the configuration and not a hard-coded one.
func TestBridgeScanStartHonoursARaisedLimit(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")
	env := scanEnv(t, root, binDir, allow)
	env["STRIX_BRIDGE_MAX_CONCURRENT"] = "2"

	c := startBridgeEnv(t, env)
	c.initialize()
	var pids []int
	for _, id := range []string{"scan-1", "scan-2"} {
		text, isErr := c.callTool("scan_start", map[string]any{
			"scan_id": id, "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
		})
		if isErr {
			t.Fatalf("%s was refused with the limit raised to 2: %s", id, text)
		}
		var started struct {
			PID int `json:"pid"`
		}
		if err := json.Unmarshal([]byte(text), &started); err != nil {
			t.Fatalf("payload is not JSON: %s", text)
		}
		pids = append(pids, started.PID)
	}
	for _, pid := range pids {
		t.Cleanup(func(pid int) func() { return func() { _ = exec.Command("kill", "-9", strconv.Itoa(pid)).Run() } }(pid))
	}
	if len(pids) != 2 {
		t.Fatalf("started %d scans, want two", len(pids))
	}
}

// The limit has to survive a restart, because the engine does: it runs in its
// own session and outlives the bridge that started it. Counting this process's
// memory would report zero live scans the moment the bridge restarts, which is
// the opposite of the limit - so the count comes from the run root.
func TestBridgeConcurrencyLimitSurvivesARestart(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")

	first := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	first.initialize()
	text, isErr := first.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if isErr {
		t.Fatalf("the first scan was refused: %s", text)
	}
	var started struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })

	// The bridge dies; the engine, in its own session, does not.
	if err := first.cmd.Process.Kill(); err != nil {
		t.Fatalf("could not stop the first bridge: %v", err)
	}
	_ = first.cmd.Wait()
	if !processAlive(started.PID) {
		t.Fatal("the engine died with the bridge, so this test would prove nothing")
	}

	second := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	second.initialize()
	refused, isErr := second.callTool("scan_start", map[string]any{
		"scan_id": "scan-2", "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if !isErr {
		t.Fatalf("a restarted bridge started a second scan with the limit at 1: %s", refused)
	}
	if !strings.Contains(refused, "limit is 1") {
		t.Fatalf("refusal = %q, want the limit named", refused)
	}
	if _, err := os.Stat(filepath.Join(root, "scan-2")); err == nil {
		t.Fatal("a refused start left a run directory behind")
	}
}

// A zombie is not a live scan. A fresh bridge counts the run root, and a run
// directory whose engine was killed but never reaped is exactly what a container
// leaves behind (nothing reaps, so the process stays in state Z). A signal-0
// check calls that alive, which would keep the concurrency limit used for ever.
func TestBridgeDoesNotCountAZombieAsALiveScan(t *testing.T) {
	root := t.TempDir()
	binDir := fakeStrix(t)
	allow := writeAllowlist(t, "lab.example.test")

	// A child of this test process, killed and not waited for: a zombie.
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatalf("could not start the throwaway child: %v", err)
	}
	zombie := child.Process.Pid
	if err := child.Process.Kill(); err != nil {
		t.Fatalf("could not kill the throwaway child: %v", err)
	}
	t.Cleanup(func() { _ = child.Wait() })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if body, err := os.ReadFile("/proc/" + strconv.Itoa(zombie) + "/stat"); err == nil {
			fields := strings.Fields(string(body[strings.LastIndex(string(body), ")")+1:]))
			if len(fields) > 0 && fields[0] == "Z" {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if body, err := os.ReadFile("/proc/" + strconv.Itoa(zombie) + "/stat"); err != nil {
		t.Skipf("no /proc here: %v", err)
	} else if fields := strings.Fields(string(body[strings.LastIndex(string(body), ")")+1:])); len(fields) == 0 || fields[0] != "Z" {
		t.Skipf("the throwaway child is not a zombie here: %v", fields)
	}

	// A run directory that looks like a scan whose engine is that zombie.
	dir := runDir(t, root, "scan-0", map[string]any{"status": "running", "pid": zombie}, nil)
	writeJSON(t, filepath.Join(dir, "bridge-start.json"), map[string]any{"scan_id": "scan-0", "pid": zombie})

	c := startBridgeEnv(t, scanEnv(t, root, binDir, allow))
	c.initialize()
	text, isErr := c.callTool("scan_start", map[string]any{
		"scan_id": "scan-1", "targets": []string{"https://lab.example.test/app"}, "scope_assertion": "lab box",
	})
	if isErr {
		t.Fatalf("a zombie was counted as a live scan, so the limit refused a real start: %s", text)
	}
	var started struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil {
		t.Fatalf("payload is not JSON: %s", text)
	}
	if started.PID > 0 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", strconv.Itoa(started.PID)).Run() })
	}
}
