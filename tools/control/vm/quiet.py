#!/usr/bin/env python3
"""What the app costs on this Mac while an agent works in the thread in view, without taking the focus (quiet.m).

    quiet.py APP FAKES QUIET.dylib FOLDER [SECONDS [busy]]

With `busy` the agent runs a command that doesn't end, which the chat shows with a spinner.

FOLDER is made for the run, with a home and data of its own; the agent is a fake. The app shows for less than two minutes,
and all that was started ends with it. Prints a line of JSON: per cent of a core for the app and the window server, the
pictures it drew each second, and what the display link was asked for."""
import json, os, re, signal, subprocess, sys, time

app, fakes, lib, dir = (os.path.realpath(x) for x in sys.argv[1:5])
secs = float(sys.argv[5]) if len(sys.argv) > 5 else 12
here = os.path.dirname(os.path.realpath(__file__))
os.makedirs(dir)
for d in ("home", "bin", "fakelog", "gates", "work"): os.mkdir(f"{dir}/{d}")
for f in ("claude", "codex", "agy", "gh", "tailscale"): os.symlink(fakes, f"{dir}/bin/{f}")
if "busy" in sys.argv[6:]:
    from vm import BUSY
    os.mkdir(dir + "/kept")
    os.rename(dir + "/bin/claude", dir + "/kept/claude")
    with open(dir + "/bin/claude", "w") as f: f.write(BUSY)
    os.chmod(dir + "/bin/claude", 0o755)
    open(dir + "/busy", "w").close()
env = {"HOME": dir + "/home", "TMPDIR": dir + "/home", "PATH": dir + "/bin:/usr/bin:/bin:/usr/sbin:/sbin", "SHELL": "/bin/sh", "LANG": "en_US.UTF-8", "USER": "nova",
       "NOVA_DISABLE_KEYCHAIN": "1", "NOVA_SKIP_SHELL_PATH": "1", "NOVA_DISABLE_TAILSCALE_LISTEN": "1", "GIT_CONFIG_NOSYSTEM": "1"}
quiet = {"DYLD_INSERT_LIBRARIES": lib, "QUIET_LOG": dir + "/quiet.log", "QUIET_CLICK": "120 451", "QUIET_CLICK_WHEN": dir + "/click"}


def call(method, **params):
    r = subprocess.run([sys.executable, here + "/nvcall.py", method, json.dumps(params)], cwd=dir, capture_output=True, text=True, timeout=20)
    return json.loads(r.stdout or "{}")


def used(pid):
    t = subprocess.run(["ps", "-o", "time=", "-p", str(pid)], capture_output=True, text=True).stdout.strip()
    m, s = t.rsplit(":", 1)
    return sum(int(x) * 60 ** i for i, x in enumerate(reversed(m.split(":")), 1)) + float(s)


def wait(ask, what, limit=20):
    end = time.time() + limit
    while time.time() < end:
        r = ask()
        if r: return r
        time.sleep(0.2)
    raise SystemExit(f"no {what} after {limit} s")


def drawn(since=0): return [(float(l.split()[0]), int(l.split()[2])) for l in open(dir + "/quiet.log") if " drawn " in l and float(l.split()[0]) > since]


began, daemon = time.time(), 0
p = subprocess.Popen([app + "/Contents/MacOS/Glitched Nova Blood", "--data-dir", dir + "/home/.nova-blood", "--port", "0"], cwd=dir, env={**env, **quiet}, stdin=subprocess.DEVNULL, stdout=open(dir + "/app.log", "w"), stderr=subprocess.STDOUT, start_new_session=True)
try:
    daemon = wait(lambda: os.path.exists(dir + "/home/.nova-blood/daemon.json") and json.load(open(dir + "/home/.nova-blood/daemon.json")).get("pid"), "daemon")
    wait(lambda: os.path.exists(dir + "/quiet.log") and sum(n for _, n in drawn()) > 5, "picture of the window")
    t = call("thread.create", title="Works", providerId="claude", modelId="sonnet")["id"]
    call("message.send", threadId=t, text="[hang] Work on")
    time.sleep(2)
    open(dir + "/click", "w").close()
    time.sleep(5)
    server = subprocess.run(["pgrep", "-x", "WindowServer"], capture_output=True, text=True).stdout.split()[0]
    a, at = (used(p.pid), used(server), used(daemon)), time.time()
    time.sleep(secs)
    b, took = (used(p.pid), used(server), used(daemon)), time.time() - at
    log = open(dir + "/quiet.log").read().splitlines()
    out = {"app %": round(100 * (b[0] - a[0]) / took, 1), "window server %": round(100 * (b[1] - a[1]) / took, 1), "daemon %": round(100 * (b[2] - a[2]) / took, 1), "drawn each second": [n for _, n in drawn()][-int(secs):],
           "link": [l.split(" ", 1)[1] for l in log if " link " in l], "click": [l.split(" ", 1)[1] for l in log if " click " in l], "thread": call("thread.get", id=t).get("status")}
    print(json.dumps(out), flush=True)
finally:
    # Only what this run started: the app, its daemon, and what that started.
    for pid in (p.pid, daemon):
        if pid:
            try: os.kill(int(pid), signal.SIGTERM)
            except ProcessLookupError: pass
    time.sleep(1.5)
    if p.poll() is None: p.kill()
    left = subprocess.run(["pgrep", "-f", dir + "/"], capture_output=True, text=True).stdout.split()
    for pid in left:
        if int(pid) != os.getpid():
            try: os.kill(int(pid), signal.SIGKILL)
            except ProcessLookupError: pass
    print(f"shown for {time.time() - began:.0f} s", file=sys.stderr)
