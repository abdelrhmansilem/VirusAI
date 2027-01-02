#!/usr/bin/env python3
"""strix-bridge: the MCP stdio server for the external Strix engine (021 T015).

It speaks JSON-RPC 2.0 over stdin/stdout, one object per line, which is what the
existing MCP registry in this repo spawns and talks to. The five tool names are
the contract from 021 FR-003: exactly these, no more.

What this file deliberately does NOT do yet:

  * it starts no process, opens no socket and reads no key;
  * every tool call answers "not implemented", naming the task that fills it in.

That is the honest state of T015: the surface exists and is enforced (five
names, their argument schemas, and an error for anything else), while the
behaviour behind each tool is T016-T019. A tool that silently answered as if it
had run something would be worse than one that refuses.

Standard library only: the bridge is spawned on machines that have python3 and
nothing else, and a dependency here would be a dependency in the scan path.
"""

import hashlib
import json
import os
import re
import signal
import stat
import subprocess
import sys
import time

# The bridge imports its scope rules from the file beside it, whatever the working
# directory is when it is spawned.
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import import_map  # noqa: E402  (path set above)
import scope  # noqa: E402  (path set above)

PROTOCOL_VERSION = "2024-11-05"
SERVER_NAME = "strix-bridge"
SERVER_VERSION = "0.1.0"

# The five tools of 021 FR-003, in the order an operator meets them. The order is
# part of the listing: a caller that reads the list sees the lifecycle.
TOOLS = [
    {
        "name": "scan_start",
        "description": (
            "Start one external Strix scan. Refused unless the capability is enabled, "
            "the policy allows it, and every target is on the lab allowlist."
        ),
        "inputSchema": {
            "type": "object",
            "properties": {
                "targets": {
                    "type": "array",
                    "items": {"type": "string"},
                    "minItems": 1,
                    "description": "Hosts or URLs to scan. Each one must be on the lab allowlist.",
                },
                "scope_assertion": {
                    "type": "string",
                    "minLength": 1,
                    "description": "What the operator authorized, in their words. Required: a scan without it is refused (021 FR-004).",
                },
                "mode": {
                    "type": "string",
                    "enum": ["quick", "standard", "deep"],
                    "default": "standard",
                },
                "budget": {"type": "integer", "minimum": 1},
                "timeout_seconds": {"type": "integer", "minimum": 1},
            },
            "required": ["targets", "scope_assertion"],
            "additionalProperties": False,
        },
    },
    {
        "name": "scan_status",
        "description": "Status of a scan: state, run id, elapsed time and artifact paths. Read-only (021 FR-008).",
        "inputSchema": {
            "type": "object",
            "properties": {"scan_id": {"type": "string", "minLength": 1}},
            "required": ["scan_id"],
            "additionalProperties": False,
        },
    },
    {
        "name": "findings",
        "description": "The findings a finished scan produced, as Strix reported them. Imported through the candidate path, never filed directly.",
        "inputSchema": {
            "type": "object",
            "properties": {"scan_id": {"type": "string", "minLength": 1}},
            "required": ["scan_id"],
            "additionalProperties": False,
        },
    },
    {
        "name": "report",
        "description": "The run report for a finished scan: the artifact paths and their hashes, as preserved for evidence.",
        "inputSchema": {
            "type": "object",
            "properties": {"scan_id": {"type": "string", "minLength": 1}},
            "required": ["scan_id"],
            "additionalProperties": False,
        },
    },
    {
        "name": "cancel",
        "description": "Stop a running scan and its descendants, and write the audit row (021 FR-009).",
        "inputSchema": {
            "type": "object",
            "properties": {
                "scan_id": {"type": "string", "minLength": 1},
                "reason": {"type": "string"},
            },
            "required": ["scan_id"],
            "additionalProperties": False,
        },
    },
]

# Which task implements each tool. A call answers with this rather than
# pretending: T017 is named because the spec names it, and the rest point at the
# phase rather than inventing a number.
# Every one of the five now has a handler. The map stays because the next tool
# added here has to answer honestly until its task lands, and a KeyError is not
# an answer.
NOT_IMPLEMENTED_UNTIL = {}

TOOL_NAMES = [t["name"] for t in TOOLS]

# The engine binary is a NAME, never a shell string: the bridge resolves it on
# PATH and passes it argv directly, so there is no shell to inject into.
BINARY_ENV = "STRIX_BINARY"
DEFAULT_BINARY = "strix"

# The policy the bridge enforces (021 FR-005). Required: the bridge has no
# defaults of its own, and an empty value is refused as unknown rather than
# guessed at.
POLICY_ENV = "STRIX_BRIDGE_POLICY"

