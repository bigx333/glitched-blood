"""Runs the port and the original against one fake provider and compares what clients and the provider
see, the rows and the secret files; then lends each one's pool to the other over a relay.
usage: compare.py POOL_BLOOD POOL_GO   (see package.blood and main.go.txt)"""
import base64, http.client, json, os, re, shutil, sqlite3, stat, subprocess, sys, tempfile, threading, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

log, modes, lock, gate = [], {}, threading.Lock(), threading.Event()
SKIP = {"host", "connection", "accept-encoding", "user-agent", "content-length"}
# Blood's client adds this one when the caller sent none. It means the same as nothing.
DEFAULT = ("accept", "*/*")

def jwt(claims): return "e30." + base64.urlsafe_b64encode(json.dumps(claims).encode()).decode().rstrip("=") + ".s"

class Provider(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(self, *a): pass
    def answer(self, status, body, headers=()):
        raw = body if isinstance(body, bytes) else json.dumps(body).encode()
        self.send_response(status)
        for k, v in headers: self.send_header(k, v)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        if self.command != "HEAD": self.wfile.write(raw)
    def do_GET(self): self.do_POST()
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0)).decode()
        seen = sorted((k.lower(), v) for k, v in self.headers.items() if k.lower() not in SKIP and (k.lower(), v) != DEFAULT)
        path = self.path.split("?")[0]
        with lock: log.append(f"provider {self.command} {self.path} {seen} {body}")
        json_type = [("Content-Type", "application/json")]
        if path == "/oauth/token": return self.answer(200, {"access_token": "claude-at", "refresh_token": "claude-rt", "expires_in": 86400}, json_type)
        if path == "/profile": return self.answer(200, {"account": {"uuid": "11111111-2222-4333-8444-555555555555", "email": "é@x", "has_claude_pro": True}, "organization": {"name": "Org", "rate_limit_tier": "t"}})
        if path == "/usage": return self.answer(200, {"five_hour": {"utilization": 12.5, "resets_at": "2099-01-15T08:00:00Z"}, "limits": [{"kind": "weekly_scoped", "percent": "40", "scope": {"model": {"display_name": "Opus 5"}}}]})
        if path == "/codex-usage": return self.answer(200, {"plan_type": "plus", "rate_limit": {"primary_window": {"used_percent": 33.3, "limit_window_seconds": 18000, "reset_at": 4070908800}}})
        if path.endswith("/usercode"): return self.answer(200, {"device_auth_id": "d", "user_code": "U", "interval": "0.01"})
        if path.endswith("/deviceauth/token"): return self.answer(200, {"authorization_code": "a/c", "code_challenge": "c", "code_verifier": "v"})
        if path == "/auth/oauth/token": return self.answer(200, {"access_token": jwt({"exp": 4070908800}), "refresh_token": "codex-rt", "id_token": jwt({"email": "c@x", "https://api.openai.com/auth": {"chatgpt_account_id": "acct"}})})
        if body == '{"stream":1}':
            self.send_response(200); self.send_header("Content-Type", "text/event-stream"); self.send_header("Transfer-Encoding", "chunked"); self.end_headers()
            self.wfile.write(b"b\r\ndata: one\n\n\r\n"); self.wfile.flush()
            gate.wait(10)
            return self.wfile.write(b"b\r\ndata: two\n\n\r\n0\r\n\r\n")
        key = self.headers.get("X-Api-Key") or self.headers.get("Authorization", "")[7:20]
        status, headers, text = modes.get(key, (200, [], '{"ok":"%s"}' % key))
        self.answer(status, text.encode(), [("Content-Type", "application/json"), ("X-Odd", "yes")] + headers)

class Server(ThreadingHTTPServer):
    daemon_threads = True
    def handle_error(self, *a): pass  # a pool that was killed

server = Server(("127.0.0.1", 0), Provider)
threading.Thread(target=server.serve_forever, daemon=True).start()
UP = f"http://127.0.0.1:{server.server_port}"

class Pool:
    def __init__(self, binary, dir):
        env = {"PATH": "/usr/bin:/bin", "HOME": dir, "NOVA_DISABLE_KEYCHAIN": "1"}
        self.dir, self.p = dir, subprocess.Popen([binary, dir, UP], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env)
        self.addr = self.p.stdout.readline().strip()
        self.do("config", json.dumps({"anthropicUpstreamBaseUrl": UP + "/a/", "codexUpstreamBaseUrl": UP + "/c"}))
    def do(self, *words):
        self.p.stdin.write("\t".join(words) + "\n"); self.p.stdin.flush()
        return json.loads(self.p.stdout.readline())
    def http(self, method, path, body=None, headers=None):
        c = http.client.HTTPConnection(self.addr, timeout=20)
        c.request(method, "/api/pool" + path, body, headers or {})
        r = c.getresponse()
        kept = sorted((k.lower(), v) for k, v in r.getheaders() if k.lower() not in ("date", "content-length", "transfer-encoding", "connection"))
        out = (r.status, kept, r.read().decode())
        c.close()
        return out
    def token(self): return self.do("session", "claude")[0]["ANTHROPIC_AUTH_TOKEN"]
    def end(self):
        self.p.stdin.close()
        try: self.p.wait(8)
        except subprocess.TimeoutExpired: self.p.kill(); self.p.wait()

