"""Runs the port and the original against an original daemon each, and compares what they say, the
files they move and the rows they store.
usage: compare.py HOSTS_BLOOD HOSTS_GO NOVA_GO   (see package.blood and go/main.go)
Everything happens below a temporary directory, on free ports; `ssh` and `tailscale` are stand-ins."""
import json, os, re, shutil, signal, sqlite3, subprocess, sys, tempfile, time
from concurrent.futures import ThreadPoolExecutor

here = os.path.dirname(os.path.abspath(__file__))
DATES = {"GIT_AUTHOR_DATE": "2025-01-01T00:00:00Z", "GIT_COMMITTER_DATE": "2025-01-01T00:00:00Z", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"}
TAILSCALE = '{"BackendState":"Running","Self":{"ID":"me","HostName":"hub","DNSName":"hub.ts.net.","TailscaleIPs":["100.64.0.1"],"OS":"macos"},"Peer":{"a":{"ID":"a","HostName":"box","DNSName":"box.ts.net.","TailscaleIPs":["127.0.0.1"],"OS":"linux","Online":true},"b":{"ID":"b","HostName":"off","Online":false}}}'

def script(path, text):
    with open(path, "w") as f: f.write(text)
    os.chmod(path, 0o755)

def setup(top):
    os.makedirs(top + "/bin"); os.makedirs(top + "/home"); os.makedirs(top + "/data"); os.makedirs(top + "/mine")
    # The stand-in for ssh is the one of the tests.
    fake = re.search(r'FAKE_SSH: str = """\n(.*?)\n    """', open(here + "/../ssh_tests.blood").read(), re.S)[1]
    script(top + "/bin/ssh", "\n".join(l[4:] for l in fake.split("\n")).replace("$$", "$").replace("\\\\", "\\"))
    script(top + "/bin/tailscale", f"#!/bin/sh\ncat <<'E'\n{TAILSCALE}\nE\n")
    env = {"PATH": f"{top}/bin:/usr/bin:/bin", "HOME": top + "/home", "NOVA_DISABLE_KEYCHAIN": "1", "TMPDIR": "/tmp", **DATES}
    def git(at, *args): subprocess.run(["git", *args], cwd=f"{top}/{at}", env=env, check=True, capture_output=True)
    def put(name, text): open(f"{top}/mine/{name}", "w").write(text)
    git("mine", "init", "-b", "main"); git("mine", "config", "user.name", "T"); git("mine", "config", "user.email", "t@t")
    put("README.md", "# Shared\n\nInitial line.\n"); put("old.txt", "old\n"); put("name.txt", "one\ntwo\nthree\nfour\n")
    git("mine", "add", "."); git("mine", "commit", "-m", "first")
    for clone in ("peer", "third"): git(".", "clone", "-q", top + "/mine", top + "/" + clone)
    for at in ("mine", "peer", "third"):
        git(at, "remote", "add" if at == "mine" else "set-url", "origin", "git@github.com:acme/widget.git")
        git(at, "config", "user.name", "T"); git(at, "config", "user.email", "t@t")
    put("README.md", "# Shared\n\nInitial line.\nAn edit\n"); put("added.txt", "added\n"); put("loose.txt", "loose\n")
    git("mine", "add", "added.txt"); git("mine", "rm", "-q", "old.txt"); git("mine", "mv", "name.txt", "renamed.txt")
    open(top + "/mine/blob.bin", "wb").write(b"\xff\x00")
    return env

def run(binary, nova, top):
    env = setup(top)
    peer = top + "/peerdata"
    daemon = subprocess.Popen([nova, "daemon", "--data-dir", peer, "--port", "0"], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(100):
            if os.path.exists(peer + "/daemon.json"): break
            time.sleep(0.1)
        info = json.load(open(peer + "/daemon.json")); info = info.get("daemon", info)
        url, token, peer_id = info["httpUrl"], open(peer + "/ipc-token").read().strip(), open(peer + "/host-id").read().strip()
        done = subprocess.run([binary, top, url, token, peer_id], env=env, capture_output=True, text=True, timeout=90)
    finally:
        daemon.send_signal(signal.SIGINT)
        try: daemon.wait(8)
        except subprocess.TimeoutExpired: daemon.kill(); daemon.wait()
    lines = done.stdout.splitlines() + ([] if done.returncode == 0 else [f"exit {done.returncode}", *done.stderr.splitlines()[:20]])
    db = sqlite3.connect(top + "/data/nova.sqlite")
    for t in ("hosts", "threads", "messages"):
        cur = db.execute(f"SELECT * FROM {t} ORDER BY rowid"); names = [c[0] for c in cur.description]
        for r in cur: lines.append(f"{t} " + json.dumps({k: v for k, v in zip(names, r) if v not in (None, "", 0)}, ensure_ascii=False))
    left = subprocess.run(["pgrep", "-f", top + "/bin/ssh"], capture_output=True, text=True).stdout
    lines.append(f"tunnels left: {left!r}")
    # What a turn on the peer makes of a thread while nobody waits for it.
    busy = {"status", "lastError", "activeRunId", "needsAttention", "attentionReason", "unreadCount", "lastMessageAt", "lastTurnEndedAt"}
    timing = {"latencyMs", "latency_ms", "hostname"}
    def clean(x):
        if isinstance(x, dict): return {k: clean(v) for k, v in x.items() if k not in timing and not (k in busy and "worktreePath" in x)}
        return [clean(v) for v in x] if isinstance(x, list) else x
    ids = {}
    def number(kind): return lambda m: "%s%d" % (kind, ids.setdefault(m[0], len(ids)))
    out = []
    for l in lines:
        m = re.match(r"([^\[{]*?!?) ([\[{].*)$", l)
        if m:
            try: l = m[1] + " " + json.dumps(clean(json.loads(m[2])), ensure_ascii=False)
            except ValueError: pass
        l = l.replace(os.path.realpath(top), "TOP").replace(top, "TOP").replace(url.split(":")[-1], "PORT").replace(token, "TOKEN")
        l = re.sub(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)", "TIME", l)
        l = re.sub(r"\b1\d{18}\b", "NANOS", l)
        l = re.sub(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", number("ID"), l)
        out.append(re.sub(r"127\.0\.0\.1:\d{4,5}", "127.0.0.1:LOCAL", l))
    return out

def main():
    blood, go, nova = (os.path.abspath(a) for a in sys.argv[1:4])
    top = tempfile.mkdtemp(prefix="hosts-compare.", dir="/tmp")
    for n in ("go", "blood"): os.makedirs(f"{top}/{n}")
    with ThreadPoolExecutor(2) as pool:
        a, b = pool.submit(run, go, nova, top + "/go"), pool.submit(run, blood, nova, top + "/blood")
        results = {"go": a.result(), "blood": b.result()}
    for n, r in results.items(): open(f"{top}/{n}.txt", "w").write("\n".join(r) + "\n")
    diff = subprocess.run(["diff", f"{top}/go.txt", f"{top}/blood.txt"], capture_output=True, text=True).stdout
    if diff: print(diff); sys.exit(f"DIFFERENT (files in {top})")
    print(f"ok same: {len(results['go'])} lines")
    shutil.rmtree(top)

if __name__ == "__main__": main()
