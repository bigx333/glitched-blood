#!/usr/bin/env python3
"""run.py LIVE NOVA: runs nova.ui.terminal.live against a daemon of its own, for about half a minute.

NOVA is the port's `nova` or reference/nova-go. The daemon, its shell (/bin/sh) and everything they
write live in a temporary directory, HOME too; only the daemon started here is stopped.
"""
import json, os, shutil, signal, subprocess, sys, tempfile, time

LIVE, NOVA = map(os.path.abspath, sys.argv[1:3])
top = os.path.realpath(tempfile.mkdtemp(prefix="nova-terminal-", dir="/tmp"))
for d in ("home", "data", "tmp", "work"): os.makedirs(f"{top}/{d}", mode=0o700)
env = {"HOME": f"{top}/home", "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "TMPDIR": f"{top}/tmp", "SHELL": "/bin/sh", "PS1": "$ ", "TERM": "xterm-256color",
       "NOVA_DISABLE_KEYCHAIN": "1", "LANG": "en_US.UTF-8"}
log = open(f"{top}/daemon.log", "wb")
daemon = subprocess.Popen([NOVA, "daemon", "--data-dir", f"{top}/data", "--port", "0"], env=env, stdout=log, stderr=log, stdin=subprocess.DEVNULL)
code = 1
try:
    end = time.time() + 30
    while time.time() < end:
        try:
            if json.load(open(f"{top}/data/daemon.json"))["pid"] == daemon.pid: break
        except (OSError, ValueError, KeyError): pass
        if daemon.poll() is not None: sys.exit("the daemon ended: " + open(f"{top}/daemon.log").read()[-800:])
        time.sleep(0.1)
    code = subprocess.run([LIVE, "--data-dir", f"{top}/data", "--port", "0", "--folder", f"{top}/work", "--program", NOVA], env=env, timeout=240).returncode
finally:
    daemon.send_signal(signal.SIGTERM)
    try: daemon.wait(10)
    except subprocess.TimeoutExpired: daemon.kill()
    shutil.rmtree(top, ignore_errors=True)
sys.exit(code)