# The allowlist file: one entry per line, `#` starts a comment.
ALLOWLIST_ENV = "STRIX_BRIDGE_ALLOWLIST"

# Where the audit rows live: under the run root, NOT inside a scan's directory.
# The engine runs as the same user with its working directory inside its own run
# directory, so a file there is a file it can delete - and a cancellation record
# the cancelled process can remove is not a record.
AUDIT_DIR_NAME = ".audit"

# How long a start waits to see whether the engine is still there, so a binary
# that exits immediately is reported as exited rather than as a running scan.
START_SETTLE_SECONDS = 0.5

# How long a cancel waits after SIGTERM before it sends SIGKILL.
CANCEL_GRACE_SECONDS = 5.0

# Where the bridge keeps run directories, one per scan. Set by the operator; the
# bridge never guesses a home directory, because a guessed root is a root that
# reads somebody else's scans.
RUN_ROOT_ENV = "STRIX_BRIDGE_RUN_ROOT"
# How many scans may run at once (021 FR-007). One by default: a second engine on
# the same lab at the same time is a different experiment, not a bigger one.
MAX_CONCURRENT_ENV = "STRIX_BRIDGE_MAX_CONCURRENT"
DEFAULT_MAX_CONCURRENT = 1
# How long a run directory with no pid yet is treated as a start in flight.
START_IN_FLIGHT_SECONDS = 120

# A scan id names a directory, so it is validated as one: letters, digits, dot,
# underscore and hyphen, starting with a letter or digit, at most 64 characters.
# "..", a slash, or a leading dot never pass, which is what keeps the read inside
# the run root.
SCAN_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")

# run.json and .state/agents.json are read whole, so a bound is part of reading
# them: a 2 GiB run.json would take the bridge down instead of answering.
MAX_STATUS_BYTES = 8 * 1024 * 1024

# What the engine's exit code means (021 T019, from the upstream CLI contract):
# 0 clean, 1 error, 2 findings. Anything else is reported as unknown rather than
# folded into one of the three.
EXIT_MEANINGS = {0: "clean", 1: "error", 2: "findings"}

# How much of the engine's stderr an error answer carries.
STDERR_TAIL_LINES = 20

# The five states the spec names (021 spec: scan_status reports queued, running,
# completed, failed or cancelled).
KNOWN_STATES = ("queued", "running", "completed", "failed", "cancelled")


def outcome_for(exit_code):
    """The meaning of an exit code, or None when there is no code to read."""
    if exit_code is None:
        return None
    return EXIT_MEANINGS.get(exit_code, "unknown(%d)" % (exit_code,))


def stderr_tail(directory):
    """The last lines the engine wrote to stderr, read-only and bounded.

    Only for an error answer: a clean run's stderr is not something an operator
    needs in a status payload, and a bounded read keeps a chatty engine from
    turning a status call into a copy of its log.
    """
    handle, err = open_contained(directory, "strix.err.log")
    if err or handle is None:
        return []
    try:
        with handle:
            raw = handle.read(MAX_STATUS_BYTES)
    except OSError:
        return []
    lines = raw.decode("utf-8", "replace").splitlines()
    return lines[-STDERR_TAIL_LINES:]


def _tool_error(message):
    """A tool-level refusal: the call was understood and is not going to happen."""
    return {"content": [{"type": "text", "text": message}], "isError": True}


def _tool_ok(payload):
    return {"content": [{"type": "text", "text": json.dumps(payload, sort_keys=True)}], "isError": False}


def run_root():
    """The configured run root, resolved, or an error string."""
    root = os.environ.get(RUN_ROOT_ENV, "").strip()
    if not root:
        return None, "%s is not set: the bridge has no run root to read scans from" % RUN_ROOT_ENV
    if not os.path.isdir(root):
        return None, "%s does not exist: %s" % (RUN_ROOT_ENV, root)
    return os.path.realpath(root), None


def scan_dir(scan_id):
    """The run directory for one scan, or an error string.

    Two checks, because either alone is passable: the id must look like a name,
    and the directory it resolves to must still be inside the run root after
    symlinks are followed.
    """
    if not isinstance(scan_id, str) or not SCAN_ID_RE.match(scan_id):
        return None, "invalid scan id %r: it must be letters, digits, dot, underscore or hyphen, starting with a letter or digit" % (scan_id,)
    root, err = run_root()
    if err:
        return None, err
    candidate = os.path.join(root, scan_id)
    if not os.path.isdir(candidate):
        return None, "no such scan %r under the run root" % (scan_id,)
    real = os.path.realpath(candidate)
    if real != os.path.join(root, scan_id) and not real.startswith(root + os.sep):
        return None, "scan %r resolves outside the run root" % (scan_id,)
    return real, None


