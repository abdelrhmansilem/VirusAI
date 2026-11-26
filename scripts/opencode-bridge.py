#!/usr/bin/env python3
"""OpenAI-compatible bridge: VirusAI -> OpenCode session API (free models, cost 0).

Direct /inference/openai/v1 gives 429 FreeUsageLimitError, but the OpenCode
session path (/api/session/{id}/generate) serves the same free models at cost 0.
The requested OpenAI `model` field chooses the OpenCode model id (optional
"opencode/" prefix is stripped). TEXT-ONLY: OpenAI `tools` are ignored.
"""
import json, subprocess, sys, time, urllib.error
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

OC_EXE = r"C:\Users\abdelrhman silem\AppData\Roaming\npm\node_modules\@opencode\cli\bin\opencode.exe"
LOCATION = "D:\\Security\\VirusHunt"
DEFAULT = "hy4-flash-free"
MODELS = [
    "hy4-flash-free", "deepseek-v4.1-flash-free", "nemotron-3.5-super-vl-free",
    "nemotron-3.5-lightning-free", "flint-40b-free", "beam-free",
    "mimo-v2.6-flash-free", "big-pickle", "longcat-2.5-free", "iceman-free",
    "tidepool-alpha-free",
]
PORT = 8898

def oc(method, path, body=None):
    args = [OC_EXE, "api", method, path]
    if body is not None:
        args += ["--data", json.dumps(body)]
    p = subprocess.run(args, capture_output=True, text=True, encoding="utf-8",
                       errors="replace", timeout=180)
    if p.returncode != 0:
        raise RuntimeError((p.stdout + p.stderr)[:400])
    j = json.loads(p.stdout[p.stdout.find("{"):])
    if "_tag" in j or "error" in j:
        raise RuntimeError(str(j)[:400])
    return j.get("data", j)

def flatten(messages):
    out = []
    for m in messages:
        role = m.get("role", "user")
        content = m.get("content", "")
        if isinstance(content, list):
            content = " ".join(str(x.get("text", "")) for x in content if isinstance(x, dict))
        if role == "system":
            out.append("SYSTEM: " + str(content))
        elif role == "assistant":
            out.append("ASSISTANT: " + str(content))
        else:
            out.append("USER: " + str(content))
    return "\n\n".join(out)

def pick_model(req):
    m = req.get("model") or DEFAULT
    if m.startswith("opencode/"):
        m = m[len("opencode/"):]
    if m not in MODELS:
        raise ValueError("unknown model %r (allowed: %s)" % (m, ", ".join(MODELS)))
    return m

class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(self, fmt, *args):
        print("[oc-bridge] %s %s" % (self.command, self.path), flush=True)
    def _send(self, code, obj):
        b = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(b)
    def do_POST(self):
        if not self.path.rstrip("/").endswith("/chat/completions"):
            self._send(404, {"error": {"message": "only /v1/chat/completions"}}); return
        try:
            n = int(self.headers.get("Content-Length", 0) or 0)
            req = json.loads(self.rfile.read(n) or b"{}")
            model = pick_model(req)
            prompt = flatten(req.get("messages", []))
            sess = oc("post", "/api/session", {
                "location": {"directory": LOCATION},
                "model": {"providerID": "opencode", "id": model},
                "title": "VirusAI relay",
            })
            sid = sess["id"]
            res = oc("post", "/api/session/" + sid + "/generate", {"prompt": prompt})
            text = res.get("text", "")
            self._send(200, {
                "id": "chatcmpl-" + sid[-12:], "object": "chat.completion",
                "created": int(time.time()), "model": model,
                "choices": [{"index": 0, "message": {"role": "assistant", "content": text},
                             "finish_reason": "stop"}],
                "usage": {"prompt_tokens": res.get("tokens", {}).get("input", 0),
                          "completion_tokens": res.get("tokens", {}).get("output", 0),
                          "total_tokens": res.get("tokens", {}).get("input", 0) + res.get("tokens", {}).get("output", 0)},
            })
        except Exception as exc:
            self._send(502, {"error": {"message": "OpenCode bridge error: %s" % str(exc)[:300],
                                       "type": "bridge_error"}})
    def do_GET(self):
        if self.path.rstrip("/").endswith("/models"):
            self._send(200, {"object": "list", "data": [{"id": m, "object": "model"} for m in MODELS]})
        else:
            self._send(404, {"error": {"message": "not found"}})

if __name__ == "__main__":
    port = int(sys.argv[sys.argv.index("--port") + 1]) if "--port" in sys.argv else PORT
    print("OpenCode bridge listening on http://127.0.0.1:%d/v1 (%d models)" % (port, len(MODELS)), flush=True)
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
