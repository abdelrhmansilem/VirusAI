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
import stat
import sys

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
NOT_IMPLEMENTED_UNTIL = {
    "scan_start": "phase 4",
    "findings": "phase 5",
    "report": "phase 5",
}

TOOL_NAMES = [t["name"] for t in TOOLS]

# Where the bridge keeps run directories, one per scan. Set by the operator; the
# bridge never guesses a home directory, because a guessed root is a root that
# reads somebody else's scans.
RUN_ROOT_ENV = "STRIX_BRIDGE_RUN_ROOT"

# A scan id names a directory, so it is validated as one: letters, digits, dot,
# underscore and hyphen, starting with a letter or digit, at most 64 characters.
# "..", a slash, or a leading dot never pass, which is what keeps the read inside
# the run root.
SCAN_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")

# run.json and .state/agents.json are read whole, so a bound is part of reading
# them: a 2 GiB run.json would take the bridge down instead of answering.
MAX_STATUS_BYTES = 8 * 1024 * 1024

# The five states the spec names (021 spec: scan_status reports queued, running,
# completed, failed or cancelled).
KNOWN_STATES = ("queued", "running", "completed", "failed", "cancelled")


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
    pid = read_pid(run)
    process = None
    if pid is not None:
        alive = pid_alive(pid)
        owned = scan_id in OWNED_SCANS
        process = {"pid": pid, "alive": alive, "owned": owned}
        if state == "running" and not alive:
            notes.append("run.json says running but process %d is not alive: this scan is orphaned" % pid)
        if alive and not owned:
            notes.append("process %d is alive but this bridge did not start it: reported, never stopped" % pid)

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
    }
    return _tool_ok(payload)


def pid_alive(pid):
    """Whether a pid exists right now. PermissionError means it exists and is not
    ours to signal - still alive, which is what this answers."""
    if not isinstance(pid, int) or pid <= 0:
        return False
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    except OSError:
        return False
    return True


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
    if scan_id not in OWNED_SCANS:
        return _tool_error(
            "scan %r was not started by this bridge, so there is nothing of ours to stop "
            "(this bridge starts no scans yet: 021 T018 owns process ownership)" % (scan_id,)
        )
    # Unreachable until T018 registers an owned scan. Kept explicit rather than
    # absent so the refusal above is the only behaviour that can happen now.
    return _tool_error("stopping an owned scan is not implemented yet (021 T018)")


# Tools that do something, by name. A tool missing here answers "not implemented"
# rather than being silently absent from the dispatch.
TOOL_HANDLERS = {
    "scan_status": tool_scan_status,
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
    task = NOT_IMPLEMENTED_UNTIL[name]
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