def open_contained(base_dir, relative_path):
    """Open one file inside base_dir without following any symlink out of it.

    The directory check alone is not enough, and this is the reason: a run
    directory can be real while `run.json` inside it is a symlink to a file
    anywhere on the machine. So the parent directory is resolved and required to
    stay inside base_dir, and the file itself is opened with O_NOFOLLOW, which
    refuses a symlink at the last component instead of following it.

    Returns (file object, None) or (None, error). A missing file is
    (None, None): the caller decides what an absent file means.
    """
    target = os.path.join(base_dir, relative_path)
    parent = os.path.realpath(os.path.dirname(target))
    if parent != base_dir and not parent.startswith(base_dir + os.sep):
        return None, "%s resolves outside the scan directory" % relative_path
    try:
        # O_NONBLOCK matters as much as O_NOFOLLOW here: opening a FIFO read-only
        # blocks until a writer appears, so without it a FIFO named run.json would
        # hang the bridge before it ever reached the regular-file check.
        fd = os.open(target, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0))
    except FileNotFoundError:
        return None, None
    except OSError as exc:
        # ELOOP is what O_NOFOLLOW gives for a symlink; any other refusal is
        # reported the same way rather than retried another route.
        return None, "%s cannot be opened inside the scan directory: %s" % (relative_path, exc)
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            os.close(fd)
            return None, "%s is not a regular file" % relative_path
        if st.st_size > MAX_STATUS_BYTES:
            os.close(fd)
            return None, "%s is %d bytes, over the %d-byte limit for a status read" % (
                relative_path, st.st_size, MAX_STATUS_BYTES)
        handle = os.fdopen(fd, "rb")
    except OSError as exc:
        try:
            os.close(fd)
        except OSError:
            pass
        return None, "%s cannot be read: %s" % (relative_path, exc)
    return handle, None


def read_json_file(base_dir, relative_path):
    """One JSON file from inside the scan directory, with its size and sha256.

    Returns (value, info, error). Never written to.
    """
    handle, err = open_contained(base_dir, relative_path)
    if err:
        return None, None, err
    if handle is None:
        return None, None, None
    with handle:
        digest = hashlib.sha256()
        chunks = []
        total = 0
        while True:
            chunk = handle.read(65536)
            if not chunk:
                break
            total += len(chunk)
            if total > MAX_STATUS_BYTES:
                # The size was checked before reading; this covers a file that
                # grew between the two.
                return None, None, "%s grew past the %d-byte limit while being read" % (
                    relative_path, MAX_STATUS_BYTES)
            digest.update(chunk)
            chunks.append(chunk)
    raw = b"".join(chunks)
    info = {"bytes": len(raw), "sha256": digest.hexdigest()}
    try:
        value = json.loads(raw.decode("utf-8"))
    except (ValueError, UnicodeDecodeError) as exc:
        return None, info, "%s is not valid JSON: %s" % (relative_path, exc)
    return value, info, None


def tool_scan_start(arguments):
    """scan_start: check the scope, then start the engine in its own process group."""
    scan_id = arguments.get("scan_id")
    if not isinstance(scan_id, str) or not SCAN_ID_RE.match(scan_id):
        return _tool_error("invalid scan id %r: it must be letters, digits, dot, underscore or hyphen, starting with a letter or digit" % (scan_id,))
    targets = arguments.get("targets")
    if not isinstance(targets, list):
        return _tool_error("targets must be a list of hosts or URLs")
    payload, err = spawn_scan(scan_id, targets, arguments.get("scope_assertion"))
    if err:
        return _tool_error(err)
    return _tool_ok(payload)


