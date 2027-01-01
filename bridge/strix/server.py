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

import json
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
# pretending: T016 and T017 are named because the spec names them, and the rest
# point at the phase rather than inventing a number.
NOT_IMPLEMENTED_UNTIL = {
    "scan_start": "phase 4",
    "scan_status": "T016",
    "findings": "phase 5",
    "report": "phase 5",
    "cancel": "T017",
}

TOOL_NAMES = [t["name"] for t in TOOLS]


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
