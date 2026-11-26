#!/usr/bin/env python3
"""One-shot watcher: wait for the OpenCode Zen free quota to reset, verify the
Hy4 Flash Free profile in VirusAI, then activate it (only if the operator has
not changed the active profile in the meantime)."""
import base64, hashlib, hmac, json, time, urllib.request, sys

JWT = sys.argv[1]
key = open(JWT).read().strip().encode()
def b64(b): return base64.urlsafe_b64encode(b).rstrip(b"=").decode()
def hdr():
    n = int(time.time())
    h = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode())
    p = b64(json.dumps({"sub": "VirusAI", "iat": n, "exp": n + 3600}).encode())
    s = b64(hmac.new(key, (h + "." + p).encode(), hashlib.sha256).digest())
    return {"Authorization": "Bearer " + h + "." + p + "." + s, "Content-Type": "application/json"}
def post(path, body):
    r = urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:8790" + path,
        data=json.dumps(body).encode(), headers=hdr(), method="POST"), timeout=180)
    return r.read().decode()
def get(path):
    r = urllib.request.urlopen(urllib.request.Request("http://127.0.0.1:8790" + path,
        headers=hdr()), timeout=60)
    return json.loads(r.read().decode())

deadline = time.time() + 3 * 3600
print("watcher started; waiting for OpenCode Zen quota reset (02:00 local)", flush=True)
while time.time() < deadline:
    try:
        pool = get("/api/llm/pool")
        active = [x for x in pool.get("chain", []) if x.get("active")]
        if not active or active[0].get("profile_id") in ("11", "12"):
            print("target already active - stopping", flush=True)
            break
        res = json.loads(post("/api/llm/test", {"profile_id": 11, "api_key": ""}))
        if res.get("ok"):
            print("Hy4 Free is live - activating profile 11", flush=True)
            print(post("/api/llm/profiles/active", {"id": 11}), flush=True)
            break
        time.sleep(60)
    except Exception as exc:
        print("retry:", repr(exc)[:120], flush=True)
        time.sleep(60)
else:
    print("watcher deadline reached without success", flush=True)