def tool_scan_status(arguments):
    """scan_status: read the run directory, change nothing (021 FR-008)."""
    scan_id = arguments.get("scan_id")
    directory, err = scan_dir(scan_id)
    if err:
        return _tool_error(err)

    run, run_info, err = read_json_file(directory, "run.json")
    if err:
        return _tool_error(err)
    agents, agents_info, err = read_json_file(directory, os.path.join(".state", "agents.json"))
    if err:
        return _tool_error(err)

    notes = []
    state = None
    if run is None:
        # Nothing has been written yet: the only honest reading is that the scan
        # has not started, which is what queued means here.
        state = "queued"
        notes.append("run.json is not present yet, so the scan has not started")
    elif isinstance(run, dict):
        for key in ("status", "state"):
            value = run.get(key)
            if isinstance(value, str) and value:
                state = value
                break
        if state is None:
            notes.append("run.json has no status or state field")
        elif state not in KNOWN_STATES:
            notes.append("run.json reports an unknown state %r" % (state,))
    else:
        notes.append("run.json is not an object, so no state could be read")

    # Ownership and liveness (021 T018): a run.json that says "running" with a
    # pid that is gone is an orphan, and a live pid this bridge did not start is
    # reported and never touched. Neither is acted on here: this is a status read.
    owned_record = OWNED_SCANS.get(scan_id)
    pid = read_pid(run)
    if pid is None:
        # The bridge's own start record carries the pid it started. Strix writes
        # run.json; this file is ours, and a scan the bridge started is exactly
        # the one whose process it can answer for.
        start_record, _, start_err = read_json_file(directory, "bridge-start.json")
        if start_err:
            notes.append(start_err)
        pid = read_pid(start_record)
    process = None
    if pid is not None:
        owned = owned_record is not None
        if owned_record is not None and owned_record.get("process") is not None:
            alive = owned_record["process"].poll() is None
        else:
            alive = pid_alive(pid)
        process = {"pid": pid, "alive": alive, "owned": owned}
        if state == "running" and not alive:
            notes.append("run.json says running but process %d is not alive: this scan is orphaned" % pid)
        if alive and not owned:
            notes.append("process %d is alive but this bridge did not start it: reported, never stopped" % pid)

    exit_code = None
    if owned_record is not None and owned_record.get("process") is not None:
        exit_code = owned_record["process"].poll()
    outcome = outcome_for(exit_code)

    files = []
    if run_info:
        files.append(dict(name="run.json", **run_info))
    if agents_info:
        files.append(dict(name=".state/agents.json", **agents_info))

    payload = {
        "scan_id": scan_id,
        "state": state,
        "run": run,
        "agents": agents,
        "process": process,
        "files": files,
        "notes": notes,
        "exit_code": exit_code,
        "outcome": outcome,
    }
    if outcome == "error":
        # Only an error carries the tail: a clean run's stderr is not something an
        # operator needs, and a findings run is about the findings.
        payload["stderr_tail"] = stderr_tail(directory)
    return _tool_ok(payload)


# The kernel states that mean "this pid is not a running process": a zombie has
# exited and is waiting to be reaped, and X/x is gone. A container whose PID 1
# does not reap leaves every finished engine as a zombie, so a signal-0 check
# alone would call a dead scan alive for ever.
DEAD_STATES = ("Z", "X", "x")


def proc_start_ticks(pid):
    """Field 22 of /proc/<pid>/stat: when the process started, in clock ticks.

    Compared against the value recorded at spawn, this is what tells our engine
    apart from an unrelated process that later got the same pid. No clock
    conversion is involved: the two numbers come from the same counter.
    """
    try:
        with open("/proc/%d/stat" % pid, "r", encoding="utf-8") as handle:
            fields = handle.read().rsplit(")", 1)[-1].split()
    except (OSError, IndexError):
        return None
    try:
        return int(fields[19])  # field 22 overall: 20 fields follow the command name
    except (IndexError, ValueError):
        return None


def proc_state(pid):
    """The kernel's state letter for a pid, or None when it cannot be read."""
    try:
        with open("/proc/%d/stat" % pid, "r", encoding="utf-8") as handle:
            # The command name is in parentheses and may contain spaces, so the
            # state is the first field after the last closing paren.
            return handle.read().rsplit(")", 1)[-1].split()[0]
    except (OSError, IndexError):
        return None


def pid_alive(pid):
    """Whether a pid is a running process right now.

    PermissionError means it exists and is not ours to signal - still alive. A
    zombie is not: it has exited and is only waiting to be reaped, and a killed
    engine's descendants are usually zombies because their parent is gone. Reading
    "alive" for one would make a stopped scan look like it is still running.
    """
    if not isinstance(pid, int) or pid <= 0:
        return False
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return proc_state(pid) not in DEAD_STATES
    except OSError:
        return False
    return proc_state(pid) not in DEAD_STATES


def read_pid(run):
    """The pid a run.json claims, or None. Never trusted, only reported.

    A pid of zero or below is not a pid: it is ignored rather than reported,
    because reporting it would let an impossible number make the tool claim a
    scan is orphaned.
    """
    if not isinstance(run, dict):
        return None
    pid = run.get("pid")
    if isinstance(pid, bool) or not isinstance(pid, int) or pid <= 0:
        return None
    return pid