def scenario(binary, top):
    log.clear(); modes.clear()
    dir = os.path.join(top, "data"); os.makedirs(dir)
    out = []
    p = Pool(binary, dir)
    def note(name, value):
        with lock: out.extend(log); log.clear()
        out.append(f"{name}: {json.dumps(value, ensure_ascii=False, sort_keys=True)}")
        return value
    note("session none", p.do("session", "claude"))
    a = note("add", p.do("add", json.dumps({"provider": "claude", "sourceKind": "api-key", "apiKey": " sk-a ", "label": " A<b "})))["id"]
    b = note("add", p.do("add", json.dumps({"provider": "claude", "sourceKind": "api-key", "apiKey": "sk-b", "priority": 7})))["id"]
    note("add codex", p.do("add", json.dumps({"provider": "codex", "sourceKind": "api-key", "apiKey": "x"})))
    t = p.do("claude-start"); state = re.search(r"state=([^&]+)", t["authorizeUrl"])[1]
    note("url", re.sub(r"(state|code_challenge)=[A-Za-z0-9_-]{43}", r"\1=X", t["authorizeUrl"]))
    c = note("claude login", p.do("claude-complete", t["sessionId"], f"code#{state}"))["id"]
    note("claude again", p.do("claude-complete", t["sessionId"], "code"))
    d = p.do("codex-start"); time.sleep(0.05)
    note("codex start", {k: v for k, v in d.items() if k != "expiresAt"})
    x = note("codex login", p.do("codex-poll", d["sessionId"]))["account"]["id"]
    note("codex again", p.do("codex-poll", d["sessionId"]))
    note("session claude", p.do("session", "claude")); note("session codex", p.do("session", "codex")); note("session odd", p.do("session", "mock"))
    tok = p.token()
    user = lambda s, parent="": json.dumps({"account_uuid": None, "session_id": s, "parent_session_id": parent})
    ask = lambda s, model="claude-opus-5", **h: p.http("POST", "/v1/messages?beta=true", json.dumps({"z": 1.50, "model": model, "text": "<é>", "metadata": {"user_id": user(s), "k": 1}}), {"x-nova-account-pool-token": tok, "Content-Type": "application/json", "Anthropic-Version": "1", "Cookie": "no", **h})
    for name, req in [("no token", ("POST", "/v1/messages", "{}", {})), ("bad token", ("POST", "/v1/responses", "{}", {"Authorization": "Bearer x"})), ("hello", ("HEAD", "/api/hello")), ("availability", ("GET", "/availability", None, {"Authorization": "Bearer " + tok})), ("availability denied", ("GET", "/availability"))]:
        note(name, p.http(*req))
    note("first", ask("s1"))
    modes["sk-a"] = (429, [("anthropic-ratelimit-unified-5h-status", "rejected"), ("anthropic-ratelimit-unified-5h-reset", "4070908800"), ("anthropic-ratelimit-unified-7d_opus-utilization", "1")], "{}")
    note("exhausted", ask("s1")); note("moved", ask("s1")); note("new", ask("s2"))
    modes["claude-at"] = (503, [("Retry-After", "7")], " busy ")
    modes["Bearer claude"[7:]] = modes["claude-at"]
    note("failover", ask("s3"))
    modes["sk-b"] = (401, [], "no such key")
    note("all down", ask("s4"))
    note("status", p.do("status"))
    modes.clear()
    note("enabled", p.do("enable", b)); note("disabled", p.do("disable", a)); note("refreshed", p.do("refresh", c))
    note("codex", p.http("POST", "/v1/responses", json.dumps({"prompt_cache_key": "k"}), {"Authorization": "bearer " + tok, "thread-id": "t9", "Content-Type": "application/json", "OpenAI-Beta": "b", "X-Secret": "s"}))
    note("models", p.http("GET", "/v1/models?client_version=1", None, {"Authorization": "bearer " + tok}))
    note("bad request", (modes.update({"sk-b": (400, [], '{"error":"bad"}')}), ask("s5"))[1])
    note("removed", p.do("remove", x)); note("removed again", p.do("remove", x)); note("missing", p.do("enable", "nope"))
    note("config bad", p.do("config", json.dumps({"switchThreshold": 2})))
    note("rotated", p.do("rotate", "laptop")); note("rotate nobody", p.do("rotate", "x"))
    note("status", p.do("status"))
    p.end()
    db = sqlite3.connect(dir + "/nova.sqlite")
    for t in ("pool_accounts", "pool_quotas", "pool_affinity", "pool_active_account", "pool_thread_bypass", "settings"):
        for r in db.execute(f"SELECT * FROM {t} ORDER BY rowid"): out.append(f"{t} {json.dumps(r, ensure_ascii=False)}")
    secrets = dir + "/account-pool/secrets"
    for d in (dir + "/account-pool", secrets): out.append(f"dir {oct(stat.S_IMODE(os.stat(d).st_mode))}")
    files = [(open(f"{secrets}/{f}").read(), oct(stat.S_IMODE(os.stat(f"{secrets}/{f}").st_mode)), f) for f in os.listdir(secrets)]
    out += [f"file {f} {mode} {text!r}" for text, mode, f in sorted(files)]
    ids, now = {}, time.time()
    def number(kind): return lambda m: "%s%d" % (kind, ids.setdefault(m[0], len(ids)))
    text = "\n".join(out).replace(p.addr, "ADDR").replace(UP, "UP")
    text = re.sub(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", number("ID"), text)
    text = re.sub(r"(?<![\w-])[A-Za-z0-9_-]{43}(?![\w-])", number("TOK"), text)
    text = re.sub(r"\b1\d{12}\b", lambda m: "SOON" if abs(int(m[0]) / 1e3 - now) < 172800 else m[0], text)
    text = re.sub(r"\b1\d{18}\b", "NOW", text)
    return re.sub(r"(/api/pool#)[0-9a-f]{8}", r"\1HASH", text).split("\n")

def relay(owner, child, top, name):
    log.clear(); modes.clear()
    dirs = [os.path.join(top, name, d) for d in ("owner", "child")]
    for d in dirs: os.makedirs(d)
    o, c = Pool(owner, dirs[0]), Pool(child, dirs[1])
    try:
        o.do("add", json.dumps({"provider": "claude", "sourceKind": "api-key", "apiKey": "sk-o"}))
        assert o.do("serve-relay", c.do("attach-relay")) is True
        for _ in range(100):
            env = c.do("session", "claude")[0]
            if env: break
            time.sleep(0.05)
        tok = env["ANTHROPIC_AUTH_TOKEN"]
        ask = lambda body: c.http("POST", "/v1/messages", body, {"x-nova-account-pool-token": tok})
        first = ask('{"model":"m"}')
        assert first[0] == 200 and ("x-odd", "yes") in first[1] and first[2] == '{"ok":"sk-o"}', first
        big = json.dumps({"pad": "x" * (9 << 20)})
        assert ask(big)[0] == 200 and log[-1].endswith(big)
        modes["sk-o"] = (200, [], "y" * (5 << 20))
        got = []
        ts = [threading.Thread(target=lambda: got.append(len(ask("{}")[2]))) for _ in range(12)]
        [t.start() for t in ts]; [t.join() for t in ts]
        assert got == [5 << 20] * 12, got
        assert c.http("GET", "/v1/models", None, {"x-nova-account-pool-token": tok})[0] == 503
        assert o.do("status")["accounts"][0]["lastUsedHostId"] == "sandbox"
        assert c.do("status")["parent"]["availability"] == {"claude": True, "codex": False}
        # An event passes before the provider sends the next one.
        gate.clear()
        h = http.client.HTTPConnection(c.addr, timeout=10)
        h.request("POST", "/api/pool/v1/messages", '{"stream":1}', {"x-nova-account-pool-token": tok})
        r = h.getresponse()
        early = r.read1(100)
        gate.set()
        assert (early, r.read()) == (b"data: one\n\n", b"data: two\n\n"), early
        if child == sys.argv[1]:
            # Without the owner, the child says why it can't serve. The original only does after 30 s.
            o.p.kill(); o.p.wait()
            modes.clear()
            waiting = []
            t = threading.Thread(target=lambda: waiting.append(ask("{}"))); t.start(); time.sleep(0.3)
            # One that waits is served once an owner is back.
            o = Pool(owner, dirs[0])
            o.do("serve-relay", c.do("attach-relay")); t.join()
            assert waiting[0][0] == 200 and waiting[0][2] == '{"ok":"sk-o"}', waiting
            o.p.kill(); o.p.wait()
            r = ask("{}")
            assert r[0] == 502 and ("lost its connection" in r[2] or "could not reach the parent" in r[2]), r
        print(f"ok relay: {name}")
    finally:
        for p in (o, c): p.p.kill(); p.p.wait()

def main():
    blood, go = sys.argv[1:3]
    top = tempfile.mkdtemp(prefix="pool-compare.")
    results = {}
    for name, binary in (("go", go), ("blood", blood)):
        os.makedirs(f"{top}/{name}")
        results[name] = scenario(binary, f"{top}/{name}")
        open(f"{top}/{name}.txt", "w").write("\n".join(results[name]) + "\n")
    diff = subprocess.run(["diff", f"{top}/go.txt", f"{top}/blood.txt"], capture_output=True, text=True).stdout
    print(diff if diff else f"ok same: {len(results['go'])} lines")
    relay(blood, go, top, "owner blood, child go")
    relay(go, blood, top, "owner go, child blood")
    relay(blood, blood, top, "both blood")
    if diff: sys.exit(f"DIFFERENT (files in {top})")
    shutil.rmtree(top)

if __name__ == "__main__": main()
