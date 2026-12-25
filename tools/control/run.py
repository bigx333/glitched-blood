"""A run: a machine of its own for one app and its daemon, in /tmp/<run>. Nothing outside is touched."""
import base64, json, os, re, shutil, signal, socket, sqlite3, struct, subprocess, sys, time
import urllib.request
import ui

ROOT = os.path.realpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "../.."))
BIN = os.environ.get("NOVA_CONTROL_BIN") or os.path.join(ROOT, "build/control")
FAKES = ["claude", "codex", "agy", "gh", "tailscale", "ssh", "caffeinate", "mcp-fake"]
RESTLESS = "nova: the window's loop doesn't rest:"  # app/ui/window/restless.blood
# Would open something on the user's screen. They only write down what they were asked.
RECORDED = ["open", "osascript", "code", "cursor", "zed", "subl", "say", "afplay"]
REAL_HOME = os.path.expanduser("~" + os.environ.get("SUDO_USER", os.environ.get("USER", "")))


class Error(Exception): pass


def profile(run, evidence):
    """Loopback only; writes only in the run; no reading of the user's agents and secrets; opens nothing."""
    secret = [".claude", ".claude.json", ".codex", ".glitched-nova", ".glitched-nova-dev", ".gemini", ".config/gh", ".ssh", "Library/Keychains", ".nova-blood"]
    return "\n".join([
        "(version 1)", "(allow default)", "(deny network-outbound)", '(allow network-outbound (remote ip "localhost:*"))', f'(allow network-outbound (subpath "{run}"))',
        "(deny file-write*)", '(allow file-write* (subpath "/dev"))', f'(allow file-write* (subpath "{run}") (subpath "{evidence}"))',
        # Metal's compiled shaders and the like, in the system's cache folder of this user.
        f'(allow file-write* (subpath "{os.path.realpath(os.confstr(65538))}"))',
        *[f'(deny file-read* (subpath "{REAL_HOME}/{d}"))' for d in secret],
        '(deny process-exec (literal "/usr/bin/security") (literal "/usr/bin/open") (literal "/usr/bin/osascript"))', "(deny lsopen)", "(deny appleevent-send)", ""])


def alive(pid, what):
    """Whether `pid` still is the program we started, and not another that got its number."""
    if not pid: return False
    for _ in range(5):
        out = subprocess.run(["/bin/ps", "-p", str(pid), "-o", "stat=,command="], capture_output=True, text=True).stdout.strip()
        if not out or out.startswith("Z"): return False
        if what in out: return True
        time.sleep(0.05)  # a program that has just started may not show its arguments yet
    return False


def stop(pid, what, limit=6.0):
    if not alive(pid, what): return
    os.kill(pid, signal.SIGTERM)
    if gone(pid, what, limit): return
    print(f"control-nova: {what} ({pid}) ignored SIGTERM for {limit:g} s; killing it", file=sys.stderr)
    if alive(pid, what): os.kill(pid, signal.SIGKILL)
    gone(pid, what, 3)


def gone(pid, what, limit):
    end = time.time() + limit
    while time.time() < end:
        try: os.waitpid(pid, os.WNOHANG)
        except ChildProcessError: pass
        if not alive(pid, what): return True
        time.sleep(0.05)
    return False