def read_allowlist_file():
    """The operator's allowlist file, parsed. Returns (allowlist, error)."""
    path = os.environ.get(ALLOWLIST_ENV, "").strip()
    if not path:
        return None, "%s is not set: the bridge has no allowlist to check a target against" % ALLOWLIST_ENV
    try:
        with open(path, "r", encoding="utf-8") as handle:
            raw = handle.read()
    except OSError as exc:
        return None, "cannot read %s: %s" % (path, exc)
    entries = []
    for line in raw.split("\n"):
        entry = line.split("#", 1)[0].strip()
        if entry:
            entries.append(entry)
    try:
        return scope.Allowlist.parse(entries), None
    except scope.ScopeRefusal as exc:
        return None, exc.reason


def policy():
    return os.environ.get(POLICY_ENV, "").strip()


def max_concurrent():
    """The configured scan limit, or the default when unset or unreadable.

    A value that is not a positive integer falls back to the default rather than
    meaning "unlimited": a typo must not remove the limit.
    """
    raw = os.environ.get(MAX_CONCURRENT_ENV, "").strip()
    if not raw:
        return DEFAULT_MAX_CONCURRENT
    try:
        value = int(raw)
    except ValueError:
        return DEFAULT_MAX_CONCURRENT
    return value if value > 0 else DEFAULT_MAX_CONCURRENT


def start_ticks_of(directory):
    """The start ticks recorded for a run directory, or None when it has none."""
    for record_name in ("bridge-start.json", "run.json"):
        record, _, err = read_json_file(directory, record_name)
        if err or not isinstance(record, dict):
            continue
        value = record.get("start_ticks")
        if isinstance(value, int) and value > 0:
            return value
    return None


def live_run_dirs(root):
    """The run directories whose engine is alive, or whose start is still in flight.

    Counted from the run root, never from this process's memory. The bridge is
    spawned per MCP connection and the engine runs in its own session, so it
    outlives the bridge: after a restart the memory is empty while the engines
    are not, and a memory count would let a second engine onto the same lab with
    the limit at one. Another bridge on the same run root is counted the same way
    - this reads the directories, it never touches the processes (021 T018's rule
    for foreign scans still stands).

    A directory with no start record and no run.json is counted too, while it is
    young: it is a start that has not finished writing yet, and treating it as
    free is exactly how two starts slip through the same window.
    """
    live = []
    try:
        names = sorted(os.listdir(root))
    except OSError:
        return live
    for name in names:
        if name.startswith("."):
            continue  # .audit and other bookkeeping
        path = os.path.join(root, name)
        if not os.path.isdir(path):
            continue
        pid = None
        for record_name in ("bridge-start.json", "run.json"):
            record, _, err = read_json_file(path, record_name)
            if err:
                # Unreadable is not free: count it and let the operator look.
                pid = -1
                break
            if isinstance(record, dict):
                pid = read_pid(record)
                if pid:
                    break
        if pid == -1:
            live.append(name)
            continue
        if pid and pid_alive(pid):
            # A pid that was reused by an unrelated process is not our engine:
            # the start ticks recorded at spawn are the same counter /proc
            # reports now, so the comparison needs no clock conversion. A record
            # written before this field existed has nothing to compare, and is
            # counted on the pid alone.
            recorded = start_ticks_of(path)
            if recorded is None or recorded == proc_start_ticks(pid):
                live.append(name)
            continue
        if not pid:
            try:
                age = time.time() - os.stat(path).st_mtime
            except OSError:
                age = 0
            if age < START_IN_FLIGHT_SECONDS:
                live.append(name)
    return live


