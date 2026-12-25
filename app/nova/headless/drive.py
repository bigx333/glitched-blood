#!/usr/bin/env python3
"""Runs nova.headless against daemons of its own and checks what the window would show.

    drive.py HEADLESS NOVA [OTHER]        about half a minute; PART=local runs one part

NOVA (the port's or the original's `nova`) runs the local daemon and starts it again; OTHER, or NOVA
itself, runs the remote hub. Everything lives in a temporary directory, HOME too, and only processes
started here are stopped.
"""
import base64, json, os, shutil, signal, socket, struct, subprocess, sys, tempfile, threading, time

HEADLESS, NOVA = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2])
OTHER = os.path.abspath(sys.argv[3]) if len(sys.argv) > 3 else NOVA
TOP = os.path.realpath(tempfile.mkdtemp(prefix="nova-headless-", dir="/tmp"))
ENV = {"HOME": TOP + "/home", "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "TMPDIR": TOP + "/tmp", "NOVA_DISABLE_KEYCHAIN": "1", "LANG": "en_US.UTF-8"}
for d in ("home", "tmp", "a", "b", "p1", "p2"): os.makedirs(f"{TOP}/{d}", mode=0o700)
failures = []
daemons = {}


class Hub:
    """A plain client of a daemon."""
    def __init__(self, data):
        self.data, self.n, self.sock = data, 0, None

    def port(self): return json.load(open(self.data + "/daemon.json"))["port"]

    def connect(self):
        self.sock = socket.create_connection(("127.0.0.1", self.port()), timeout=20)
        token, self.buf = open(self.data + "/ipc-token").read().strip(), b""
        self.sock.sendall((f"GET /ws HTTP/1.1\r\nHost: 127.0.0.1\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\n"
                           f"Sec-WebSocket-Version: 13\r\nAuthorization: Bearer {token}\r\n\r\n").encode())
        while b"\r\n\r\n" not in self.buf: self.buf += self.sock.recv(4096)
        head, self.buf = self.buf.split(b"\r\n\r\n", 1)
        assert b" 101 " in head.split(b"\r\n")[0], head

    def need(self, n):
        while len(self.buf) < n:
            got = self.sock.recv(65536)
            if not got: raise ConnectionError("closed")
            self.buf += got
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def frame(self):
        data = b""
        while True:
            a, l = self.need(2)
            l &= 127
            if l == 126: l = struct.unpack(">H", self.need(2))[0]
            elif l == 127: l = struct.unpack(">Q", self.need(8))[0]
            part = self.need(l)
            if a & 15 in (9, 10): continue
            data += part
            if a & 128: return json.loads(data)

    def call(self, method, **params):
        if self.sock is None: self.connect()
        self.n += 1
        d, k = json.dumps({"id": self.n, "method": method, "params": params}).encode(), os.urandom(4)
        self.sock.sendall(b"\x81" + (bytes([128 | len(d)]) if len(d) < 126 else b"\xfe" + struct.pack(">H", len(d))) + k + bytes(c ^ k[i % 4] for i, c in enumerate(d)))
        while True:
            r = self.frame()
            if r.get("id") == self.n:
                if r.get("err"): raise RuntimeError(f"{method}: {r['err']}")
                return r.get("ok")


def healthy(data):
    try:
        pid = json.load(open(data + "/daemon.json"))["pid"]
        os.kill(pid, 0)
        socket.create_connection(("127.0.0.1", Hub(data).port()), timeout=1).close()
        return pid
    except (OSError, ValueError, KeyError): return 0


def daemon(program, data, port=0, *more):
    """Starts a daemon and waits until it answers."""
    log = open(f"{data}.log", "ab")
    p = subprocess.Popen([program, "daemon", "--data-dir", data, "--port", str(port), *more], env=ENV, stdout=log, stderr=log, stdin=subprocess.DEVNULL)
    daemons[p.pid] = p
    until("a daemon answers", lambda: healthy(data) == p.pid, 30)
    return p.pid


def stop(pid, how=signal.SIGKILL):
    os.kill(pid, how)
    if pid in daemons: daemons.pop(pid).wait()
    else:
        # One the window started stays listed until the window looks after it.
        while subprocess.run(["ps", "-o", "stat=", "-p", str(pid)], capture_output=True, text=True).stdout.strip()[:1] not in ("", "Z"): time.sleep(0.05)


class Window:
    """The headless window: commands in, answers out."""
    def __init__(self, data, *flags, **env):
        self.lines, self.more = [], threading.Condition()
        self.err = open(f"{TOP}/headless.err", "ab")
        self.p = subprocess.Popen([HEADLESS, "--program", NOVA, "--data-dir", data, "--port", "0", *flags], env={**ENV, **env}, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.err, text=True, bufsize=1)
        threading.Thread(target=self.read, daemon=True).start()

    def read(self):
        for line in self.p.stdout:
            with self.more:
                self.lines.append(json.loads(line))
                self.more.notify_all()
        with self.more:
            self.lines.append({"answer": "end"})
            self.more.notify_all()

    def tell(self, line): self.p.stdin.write(line + "\n")

    def answer(self, name, limit=30):
        end = time.time() + limit
        with self.more:
            while True:
                for i, l in enumerate(self.lines):
                    if l["answer"] == name: return self.lines.pop(i)
                if any(l["answer"] == "end" for l in self.lines): raise RuntimeError(f"the window ended before it answered {name}")
                if not self.more.wait(max(0, end - time.time())): raise TimeoutError(f"no answer to {name}")

    def ask(self, line, limit=30):
        self.tell(line)
        return self.answer(line.split()[0], limit)

    def state(self): return self.ask("state")

    def quit(self, limit=10):
        t = time.time()
        self.tell("quit")
        self.p.stdin.close()
        self.p.wait(limit)
        return time.time() - t


def until(what, test, limit=15):
    end, last = time.time() + limit, None
    while time.time() < end:
        try:
            last = test()
            if last: return last
        except (RuntimeError, OSError) as e: last = e
        time.sleep(0.05)
    raise TimeoutError(f"{what} (last: {str(last)[:600]})")


def check(what, test, limit=0):
    """One line of the report; with a limit, the test may need some time."""
    t = time.time()
    try: ok, why = (until(what, test, limit) if limit else test()), ""
    except Exception as e: ok, why = False, f"  {type(e).__name__}: {e}"
    print(f"{'ok  ' if ok else 'FAIL'} {what} ({time.time() - t:.2f} s){why}", flush=True)
    if not ok: failures.append(what)
    return ok


class Relay:
    """Stands between the window and a hub. Once told to, it cuts the window's next connection at its first call, and lets nobody in for a while."""
    def __init__(self, port):
        self.to, self.cut, self.closed_until = port, False, 0
        self.at = socket.create_server(("127.0.0.1", 0))
        self.port = self.at.getsockname()[1]
        threading.Thread(target=self.serve, daemon=True).start()

    def serve(self):
        while True:
            a, _ = self.at.accept()
            try:
                if time.time() < self.closed_until: a.close(); continue
                b = socket.create_connection(("127.0.0.1", self.to))
            except OSError: a.close(); continue
            threading.Thread(target=self.pass_on, args=(a, b, True), daemon=True).start()
            threading.Thread(target=self.pass_on, args=(b, a, False), daemon=True).start()

    def pass_on(self, a, b, from_window):
        is_link = False
        try:
            while data := a.recv(65536):
                if from_window and is_link and self.cut:
                    self.cut, self.closed_until = False, time.time() + 2
                    break
                is_link = is_link or data.startswith(b"GET /ws")
                b.sendall(data)
        except OSError: pass
        for x in (a, b):
            try: x.shutdown(socket.SHUT_RDWR)
            except OSError: pass


def free_port():
    with socket.create_server(("127.0.0.1", 0)) as s: return s.getsockname()[1]


def ids(rows): return {r["id"] for r in rows}


def settled(w):
    s = w.state()
    return s if s["connection"] == "connected" and s["streams"] > 0 and s["preferencesLoaded"] and s["waiting"] == 0 else None


def compare(w, hub, name):
    """The window holds what the hub answers to the same questions."""
    def same():
        s = settled(w)
        if not s: return None
        want = {"projects": ids(hub.call("project.list")["projects"]), "threads": ids(hub.call("thread.list")["threads"]), "captains": ids(hub.call("captain.list")["captains"]), "hosts": ids(hub.call("host.list")["hosts"])}
        got = {k: ids(s[k]) for k in want}
        if got != want: raise RuntimeError(f"wanted {want}, got {got}")
        c = s["counts"]
        for key, method, field in (("providers", "provider.list", "providers"), ("folders", "folder.list", "folders"), ("tags", "tag.list", "tags"), ("issues", "issue.list", "issues"), ("automations", "automation.list", "automations"), ("mcp", "mcp.list", "servers"), ("themes", "settings.themeList", "themes")):
            n = len(hub.call(method)[field] or [])
            if c[key] != n: raise RuntimeError(f"{key}: wanted {n}, got {c[key]}")
        return True
    check(f"{name}: the window shows what the hub has", same, 20)


def seed(hub, tag, dirs):
    projects = []
    for d in dirs:
        if not os.path.isdir(d + "/.git"):
            subprocess.run("git init -q && git config user.email a@b.c && git config user.name n && echo hi > readme && git add . && git commit -qm first", shell=True, cwd=d, env=ENV, check=True)
        projects.append(hub.call("project.create", rootPath=d, name=f"{tag} {os.path.basename(d)}")["id"])
    threads = [hub.call("thread.create", projectId=p, title=f"{tag} thread {i}", worktreeMode="checkout")["id"] for i, p in enumerate(projects * 2)]
    hub.call("tag.create", name=f"{tag}-tag", color="#ff0000")
    hub.call("folder.create", name=f"{tag} folder")
    return projects, threads


def begin():
    A = Hub(TOP + "/a")
    pid = daemon(NOVA, A.data)
    return A, pid, *seed(A, "A", [TOP + "/p1", TOP + "/p2"])


def begin_remote():
    secret, B = TOP + "/token", Hub(TOP + "/b")
    open(secret, "w").write("remote-secret-token-0123456789abcdef")
    os.chmod(secret, 0o600)
    pid = daemon(OTHER, B.data, 0, "--remote-token-file", secret)
    seed(B, "B", [TOP + "/p1"])
    return B, pid, B.port(), f"http://127.0.0.1:{B.port()}", secret


def local():
    """One hub: reading it, its events, and its daemon dying."""
    A, first, projects, threads = begin()

    w = Window(A.data)
    check("connects to the daemon that runs", lambda: settled(w), 20)
    compare(w, A, "start")
    check("the daemon was left running", lambda: healthy(A.data) == first)

    # Events
    new = A.call("thread.create", projectId=projects[0], title="made elsewhere", worktreeMode="checkout")["id"]
    check("a new thread shows", lambda: new in ids(w.state()["threads"]), 5)
    A.call("thread.update", id=new, title="renamed elsewhere")
    check("its new name shows", lambda: any(t["title"] == "renamed elsewhere" for t in w.state()["threads"]), 5)
    A.call("thread.archive", id=new, value=True)
    check("it goes once archived", lambda: new not in ids(w.state()["threads"]), 5)
    A.call("folder.create", name="another")
    check("a new folder shows", lambda: w.state()["counts"]["folders"] == 2, 5)
    w.tell("open " + threads[0])
    check("a thread opens", lambda: w.state()["page"].endswith(threads[0]), 5)
    w.tell("prefs " + "Ada")
    check("a preference is saved", lambda: A.call("settings.get")["userName"] == "Ada", 5)
    A.call("settings.update", patch={"userName": "Grace"})
    check("a preference changed elsewhere shows", lambda: w.state()["preferences"]["userName"] == "Grace", 5)
    w.tell("link nova://settings/models")
    check("a link opens its page", lambda: "Settings" in w.state()["page"], 5)

    # Files
    r = w.ask("upload 0 notes.txt 300000")
    sent = r["host"]["id"]
    check("a file is sent to the hub", lambda: r["ok"] and sent and r["host"]["status"] == "300000" or print(r))
    r = w.ask(f"fetch 0 {sent}")
    check("and read again", lambda: r["ok"] and r["host"]["id"] == "300000" and r["host"]["status"] == "true" or print(r))
    r = w.ask("fetch 0 att_nothing")
    check("a file that is gone says so", lambda: not r["ok"] and r["error"].startswith("not_found") or print(r))
    r = w.ask("artifact 0 " + threads[0] + " " + "0" * 64)
    check("so does an artifact", lambda: not r["ok"] and r["error"].startswith("not_found") or print(r))
    r = w.ask(f"fetch 7 {sent}")
    check("a file of another hub isn't asked of this one", lambda: not r["ok"] and r["error"] == "backend unavailable" or print(r))

    # The daemon ends, as at an update
    stop(first, signal.SIGTERM)
    check("the lost link shows", lambda: w.state()["connection"] != "connected", 10)
    check("a new daemon is started and connected", lambda: (settled(w) or {}).get("streams", 0) >= 2, 40)
    second = healthy(A.data)
    check("it is another process", lambda: second not in (0, first))
    A.sock = None
    late = A.call("thread.create", projectId=projects[0], title="after the restart", worktreeMode="checkout")["id"]
    check("its events arrive", lambda: late in ids(w.state()["threads"]), 5)
    compare(w, A, "after the restart")

    # It dies and leaves its files: as in the original, the window waits for one that somebody starts.
    stop(second)
    check("the lost link shows again", lambda: w.state()["connection"] != "connected", 10)
    second = daemon(NOVA, A.data)
    A.sock = None
    check("a daemon started by hand is found", lambda: (settled(w) or {}).get("streams", 0) >= 3, 40)
    compare(w, A, "after the crash")

    check("quits at once", lambda: w.quit() < 3)
    check("the local daemon goes on", lambda: healthy(A.data) == second)


class Shell:
    """A terminal as a pane has it: it takes each output before the next one comes."""
    def __init__(self, w, epoch, thread, session="-", root="-"):
        self.w, self.text, self.takes, self.biggest = w, "", 0, 0
        self.r = w.ask(f"shell {epoch} {thread} {session} {root}")
        self.id, self.session = self.r["host"]["id"], self.r["host"]["title"]

    def tell(self, line): self.w.tell(line.replace("ID", self.id))
    def take(self, limit=10):
        self.tell("took ID")
        a = self.w.answer("output", limit)
        assert a["host"]["id"] == self.id
        self.text, self.takes, self.biggest = self.text + a["host"]["title"], self.takes + 1, max(self.biggest, int(a["host"]["status"]))

    def until(self, what, limit=15):
        end = time.time() + limit
        while what not in self.text:
            try:
                if time.time() < end: self.take(max(0.1, end - time.time())); continue
            except TimeoutError: pass
            raise TimeoutError(f"no {what!r} after {self.takes} outputs of {len(self.text)} characters, ending with {self.text[-300:]!r}")
        return True


def shells():
    """Terminals: typing, order, floods, going back to one, and how they end."""
    A, first, projects, threads = begin()
    w = Window(A.data)
    until("connected", lambda: settled(w), 20)
    s = Shell(w, 0, threads[0], root=TOP + "/p1")
    check("a shell opens", lambda: s.r["ok"] and s.session or print(s.r))
    time.sleep(0.7)
    check("nothing comes before the window is ready", lambda: not any(l["answer"] == "output" for l in w.lines))
    s.tell("type ID echo_$((40+2))-$PWD|")
    check("it runs in the thread's folder", lambda: s.until(f"42-{TOP}/p1"))
    for c in "echo_abcdefghijklmnopqrstuvwxyz0123456789": s.tell("type ID " + c)
    s.tell("type ID |")
    check("keys arrive in order", lambda: s.until("\nabcdefghijklmnopqrstuvwxyz0123456789"))
    s.tell("size ID 77 21")
    s.tell("type ID stty_size|")
    check("a new size arrives, before what is typed after it", lambda: s.until("21 77"))
    s.tell("type ID seq_1_200000;echo_do''ne|")
    s.takes, t = 0, time.time()
    check("a flood comes through whole", lambda: s.until("\ndone", 40) and "\n199999\r\n200000\r\n" in s.text)
    print(f"     1.5 MB in {time.time() - t:.2f} s, {s.takes} outputs, the biggest {s.biggest} bytes")
    s.tell("type ID MARK=kept|")
    s.tell("hangup ID")
    time.sleep(0.5)
    check("closing says nothing", lambda: not any(l["answer"] in ("ended", "output") for l in w.lines))
    s.tell("type ID echo_lost|")
    s.tell("took ID")
    s.tell("hangup ID")
    b = Shell(w, 0, threads[0], s.session)
    check("the same shell is there again", lambda: b.r["ok"] and b.session == s.session and b.id != s.id)
    b.tell("type ID echo_$MARK-$MARK|")
    check("with what was typed before closing", lambda: b.until("kept-kept") and "lost" not in b.text)
    # Leaving and coming back in the middle of a word, faster than anyone could
    b.tell("type ID cat>keys.txt|")
    time.sleep(0.5)
    typed = "".join(chr(97 + i % 26) for i in range(1200))
    for i in range(0, 1200, 60):
        for c in typed[i:i + 60]: b.tell("type ID " + c)
        b.tell("type ID |")
        b.tell("hangup ID")
        b = Shell(w, 0, threads[0], b.session)
    b.tell("type ID end|\x04")
    check("what was typed before leaving comes before what is typed after coming back", lambda: open(TOP + "/p1/keys.txt").read() == "".join(typed[i:i + 60] + "\n" for i in range(0, 1200, 60)) + "end\n", 5)
    try:
        while True: b.take(0.5)
    except TimeoutError: b.tell("took ID")
    n = Shell(w, 0, threads[0], "term_gone", TOP + "/p2")
    check("a shell that is gone gives way to a new one", lambda: n.r["ok"] and n.session not in ("", "term_gone") or print(n.r))
    n.tell("type ID exit_7|")

    def ended():
        while True:
            try: n.take(1)
            except TimeoutError: break
        return True
    check("its end comes with the code", lambda: ended() and w.answer("ended", 5)["host"] == {"id": n.id, "title": "", "status": "7", "host": ""})
    r = w.ask(f"shell 5 {threads[0]}")
    check("a shell of another hub isn't opened here", lambda: not r["ok"] and r["error"] == "backend unavailable")
    stop(first)
    check("a broken link ends a shell, and says why", lambda: any(w.answer("ended", 15)["error"] for _ in [0]))
    check("quits at once with a shell open", lambda: w.quit() < 3)


def remote():
    """Another hub: adding it, its events, its link breaking, and going back."""
    A, second, projects, _ = begin()
    B, remote, port, at, secret = begin_remote()
    w = Window(A.data)
    until("connected", lambda: settled(w), 20)
    r = w.ask(f"check {at} {open(secret).read()}")
    check("a hub can be checked", lambda: r["ok"] and r["hub"]["address"] == at and len(w.state()["hubs"]) == 1)
    r = w.ask(f"add {at} wrong-token B")
    check("a wrong token is refused", lambda: not r["ok"] and "401" in r["error"] or print(r))
    check("and nothing changed", lambda: w.state()["hub"] == "local" and w.state()["epoch"] == 0)
    r = w.ask(f"add {at} {open(secret).read()} B")
    hub_b = r["hub"]["id"]
    check("a hub is added and shown", lambda: r["ok"] and w.state()["hub"] == hub_b and w.state()["epoch"] == 1 or print(r))
    compare(w, B, "remote hub")
    A.call("thread.create", projectId=projects[0], title="on the hidden hub", worktreeMode="checkout")
    time.sleep(0.5)
    compare(w, B, "events of the hub before don't show")
    made = B.call("folder.create", name="on B")["id"]
    check("events of the remote hub arrive", lambda: made and w.state()["counts"]["folders"] == 2, 5)

    # The remote hub goes away and comes back with more
    stop(remote)
    check("its lost link shows", lambda: w.state()["connection"] != "connected", 10)
    remote = daemon(OTHER, B.data, port, "--remote-token-file", secret)
    B.sock = None
    B.call("folder.create", name="while away")
    check("it is connected again and read again", lambda: (settled(w) or {"counts": {}})["counts"].get("folders") == 3, 40)
    check("the local daemon wasn't touched", lambda: healthy(A.data) == second)

    r = w.ask("switch local")
    check("switches back", lambda: r["ok"] and w.state()["hub"] == "local" and w.state()["epoch"] == 2 or print(r))
    compare(w, A, "local again")
    # The link breaks when the hub has answered but nothing was read yet
    relay = Relay(port)
    r = w.ask(f"add http://127.0.0.1:{relay.port} {open(secret).read()} Relayed")
    check("a hub behind a relay is added", lambda: r["ok"] or print(r))
    w.ask("switch local")
    relay.cut = True
    r = w.ask(f"switch {r['hub']['id']}")
    check("the relay cut the link", lambda: r["ok"] and not relay.cut or print(r))
    compare(w, B, "a link that broke at once")
    w.ask("switch local")
    r = w.ask("switch nowhere")
    check("an unknown hub is refused", lambda: not r["ok"] and "not found" in r["error"] and w.state()["hub"] == "local")

    w.quit()


def pairing():
    """Pairing, joining, machines, and what is remembered between starts."""
    A, _, _, _ = begin()
    B, _, _, at, secret = begin_remote()
    w = Window(A.data)
    until("connected", lambda: settled(w), 20)
    hub_b = w.ask(f"add {at} {open(secret).read()} B")["hub"]["id"]
    code = B.call("host.pairCreate")["code"]
    r = w.ask(f"pair {at} {code} Paired")
    check("pairs with a code; the same hub stays one", lambda: r["ok"] and r["hub"]["id"] == hub_b and len(w.state()["hubs"]) == 2 or print(r))
    compare(w, B, "paired hub")
    code = B.call("host.pairCreate")["code"]
    r = w.ask(f"pair {at} {code}")
    check("pairing again without a name keeps the name", lambda: r["ok"] and r["hub"]["id"] == hub_b and r["hub"]["name"] == "Paired" or print(r))
    r = w.ask(f"pair {at} {code} Again")
    check("a code works once", lambda: not r["ok"] or print(r))
    # Joining for real needs an address others reach, which would open a port on the network.
    r = w.ask(f"join 127.0.0.1:{free_port()}", 60)
    check("this machine can't join under an address only it reaches", lambda: not r["ok"] and "loopback address" in r["error"] or print(r))
    w.ask("switch local")
    until("connected", lambda: settled(w), 20)
    r = w.ask(f"peer {at} {open(secret).read()} B")
    check("a hub becomes a machine of the active one", lambda: r["ok"] and at in [h.get("httpUrl") for h in A.call("host.list")["hosts"]] or print(r, w.state()["toasts"]))
    w.ask("wake")
    check("waking keeps the link", lambda: settled(w), 5)

    # Quitting and starting again
    w.ask(f"switch {hub_b}")
    w.quit()
    w = Window(A.data)
    check("starts on the hub used last", lambda: (settled(w) or {}).get("hub") == hub_b, 20)
    r = w.ask(f"remove {hub_b}")
    check("a removed hub gives way to the local one", lambda: r["ok"] and w.state()["hub"] == "local" and len(w.state()["hubs"]) == 1, 20)
    compare(w, A, "after removing")
    cache = os.path.join(A.data, "client-models-cache.json")
    check("and nothing is remembered of its agents' accounts", lambda: not os.path.exists(cache) or hub_b not in open(cache).read())
    w.quit()


def starting():
    """The hub given at the start, and daemons started and stopped by the window."""
    A, _, _, _ = begin()
    B, _, _, at, secret = begin_remote()
    w = Window(A.data, "--hub", at, "--hub-token-env", "MINE", MINE=open(secret).read())
    check("--hub shows a hub without saving it", lambda: (settled(w) or {}).get("hub") == "adhoc-remote" and len(w.state()["hubs"]) == 2, 20)
    compare(w, B, "unsaved hub")
    w.quit()
    w = Window(A.data, "--hub", at)
    check("without a token it says so", lambda: w.state()["connection"] == "disconnected" and "token not configured" in w.state()["error"], 10)
    w.quit()

    # Saved hubs, and one that isn't the hub used last
    w = Window(A.data)
    until("connected", lambda: settled(w), 20)
    hub_b = w.ask(f"add {at} {open(secret).read()} B")["hub"]["id"]
    w.ask("switch local")
    w.quit()
    w = Window(A.data, "--hub", "B")
    check("--hub shows a saved hub by its name", lambda: (settled(w) or {}).get("hub") == hub_b, 20)
    check("and only that one is active", lambda: [h["id"] for h in w.state()["hubs"] if h["active"]] == [hub_b] or print(w.state()["hubs"]))
    w.quit()
    w = Window(A.data)
    check("the next start is on the hub used last again", lambda: (settled(w) or {}).get("hub") == "local", 20)
    w.ask(f"switch {hub_b}")
    w.quit()
    w = Window(A.data, "--hub", "local")
    check("--hub local shows this Mac", lambda: (settled(w) or {}).get("hub") == "local", 20)
    epoch = w.state()["epoch"]
    r = w.ask(f"remove {hub_b}")
    check("removing the hub used last leaves the one shown alone", lambda: r["ok"] and w.state()["epoch"] == epoch and len(w.state()["hubs"]) == 1 or print(r, w.state()["epoch"]))
    w.quit()
    for _ in range(2):
        w = Window(A.data, "--hub", at, "--hub-pair", B.call("host.pairCreate")["code"])
        until("connected", lambda: settled(w), 20)
        paired = w.state()["hubs"]
        w.quit()
    check("--hub-pair with a hub that is saved doesn't save it twice", lambda: len(paired) == 2 or print(paired))

    # A hub that is away at the start
    away = B.port()
    stop(healthy(B.data))
    w = Window(A.data)
    check("a hub that is away says so", lambda: w.state()["connection"] == "disconnected" and w.state()["error"], 20)
    daemon(OTHER, B.data, away, "--remote-token-file", secret)
    B.sock = None
    w.ask("wake")
    check("coming back to the window finds it once it is there", lambda: settled(w), 10)
    compare(w, B, "a hub that was away")
    w.quit()

    # A hub that takes connections but never answers
    dead = socket.create_server(("127.0.0.1", 0))
    w = Window(A.data, "--hub", f"http://127.0.0.1:{dead.getsockname()[1]}", "--hub-token-env", "MINE", MINE="x")
    time.sleep(1)
    check("quits while a hub doesn't answer", lambda: w.quit(20) < 3)
    dead.close()

    pid = healthy(A.data)
    stop(pid, signal.SIGTERM)
    w = Window(A.data, NOVA_STOP_DAEMON_ON_QUIT="1")
    check("starts a daemon when none runs", lambda: settled(w), 30)
    w.quit()
    check("NOVA_STOP_DAEMON_ON_QUIT stops it", lambda: healthy(A.data) == 0, 10)


def main():
    PARTS = {"local": local, "shells": shells, "remote": remote, "pairing": pairing, "starting": starting}
    part = os.environ.get("PART")
    if not part:
        # Each part has daemons and a directory of its own, so they run side by side.
        shutil.rmtree(TOP)
        running = {name: subprocess.Popen([sys.executable, *sys.argv], env={**os.environ, "PART": name}, stdout=subprocess.PIPE, text=True) for name in PARTS}
        for name, p in running.items(): print(f"--- {name}: {PARTS[name].__doc__}\n{p.communicate()[0]}", end="")
        sys.exit(any(p.returncode for p in running.values()))
    try: PARTS[part]()
    finally:
        for d in ("a", "b"):
            pid = healthy(f"{TOP}/{d}")
            if pid: stop(pid)
        for p in list(daemons.values()): p.kill(); p.wait()
        if failures: print(f"{len(failures)} failed; see {TOP}")
        else: shutil.rmtree(TOP)
    sys.exit(1 if failures else 0)


if __name__ == "__main__": main()
