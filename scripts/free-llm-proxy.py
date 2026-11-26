#!/usr/bin/env python3
"""Local OpenAI-compatible forwarding proxy for keyless free LLM gateways.

VirusAI's OpenAI provider always sends `Authorization: Bearer <key>`. Free
gateways such as Kilo Code and OVH Kepler reject ANY Authorization header, so
this proxy accepts the request from VirusAI, drops that header, and forwards the
rest verbatim to the upstream. Streaming (SSE) is passed through chunk by chunk.

Endpoints (upstream base already includes /v1):
  /kilo/v1/...  -> https://api.kilo.ai/api/gateway/v1/...
  /ovh/v1/...   -> https://oai.endpoints.kepler.ai.cloud.ovh.net/v1/...
"""
import sys
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT = 8899
UPSTREAMS = {
    "/kilo": "https://api.kilo.ai/api/gateway/v1",
    "/ovh": "https://oai.endpoints.kepler.ai.cloud.ovh.net/v1",
}
HOP_BY_HOP = {
    "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
    "te", "trailer", "transfer-encoding", "upgrade", "host",
    "content-length", "authorization", "accept-encoding",
}


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):
        print("[proxy] %s %s" % (self.command, self.path), flush=True)

    def _handle(self):
        path, _, query = self.path.partition("?")
        prefix = next((p for p in UPSTREAMS if path == p or path.startswith(p + "/")), None)
        if prefix is None:
            body = b"unknown upstream; use /kilo/v1 or /ovh/v1"
            self.send_response(404)
            self.send_header("Content-Type", "text/plain")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return

        suffix = path[len(prefix):]
        if suffix.startswith("/v1"):
            suffix = suffix[3:]
        url = UPSTREAMS[prefix] + suffix + ("?" + query if query else "")

        length = int(self.headers.get("Content-Length", 0) or 0)
        payload = self.rfile.read(length) if length else None
        headers = {k: v for k, v in self.headers.items() if k.lower() not in HOP_BY_HOP}
        headers["User-Agent"] = "curl/8.7.1"
        req = urllib.request.Request(url, data=payload, headers=headers, method=self.command)

        try:
            upstream = urllib.request.urlopen(req, timeout=300)
        except urllib.error.HTTPError as exc:
            upstream = exc
        except Exception as exc:
            msg = ("upstream error: %s" % exc).encode()
            self.send_response(502)
            self.send_header("Content-Type", "text/plain")
            self.send_header("Content-Length", str(len(msg)))
            self.end_headers()
            self.wfile.write(msg)
            return

        self.send_response(upstream.status)
        for key, value in upstream.headers.items():
            if key.lower() not in HOP_BY_HOP:
                self.send_header(key, value)
        self.send_header("Transfer-Encoding", "chunked")
        self.send_header("Connection", "close")
        self.end_headers()
        try:
            while True:
                chunk = upstream.read(4096)
                if not chunk:
                    break
                self.wfile.write(("%x\r\n" % len(chunk)).encode() + chunk + b"\r\n")
                self.wfile.flush()
            self.wfile.write(b"0\r\n\r\n")
        except (BrokenPipeError, ConnectionResetError):
            pass
        finally:
            upstream.close()

    do_GET = _handle
    do_POST = _handle
    do_PUT = _handle


if __name__ == "__main__":
    port = int(sys.argv[sys.argv.index("--port") + 1]) if "--port" in sys.argv else PORT
    print("free-llm-proxy listening on http://127.0.0.1:%d" % port, flush=True)
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