def spawn_scan(scan_id, targets, scope_assertion):
    """Start one engine run in its own process group, or refuse. Returns (payload, error).

    Order matters and is the whole point of 021 FR-006: the scope check runs
    before anything is created or started, so a refused scan leaves no directory
    and no process behind.
    """
    root, err = run_root()
    if err:
        return None, err
    allowlist, err = read_allowlist_file()
    if err:
        return None, err
    try:
        scope.check(targets, scope_assertion, policy(), allowlist)
    except scope.ScopeRefusal as exc:
        return None, exc.reason

    directory = os.path.join(root, scan_id)
    if os.path.exists(directory):
        return None, "scan %r already has a run directory" % (scan_id,)
    binary = os.environ.get(BINARY_ENV, "").strip() or DEFAULT_BINARY

    try:
        os.mkdir(directory, 0o700)
    except OSError as exc:
        return None, "cannot create the run directory for %r: %s" % (scan_id, exc)

    # 021 FR-007: the limit is checked after the scope check (FR-006: nothing is
    # created before it) and after this scan's own directory exists, so the count
    # includes it and two starts racing cannot both read a free slot. A refusal
    # removes the directory again, so it still leaves nothing behind.
    limit = max_concurrent()
    live = live_run_dirs(root)
    if len(live) > limit:
        try:
            os.rmdir(directory)
        except OSError:
            pass
        # This scan's own directory is in the count - it was created above so the
        # count could not miss it - so the number to report is the others.
        others = len(live) - 1
        return None, ("%d scan(s) are already live and the limit is %d (%s); cancel one or raise the limit"
                      % (others, limit, MAX_CONCURRENT_ENV))

    argv = [binary, "-n"] + list(targets)
    out_path = os.path.join(directory, "strix.log")
    err_path = os.path.join(directory, "strix.err.log")
    try:
        with open(out_path, "wb") as out, open(err_path, "wb") as err:
            process = subprocess.Popen(
                argv,
                cwd=directory,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=err,
                # Its own session and process group: this is what lets cancel stop
                # the engine AND everything it started, and nothing outside it.
                start_new_session=True,
                close_fds=True,
            )
    except OSError as exc:
        # Nothing started, so nothing is left to own: remove the directory this
        # call created and report.
        try:
            os.rmdir(directory)
        except OSError:
            pass
        return None, "cannot start %s: %s" % (binary, exc)

    # A binary that exits at once (a wrapper, a bad path that still execs) must
    # not be reported as a running scan. Give it a moment, then say what it is.
    state = "running"
    exit_code = None
    deadline = time.time() + START_SETTLE_SECONDS
    while time.time() < deadline:
        code = process.poll()
        if code is not None:
            state = "exited"
            exit_code = code
            break
        time.sleep(0.02)

    started_at = time.time()
    try:
        pgid = os.getpgid(process.pid)
    except ProcessLookupError:
        # It exited between the spawn and here. start_new_session made it its own
        # group leader, so its pid is the group it would have led.
        pgid = process.pid
    record = {
        "scan_id": scan_id,
        "pid": process.pid,
        "start_ticks": proc_start_ticks(process.pid),
        "pgid": pgid,
        "started_at": started_at,
        "argv": argv,
        "scope_assertion": scope_assertion,
        "policy": policy(),
        # The Popen handle, so the bridge can reap its own child: a killed child
        # that nobody waits for stays a zombie, and a zombie answers "alive" to a
        # signal-0 check. In memory only, never in the record file.
        "process": process,
    }
    # Registered even when it has already exited: the bridge still knows what it
    # ran and how it ended, which is what scan_status reports. Ownership here is
    # "we started this", not "it is alive".
    OWNED_SCANS[scan_id] = record
    # The bridge's own record, beside Strix's files and never in run.json, which
    # belongs to Strix. A restart reads it to know a scan exists at all.
    record_written = True
    try:
        with open(os.path.join(directory, "bridge-start.json"), "w", encoding="utf-8") as handle:
            json.dump({k: v for k, v in record.items() if k != "process"}, handle, sort_keys=True)
    except OSError as exc:
        # A running engine is not made uncancellable by a failed bookkeeping
        # write: ownership is in memory, and it is what the stop uses.
        record_written = False
        record_error = str(exc)
    payload = {"scan_id": scan_id, "pid": record["pid"], "pgid": record["pgid"], "run_dir": directory, "state": state,
               "start_record_written": record_written}
    if not record_written:
        payload["start_record_error"] = record_error
    if exit_code is not None:
        payload["exit_code"] = exit_code
        payload["outcome"] = outcome_for(exit_code)
    return payload, None


def _wait_or_kill(process, pgid, sig):
    """Signal the group, then wait for our own child to be reaped. True if it exited."""
    try:
        os.killpg(pgid, sig)
    except ProcessLookupError:
        pass
    except OSError:
        return False
    if process is None:
        # No handle (a record written by an older run): fall back to the pid, and
        # accept that a zombie would read as alive.
        deadline = time.time() + CANCEL_GRACE_SECONDS
        while time.time() < deadline and pid_alive(pgid):
            time.sleep(0.05)
        return not pid_alive(pgid)
    try:
        process.wait(timeout=CANCEL_GRACE_SECONDS)
        return True
    except subprocess.TimeoutExpired:
        return False


def write_audit(root, scan_id, audit):
    """Append the row under the run root. Returns None or the reason it failed."""
    directory = os.path.join(root, AUDIT_DIR_NAME)
    try:
        os.makedirs(directory, mode=0o700, exist_ok=True)
        with open(os.path.join(directory, scan_id + ".jsonl"), "a", encoding="utf-8") as handle:
            handle.write(json.dumps(audit, sort_keys=True) + "\n")
    except OSError as exc:
        return str(exc)
    return None