class Run:
    def __init__(self, id):
        if not re.fullmatch(r"[A-Za-z0-9._-]{1,28}", id) or id.startswith("."): raise Error("a run's name is up to 28 letters, digits, '.', '_' and '-'")
        self.id, self.dir = id, f"/private/tmp/{id}"
        self.data, self.home, self.sock = self.dir + "/data", self.dir + "/home", self.dir + "/ui.sock"
        self.state = {}
        self._ui = None

    # --- Starting and stopping ---

    @staticmethod
    def open(id):
        r = Run(id)
        try: r.state = json.load(open(r.dir + "/state.json"))
        except FileNotFoundError: raise Error(f"there is no run {id!r}; see `control-nova launch`") from None
        return r

    def save(self):
        with open(self.dir + "/state.json", "w") as f: json.dump(self.state, f, indent=2)

    def create(self, evidence=None, daemon="ours", nova=None, driven=None):
        if os.path.lexists(self.dir): raise Error(f"{self.dir} is there already; take another name, or `control-nova cleanup --run-id {self.id}`")
        nova, driven, fakes = nova or BIN + "/nova", driven or BIN + "/nova-driven", BIN + "/fakes"
        server = {"ours": nova, "original": ROOT + "/reference/nova-go"}.get(daemon, daemon)
        for p in (nova, driven, fakes, server):
            if not os.access(p, os.X_OK): raise Error(f"there is no program {p}; see `control-nova build`")
        evidence = os.path.realpath(evidence or f"/tmp/nova-evidence/{self.id}")
        os.makedirs(evidence, exist_ok=True)
        os.mkdir(self.dir, 0o700)
        for d in ("data", "home", "bin", "tmp", "work", "fakelog", "gates"): os.mkdir(f"{self.dir}/{d}", 0o700)
        for f in FAKES: os.symlink(fakes, f"{self.dir}/bin/{f}")
        os.symlink(shutil.which("git") or "/usr/bin/git", self.dir + "/bin/git")
        for f in RECORDED:
            with open(f"{self.dir}/bin/{f}", "w") as s:
                s.write(f'#!/bin/sh\n{{ printf \'%s\' {f}; for a in "$@"; do printf \'\\t%s\' "$a"; done; echo; }} >> "{self.dir}/fakelog/started.tsv"\n')
            os.chmod(f"{self.dir}/bin/{f}", 0o755)
        with open(self.home + "/.gitconfig", "w") as f:
            f.write("[user]\n\tname = Nova Tester\n\temail = tester@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n[protocol \"file\"]\n\tallow = always\n"
                    f'[url "{self.dir}/remotes/"]\n\tinsteadOf = https://github.com/\n')
        with open(self.dir + "/sandbox.sb", "w") as f: f.write(profile(self.dir, evidence))
        head = subprocess.run(["git", "-C", ROOT, "rev-parse", "--short", "HEAD"], capture_output=True, text=True).stdout.strip()
        self.state = {"nova": os.path.realpath(nova), "driven": os.path.realpath(driven), "server": server, "daemon": daemon, "evidence": evidence, "head": head, "daemon_pid": 0, "gui_pid": 0}
        if daemon == "original": self._natives()
        self.save()

    def _natives(self):
        """The original's SQLite library, which it would download."""
        found = os.path.join(REAL_HOME, "Library/Caches/mygo/natives")
        if not os.path.isdir(found): raise Error(f"the original needs {found}")
        os.makedirs(self.home + "/Library/Caches/mygo")
        subprocess.run(["cp", "-cR", found, self.home + "/Library/Caches/mygo/natives"], check=True)

    def env(self, **more):
        return {
            "HOME": self.home, "CFFIXED_USER_HOME": self.home, "PATH": self.dir + "/bin:/usr/bin:/bin:/usr/sbin:/sbin", "TMPDIR": self.dir + "/tmp", "SHELL": "/bin/sh",
            "USER": "nova", "LOGNAME": "nova", "LANG": "en_US.UTF-8", "TZ": "UTC", "NOVA_SKIP_SHELL_PATH": "1", "NOVA_DISABLE_KEYCHAIN": "1", "NOVA_DISABLE_TAILSCALE_LISTEN": "1",
            "NOVA_APP_NAME": "nova-control-" + self.id, "DOCKER_HOST": f"unix://{self.dir}/no-docker.sock", "BOAT_API_URL": "http://127.0.0.1:1/api/v1", "GIT_CONFIG_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0",
            "XDG_RUNTIME_DIR": self.dir + "/tmp", **{k: os.environ[k] for k in ("NOVA_AGENT_REST_MS",) if k in os.environ}, **more}

    def _start(self, args, log, cwd=None, **env):
        out = open(f"{self.dir}/{log}", "ab")
        return subprocess.Popen(["/usr/bin/sandbox-exec", "-f", self.dir + "/sandbox.sb", *args], cwd=cwd or self.dir + "/work", env=self.env(**env), stdin=subprocess.DEVNULL, stdout=out, stderr=out, start_new_session=True).pid

    def tail(self, log, n=30):
        try: return "\n".join(open(f"{self.dir}/{log}", errors="replace").read().splitlines()[-n:])
        except FileNotFoundError: return ""

    def restless(self):
        """What the app said of a loop that turns for nothing (app/ui/window/restless.blood), which takes a whole core."""
        try: return "\n".join(l for l in open(f"{self.dir}/gui.log", errors="replace").read().splitlines() if RESTLESS in l)
        except FileNotFoundError: return ""

    def start_daemon(self, limit=20):
        self.state["daemon_pid"] = pid = self._start([self.state["server"], "daemon", "--data-dir", self.data, "--port", "0"], "daemon.log")
        self.save()
        end = time.time() + limit
        while time.time() < end:
            s = self.status()
            if s.get("running") and s.get("ready"):
                self.state["url"], self.state["port"] = s["httpUrl"], s["port"]
                # sandbox-exec and the guard of `reference/` become the daemon, but the daemon knows best.
                self.state["daemon_pid"] = s.get("pid") or pid
                self.save()
                return
            if not alive(pid, self.data): raise Error("the daemon ended before it was ready:\n" + self.tail("daemon.log"))
            time.sleep(0.1)
        raise Error(f"the daemon wasn't ready after {limit} s:\n" + self.tail("daemon.log"))

    def start_gui(self, limit=20, ready=True):
        self.state["gui_pid"] = pid = self._start([self.state["driven"], "--data-dir", self.data, "--port", "0"], "gui.log", cwd=ROOT, NOVA_DRIVE_RUN=self.dir, NOVA_DRIVE_SOCKET=self.sock, NOVA_DRIVE_DAEMON=self.state["server"])
        self.save()
        self._ui = None
        end = time.time() + limit
        while not os.path.exists(self.sock):
            if not alive(pid, self.data): raise Error("the app ended before it opened:\n" + self.tail("gui.log"))
            if time.time() > end: raise Error(f"the app opened no socket in {limit} s:\n" + self.tail("gui.log"))
            time.sleep(0.05)
        self.ui.tree()  # answers once the window is open
        self.unseen()
        self.ui.event(13)  # as if it were the window the user types in
        if ready:
            self.ui.wait("What should we build?", limit=15)
            self.ui.wait("Loading models…", gone=True, limit=20)
            self.ui.settle()

    def unseen(self):
        """Asks the system itself: this app must have no window, and not be in front."""
        out = json.loads(subprocess.run([BIN + "/windows", str(self.state["gui_pid"])], capture_output=True, text=True, check=True).stdout)
        if out["windows"] or out["front"] == self.state["gui_pid"]:
            self.stop_gui(ask=False)
            raise Error(f"the app has a window on this Mac, or came to the front, and was stopped: {out}")
        return out

    def stop_gui(self, ask=True):
        """Quits as a user would, then with a signal."""
        pid = self.state.get("gui_pid")
        if ask and alive(pid, self.data) and os.path.exists(self.sock):
            try: self.ui.event(10)
            except (OSError, ui.Failed): pass
            gone(pid, self.data, 4)
        if self._ui: self._ui.close()
        self._ui = None
        stop(pid, self.data)
        if os.path.exists(self.sock): os.unlink(self.sock)
        self.state["gui_pid"] = 0
        self.save()

    def has_quit(self): return not alive(self.state.get("gui_pid"), self.data)

    def stop_daemon(self):
        stop(self.state.get("daemon_pid"), self.data)
        self.state["daemon_pid"] = 0
        self.save()

    def cleanup(self, keep=False):
        self.stop_gui()
        self.stop_daemon()
        # What they started, such as a terminal's shell, and only that: our programs with the run's folder in their arguments.
        for line in subprocess.run(["/bin/ps", "-axo", "pid=,command="], capture_output=True, text=True).stdout.splitlines():
            pid, _, cmd = line.strip().partition(" ")
            program = cmd.split(" ")[0]
            ours = program.startswith(self.dir + "/") or program == "/usr/bin/sandbox-exec" or os.path.realpath(program) in (self.state["nova"], self.state["driven"], os.path.realpath(self.state["server"]))
            if ours and self.dir + "/" in cmd: stop(int(pid), self.dir + "/")
        for log in ("daemon.log", "gui.log", "asked.jsonl"):
            if os.path.exists(f"{self.dir}/{log}"): shutil.copy(f"{self.dir}/{log}", self.state["evidence"])
        if not keep: shutil.rmtree(self.dir)

    # --- What a test asks ---

    @property
    def ui(self):
        if self._ui is None: self._ui = ui.Window(self.sock)
        return self._ui

    def cli(self, *args, ours=True, **how):
        """`nova ARGS` on this run's data. The commands that take a data folder get it."""
        args = list(args)
        if args and args[0] in ("status", "stop", "pair", "mcp", "daemon"): args[1:1] = ["--data-dir", self.data]
        elif args and args[0] == "hub" and len(args) > 1: args[2:2] = ["--data-dir", self.data]
        elif args and args[0] == "pool" and len(args) > 1: args += ["--data-dir", self.data]
        elif not args or args[0] not in ("version", "help"): raise Error("only status, stop, pair, mcp, daemon, hub, pool, version and help; anything else could open an app")
        return subprocess.run(["/usr/bin/sandbox-exec", "-f", self.dir + "/sandbox.sb", self.state["nova" if ours else "server"], *args], cwd=self.dir + "/work", env=self.env(), capture_output=True, text=True, timeout=60, **how)

    def status(self):
        r = self.cli("status", "--json", ours=False)
        try: return json.loads(r.stdout)
        except ValueError: return {}

    def healthy(self):
        try:
            with urllib.request.urlopen(self.state["url"] + "/healthz", timeout=5) as r: return r.status == 200
        except OSError: return False

    def sql(self, query, *args):
        db = sqlite3.connect(f"file:{self.data}/nova.sqlite?mode=ro", uri=True, timeout=5)
        db.row_factory = sqlite3.Row
        try: return [dict(r) for r in db.execute(query, args)]
        finally: db.close()

    def mcp(self, tool, args=None, thread=None):
        """Calls a tool of `nova mcp` as an agent does; `list` lists them."""
        first = ("tool_search", "tool_call", "todos_set", "clarify_questions", "request_credentials", "thread_read_item", "html_render")
        if tool == "list": q = {"method": "tools/list", "params": {}}
        elif tool in first: q = {"method": "tools/call", "params": {"name": tool, "arguments": args or {}}}
        else: q = {"method": "tools/call", "params": {"name": "tool_call", "arguments": {"name": tool, "arguments": args or {}}}}
        hello = {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "control-nova", "version": "1.0"}}}
        r = self.cli("mcp", *(["--thread", thread] if thread else []), input=json.dumps(hello) + "\n" + json.dumps({"jsonrpc": "2.0", "id": 2, **q}) + "\n")
        lines = [l for l in r.stdout.splitlines() if l.strip()]
        if len(lines) < 2: raise Error(f"nova mcp answered {r.stdout!r} {r.stderr!r}")
        return json.loads(lines[-1])

    def git(self, dir, *args):
        r = subprocess.run([self.dir + "/bin/git", *args], cwd=dir, env=self.env(), capture_output=True, text=True)
        if r.returncode: raise Error(f"git {' '.join(args)}: {r.stderr}")
        return r.stdout.strip()

    def seed_repo(self, name="sample-repo"):
        d = f"{self.dir}/work/{name}"
        os.makedirs(d + "/src")
        self.git(d, "init", "-q", "-b", "main")
        for path, text in (("README.md", f"# {name}\n\nA repository to test with.\n"), ("notes.txt", "first line\n"), ("src/main.go", 'package main\n\nfunc main() {\n\tprintln("hello")\n}\n')):
            with open(f"{d}/{path}", "w") as f: f.write(text)
        self.git(d, "add", "-A")
        self.git(d, "commit", "-q", "-m", "Initial commit")
        return d

    def call(self, method, **params):
        """One call to the daemon as the app makes it, for what neither the app nor a tool offers."""
        port = self.state["port"]
        token = open(self.data + "/ipc-token").read().strip()
        with socket.create_connection(("127.0.0.1", port), timeout=20) as c:
            f = c.makefile("rb")
            c.sendall(f"GET /ws HTTP/1.1\r\nHost: 127.0.0.1\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer {token}\r\n\r\n".encode())
            if b" 101 " not in f.readline(): raise Error("the daemon refused the connection")
            while f.readline().strip(): pass
            d, k = json.dumps({"id": 1, "method": method, "params": params}).encode(), os.urandom(4)
            size = bytes([128 | len(d)]) if len(d) < 126 else b"\xfe" + struct.pack(">H", len(d))
            c.sendall(b"\x81" + size + k + bytes(b ^ k[i % 4] for i, b in enumerate(d)))
            text = b""
            while True:
                a, n = f.read(2)
                n = {126: lambda: struct.unpack(">H", f.read(2))[0], 127: lambda: struct.unpack(">Q", f.read(8))[0]}.get(n & 127, lambda: n & 127)()
                part = f.read(n)
                if a & 15 in (9, 10): continue
                text += part
                if not a & 128: continue
                r, text = json.loads(text), b""
                if r.get("id") != 1: continue
                if r.get("err"): raise Error(f"{method}: {r['err']}")
                return r.get("ok")

    def publish(self, dir, name="octo/alpha"):
        """Makes `dir` a clone of github.com/NAME, which is a folder of this run, with one pull request for the fake `gh`."""
        bare = f"{self.dir}/remotes/{name}.git"
        os.makedirs(bare)
        self.git(bare, "init", "-q", "--bare", "-b", "main")
        self.git(dir, "remote", "add", "origin", f"https://github.com/{name}.git")
        self.git(dir, "push", "-q", "-u", "origin", "main")
        self.git(dir, "checkout", "-q", "-b", "feature")
        with open(dir + "/notes.txt", "a") as f: f.write("from the feature branch\n")
        self.git(dir, "commit", "-q", "-am", "Add a line")
        self.git(dir, "push", "-q", "-u", "origin", "feature")
        head, diff = self.git(dir, "rev-parse", "HEAD"), self.git(dir, "diff", "main..feature") + "\n"
        self.git(dir, "checkout", "-q", "main")
        pull = {"number": 7, "title": "Add new line", "body": "Adds **one** line.", "state": "OPEN", "isDraft": False, "url": f"https://github.com/{name}/pull/7", "author": {"login": "octotester"}, "headRefName": "feature", "baseRefName": "main",
                "headRefOid": head, "mergeable": "MERGEABLE", "reviewDecision": "REVIEW_REQUIRED", "labels": [{"name": "bug"}], "reviewRequests": [], "additions": 1, "deletions": 0, "changedFiles": 1, "statusCheckRollup": [{"name": "build", "status": "COMPLETED", "conclusion": "SUCCESS", "detailsUrl": "https://ci/1"}],
                "reviews": [], "comments": [{"id": "IC_1", "author": {"login": "rev"}, "body": "First look", "createdAt": "2020-01-01T00:00:00Z"}], "checkList": [{"name": "build", "state": "SUCCESS", "bucket": "pass", "link": "https://ci/1"}], "createdAt": "2020-01-01T00:00:00Z", "updatedAt": "2020-01-02T00:00:00Z"}
        with open(self.dir + "/gh.json", "w") as f: json.dump({"repo": name, "diff": diff, "pulls": [pull], "repos": [], "search": [], "apiRepos": []}, f)

    def pulls(self):
        """The pull requests as the fake `gh` has them now."""
        return {p["number"]: p for p in json.load(open(self.dir + "/gh.json"))["pulls"]}

    def asked(self, what=None):
        """What the app asked of the Mac: links, notifications, panels, sounds."""
        try: lines = [json.loads(l) for l in open(self.dir + "/asked.jsonl") if l.strip()]
        except FileNotFoundError: return []
        return [l for l in lines if what is None or l["asked"] == what]

    def heard(self, tool="claude"):
        """What the fake CLI was sent."""
        try: return [json.loads(l) for l in open(f"{self.dir}/fakelog/{tool}.jsonl")]
        except FileNotFoundError: return []

    def open_gate(self, name): open(f"{self.dir}/gates/{name}", "w").close()