def stop_scan(scan_id):
    """Stop an owned scan's process group, then record it. Returns (payload, error).

    The stop comes first and does not depend on the filesystem: ownership is what
    the bridge holds in memory, and the engine runs as the same user with its
    working directory inside its own run directory, so a directory it can delete
    must not be able to block its own cancellation.
    """
    record = OWNED_SCANS.get(scan_id)
    if record is None:
        return None, ("scan %r was not started by this bridge, so there is nothing of ours to stop "
                      "(ownership is per process: a scan started before a restart is reported, never stopped)"
                      % (scan_id,))
    if record.get("process") is not None and record["process"].poll() is not None:
        return None, "scan %r already exited with code %d: there is nothing left to stop" % (
            scan_id, record["process"].returncode)

    pgid = record.get("pgid") or record["pid"]
    signalled = "SIGTERM"
    # One place sends the signals: the duplicate group kill that used to sit here
    # made a mutation test pass that should have failed, because the group was
    # already signalled before the helper under test ran.
    process = record.get("process")
    stopped = _wait_or_kill(process, pgid, signal.SIGTERM)
    if not stopped:
        signalled = "SIGKILL"
        stopped = _wait_or_kill(process, pgid, signal.SIGKILL)

    # Ownership is released whatever happened next: a scan the bridge has stopped
    # is not "ours to stop" any more, and a failed audit write must not leave a
    # dead scan owned.
    OWNED_SCANS.pop(scan_id, None)

    audit = {
        "at": time.time(),
        "scan_id": scan_id,
        "action": "cancel",
        "pid": record["pid"],
        "pgid": pgid,
        "signal": signalled,
        "stopped": stopped,
    }
    # The row is written even when the process would not die: a cancellation that
    # failed is exactly what an operator has to see. A failed write is reported in
    # the payload rather than raised, because the stop itself already happened.
    root, root_err = run_root()
    if root_err:
        audit["audit_written"] = False
        audit["audit_error"] = root_err
    elif (write_err := write_audit(root, scan_id, audit)) is not None:
        audit["audit_written"] = False
        audit["audit_error"] = "the audit row could not be written: %s" % (write_err,)
    else:
        audit["audit_written"] = True
    return audit, None


# Scans this process started, by id. This is the only thing cancel may act on,
# and it is empty until scan_start exists - which is exactly why cancel refuses
# everything today. The rule it encodes: a cancel never stops a process it
# cannot prove it started. A pid read out of run.json is not proof: the number
# can be reused, and a bridge that killed it would be killing somebody else's
# process.
OWNED_SCANS = {}


def tool_cancel(arguments):
    """cancel: only a scan this bridge started can be stopped (021 FR-009).

    The stop itself lands with T018, where ownership is created: to stop a
    process and its descendants you must have started it in its own process
    group, and this bridge does not start processes yet. What is here is the
    gate in front of that stop, so the first version of the stop cannot be
    written against an unowned pid.
    """
    scan_id = arguments.get("scan_id")
    if not isinstance(scan_id, str) or not SCAN_ID_RE.match(scan_id):
        return _tool_error("invalid scan id %r: it must be letters, digits, dot, underscore or hyphen, starting with a letter or digit" % (scan_id,))
    audit, err = stop_scan(scan_id)
    if err:
        return _tool_error(err)
    return _tool_ok(audit)


def tool_findings(arguments):
    """findings: the mapped records of a finished scan (021 T021-T026).

    Mapping only. Nothing is written and no finding is created here: the records
    go back to VirusAI, whose importer recomputes CVSS and creates the candidate
    (021 FR-010, FR-011). A scan with no report yet is refused rather than
    answered with an empty list, because "no findings" and "nothing to read yet"
    are different answers.
    """
    scan_id = arguments.get("scan_id")
    directory, err = scan_dir(scan_id)
    if err:
        return _tool_error(err)

    reports = {}
    for name in ("vulnerabilities.json", "findings.sarif"):
        value, info, err = read_json_file(directory, name)
        if err:
            return _tool_error(err)
        reports[name] = value
    if reports["vulnerabilities.json"] is None and reports["findings.sarif"] is None:
        return _tool_error(
            "scan %r has no report yet: neither vulnerabilities.json nor findings.sarif "
            "is in the run directory" % (scan_id,))

    mapped = import_map.records_for_scan(reports["vulnerabilities.json"], reports["findings.sarif"])
    payload = {
        "scan_id": scan_id,
        "records": mapped["records"],
        "counts": mapped["counts"],
    }
    return _tool_ok(payload)


def tool_report(arguments):
    """report: the run's report files with sha256 and size (021 FR-013).

    Hashes only, from the fixed artifact list. The run directory is evidence, so
    this reads it and never writes: an importer that changed a report after
    hashing it would break the hash it just recorded.
    """
    scan_id = arguments.get("scan_id")
    directory, err = scan_dir(scan_id)
    if err:
        return _tool_error(err)

    artifacts, errors = import_map.artifact_hashes(directory, open_contained)
    if errors:
        return _tool_error("; ".join(errors))
    if not artifacts:
        return _tool_error(
            "scan %r has no report files yet: none of %s is in the run directory"
            % (scan_id, ", ".join(import_map.ARTIFACT_NAMES)))
    return _tool_ok({"scan_id": scan_id, "artifacts": artifacts})


# Tools that do something, by name. A tool missing here answers "not implemented"
# rather than being silently absent from the dispatch.
TOOL_HANDLERS = {
    "scan_start": tool_scan_start,
    "scan_status": tool_scan_status,
    "findings": tool_findings,
    "report": tool_report,
    "cancel": tool_cancel,
}


def _result(msg_id, result):
    return {"jsonrpc": "2.0", "id": msg_id, "result": result}


def _error(msg_id, code, message):
    return {"jsonrpc": "2.0", "id": msg_id, "error": {"code": code, "message": message}}


def _text(body, is_error):
    """An MCP tool result: text content plus the isError flag the client reads."""
    return {"content": [{"type": "text", "text": body}], "isError": is_error}


def handle_initialize(msg_id, params):
    # Echo the client's version when it sent one we know; a client that asks for a
    # newer protocol gets ours, which is what the spec says to do.
    version = PROTOCOL_VERSION
    asked = params.get("protocolVersion")
    if asked == PROTOCOL_VERSION:
        version = asked
    return _result(msg_id, {
        "protocolVersion": version,
        "capabilities": {"tools": {}},
        "serverInfo": {"name": SERVER_NAME, "version": SERVER_VERSION},
    })


def handle_tools_list(msg_id, params):
    return _result(msg_id, {"tools": TOOLS})


def handle_tools_call(msg_id, params):
    name = params.get("name")
    if name not in TOOL_NAMES:
        # A name outside the five is a caller defect, not a tool to invent.
        return _error(msg_id, -32602, "unknown tool %r: this bridge exposes exactly %s"
                      % (name, ", ".join(TOOL_NAMES)))
    arguments = params.get("arguments") or {}
    if not isinstance(arguments, dict):
        return _error(msg_id, -32602, "arguments must be an object")
    handler = TOOL_HANDLERS.get(name)
    if handler is not None:
        return _result(msg_id, handler(arguments))
    task = NOT_IMPLEMENTED_UNTIL.get(name)
    if task is None:
        # Listed but unrouted: a defect in this file, not in the caller.
        return _error(msg_id, -32603, "tool %r is listed with no handler and no phase" % (name,))
    return _result(msg_id, _text(
        "%s is not implemented yet (021 %s). This bridge starts nothing until it is." % (name, task),
        True,
    ))


METHODS = {
    "initialize": handle_initialize,
    "tools/list": handle_tools_list,
    "tools/call": handle_tools_call,
}


def handle(message):
    """One request in, one response out (or None for a notification)."""
    if not isinstance(message, dict):
        return _error(None, -32600, "request must be an object")
    msg_id = message.get("id")
    method = message.get("method")
    if method is None:
        # A response from the client, or garbage: nothing to answer.
        return None
    if msg_id is None:
        # A notification (notifications/initialized): no reply, by protocol.
        return None
    handler = METHODS.get(method)
    if handler is None:
        return _error(msg_id, -32601, "method not found: %s" % method)
    params = message.get("params") or {}
    if not isinstance(params, dict):
        return _error(msg_id, -32602, "params must be an object")
    return handler(msg_id, params)


def serve(stdin, stdout):
    """The read loop. One line in, at most one line out, flushed every time."""
    for line in stdin:
        line = line.strip()
        if not line:
            continue
        try:
            message = json.loads(line)
        except ValueError as exc:
            response = _error(None, -32700, "parse error: %s" % exc)
        else:
            response = handle(message)
        if response is not None:
            stdout.write(json.dumps(response, separators=(",", ":")) + "\n")
            stdout.flush()


def main():
    serve(sys.stdin, sys.stdout)
    return 0


if __name__ == "__main__":
    sys.exit(main())
