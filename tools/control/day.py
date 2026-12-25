#!/usr/bin/env python3
"""A long working day in one app and one daemon, for before a release: what single journeys can't see.

    day.py [--rounds 6] [--threads 60] [--laps 10] [--rest 90] [--keep] [--json FILE]

Each round is some hours of work: turns side by side, cards while one types elsewhere, queue and steering,
forks, edits, a Captain with crew, subagents, long outputs, visuals, panes, terminals, tabs by the dozen, the
theme and the size changed. Half way the daemon is restarted in a turn, later the app. `--threads` older threads
with their messages are added each round, so that costs can be told by how much there is. Between the rounds it
measures the same things in the same place. At the end `--laps` go through the same screens again and add nothing:
what grows there is a leak. With `--rest` agents are ended after so many seconds without work instead of an hour,
and the day waits for that at its end. Runs off the screen on a machine of its own, as the journeys do. Exit code 1 when
something was wrong.
"""
import argparse, collections, ctypes, json, os, re, sqlite3, subprocess, sys, time, traceback
HERE = os.path.dirname(os.path.realpath(__file__))
sys.path.insert(0, HERE)
import journeys, run as runs, ui
sys.modules.setdefault("journeys_runner", journeys)
from features.long_chats import Line, told


# --- What a process uses ---

FIELDS = ("user system idle_wakeups wakeups pageins wired resident footprint start exit c_user c_system c_idle c_int c_pageins c_elapsed read written "
          "q0 q1 q2 q3 q4 q5 q6 billed serviced logical_writes peak instructions cycles").split()
_proc = ctypes.CDLL("/usr/lib/libproc.dylib")
_base = (ctypes.c_uint32 * 2)()
ctypes.CDLL(None).mach_timebase_info(_base)


def usage(pid):
    b = (ctypes.c_uint64 * 64)()
    if _proc.proc_pid_rusage(pid, 4, ctypes.byref(b)): raise runs.Error(f"process {pid} can't be measured")
    u = dict(zip(FIELDS, b[2:]))
    u["cpu"] = (u["user"] + u["system"]) * _base[0] / _base[1] / 1e6  # ms
    return u


def lsof(pid):
    """The process's open files by kind."""
    out = subprocess.run(["/usr/sbin/lsof", "-n", "-P", "-p", str(pid), "-F", "ftn"], capture_output=True, text=True).stdout
    kinds = collections.Counter(l[1:] for l in out.splitlines() if l.startswith("t"))
    return sum(kinds.values()), dict(kinds)


def threads(pid): return max(0, len(subprocess.run(["/bin/ps", "-M", "-p", str(pid)], capture_output=True, text=True).stdout.splitlines()) - 1)


def below(pid):
    """The processes that this one started, and those that they did."""
    all = [l.split(None, 2) for l in subprocess.run(["/bin/ps", "-axo", "pid=,ppid=,command="], capture_output=True, text=True).stdout.splitlines()]
    found, todo = [], [str(pid)]
    while todo:
        up = todo.pop()
        for p in all:
            if p[1] == up: found.append((int(p[0]), p[2])); todo.append(p[0])
    return found


MB = 1024 * 1024


class Day:
    def __init__(self, run, a):
        self.a, self.run, self.j = a, run, journeys.Journey(run)
        self.j.ui = run.ui
        self.n, self.known, self.rows, self.laps, self.costs, self.drafts, self.began = 0, {}, [], [], [], {}, time.time()

    @property
    def w(self): return self.j.ui

    def say(self, *words): print(f"[{time.time() - self.began:6.1f} s]", *words, flush=True)

    def tag(self):
        """A word that is in one thread only, and in all that is said there."""
        self.n += 1
        return f"K{self.n:03d}"

    # --- Steps ---

    def attempt(self, what, step, *args):
        """One step. If it breaks, that is noted, and the day goes on from Home."""
        before = len(self.j.results)
        try: return step(*args)
        except Exception as e:
            where = [x for x in traceback.extract_tb(e.__traceback__) if x.filename.endswith("day.py")][-1]
            self.j.check(what, False, f"{type(e).__name__} {e} (line {where.lineno}: {where.line})")
            if not runs.alive(self.run.state["gui_pid"], self.run.data): raise runs.Error("the app is gone:\n" + self.run.tail("gui.log", 30))
            for _ in range(3): self.w.key("Escape")
        finally:
            for r in self.j.results[before:]:
                if not r[1]: self.say("  WRONG:", r[0], "-", r[2][:300])

    def new(self, text, wait=True, tag=None):
        """A thread started from Home. Gives its tag and row."""
        tag = tag or self.tag()
        if not self.w.has("What should we build?") and "What should we build?" not in self.w.tree().text(): self.j.page("New thread")
        t = self.j.thread(f"{text} {tag}")
        self.known[tag] = t["id"]
        if wait: self.quiet(t["id"])
        return tag, t

    def quiet(self, id, status="completed", limit=20):
        end = time.time() + limit
        while True:
            r = self.run.sql("SELECT status FROM runs WHERE thread_id = ? ORDER BY rowid DESC LIMIT 1", id)
            if r and r[0]["status"] == status: return
            if time.time() > end: raise ui.Failed(f"the run of {id} is {r and r[0]['status']}, not {status}")
            time.sleep(0.05)

    def go(self, tag):
        """Opens a thread by its row in the sidebar, or with the palette when it is far down."""
        for _ in range(4):  # rows change places as other threads get busy
            rows = [n for n in self.w.settle().find("button:~" + tag) if n.x < 100 and 200 < n.y < self.w.tree().size[1] - 80]
            try:
                if rows: self.w.press(rows[0]); break
            except ui.Failed: pass
        if not rows:
            self.w.key("Cmd+K")
            self.w.type(tag)
            self.w.settle()
            # The first row would start a thread with what was typed.
            hit = next((n for n in self.w.tree().nodes if n.role in ("button", "item") and tag in n.label and n.x > 260 and n.y > 120 and not n.label.startswith(("Close ", "New thread: "))), None)
            if not hit: self.w.key("Escape"); raise ui.Failed(f"the palette doesn't find {tag}")
            self.w.press(hit)
        self.w.settle()

    def chat(self):
        """The words of the messages in the chat, from the top."""
        return [n.label for n in sorted(self.w.tree().nodes, key=lambda n: n.y) if n.role == "group" and n.label and re.search(r"\bK\d{3}\b", n.label)]

    def only(self, tag):
        """Nothing of another thread shows in this one's chat, composer or header."""
        seen = set()
        for n in self.w.settle().nodes:
            if n.x > 250 and n.y > 60 and n.role in ("group", "field", "text"): seen |= set(re.findall(r"\bK\d{3}\b", f"{n.label} {n.value}"))
        self.j.check(f"the chat of {tag} shows only what is its own", seen <= {tag}, f"also {sorted(seen - {tag})[:8]}")

    def composer(self): return self.w.one(self.j.COMPOSER)

    def typed(self): return next((n.value for n in self.w.tree().nodes if n.role == "field" and ("Ask anything" in n.label or "Steer the agent" in n.label)), "")

    # --- The parts of a day ---

    def side_by_side(self):
        """Three turns at once; their cards come while one writes somewhere else."""
        gate = f"g{self.n}"
        a, ta = self.new("[ask] Clean up", wait=False)
        b, tb = self.new("[clarify] Paint", wait=False)
        c, tc = self.new(f"[gate:{gate}] Long one", wait=False)
        d, td = self.new("Write here")
        self.w.press(self.j.COMPOSER)
        words = f"While others ask, this is written in {d}"
        for i in range(0, len(words), 6): self.w.type(words[i:i + 6]); time.sleep(0.03)
        self.w.settle()
        self.j.equal("what one writes while cards come stays whole", self.typed(), words)
        self.w.key("Enter")
        self.j.until("and is sent to its own thread", lambda: self.run.sql("SELECT 1 FROM messages WHERE thread_id = ? AND text = ?", td["id"], words))
        self.quiet(td["id"])
        self.go(a); self.only(a)
        self.w.press("button:Allow")
        self.quiet(ta["id"])
        self.go(b); self.only(b)
        self.w.press("button:Blue")
        if self.w.has("button:Confirm"): self.w.press("button:Confirm")
        self.quiet(tb["id"])
        self.run.open_gate(gate)
        self.quiet(tc["id"])
        self.go(c); self.only(c)
        self.j.check("the long one is finished in the chat", any("Passed." in x or "At gate" in x for x in [n.label for n in self.w.settle().nodes]))

    def steering(self):
        a, t = self.new("[until-steer] Start", wait=False)
        self.j.shows("Waiting for a steer.")
        self.j.say(f"Go on {a}")
        self.quiet(t["id"])
        self.j.say(f"[hang] Wait {a}")
        self.j.shows("Working on it")
        self.j.say(f"Later {a}")
        self.w.press("button:Stop")
        self.quiet(t["id"], "interrupted")
        self.j.shows("Queued follow-ups (1)")
        self.w.press("button:Send now")
        self.j.until("the queued message runs", lambda: self.run.sql("SELECT 1 FROM messages WHERE thread_id = ? AND text = ?", t["id"], f"Echo: Later {a}"))
        self.quiet(t["id"])
        said = [m["text"] for m in self.run.sql("SELECT text FROM messages WHERE thread_id = ? AND role = 'user' ORDER BY rowid", t["id"])]
        self.j.equal("each message is stored once", collections.Counter(said).most_common(1)[0][1], 1)
        self.only(a)

    def drafting(self):
        """Words left in several threads are there again, each in its own."""
        some = list(self.known)[-4:]
        for tag in some:
            self.go(tag)
            self.w.press(self.j.COMPOSER)
            self.w.key("Cmd+A"); self.w.key("Backspace")
            self.w.type(f"left in {tag}")
            self.drafts[tag] = f"left in {tag}"
        for tag in some + some[::-1]:
            self.go(tag)
            self.j.equal(f"the draft of {tag} is its own", self.typed(), self.drafts[tag])
        for tag in some:
            self.go(tag)
            self.w.press(self.j.COMPOSER)
            self.w.key("Cmd+A"); self.w.key("Backspace")
            self.drafts.pop(tag)

    def fork_and_edit(self):
        a, t = self.new("First words")
        self.j.say(f"Second words {a}")
        self.quiet(t["id"])
        known = {x["id"] for x in self.run.sql("SELECT id FROM threads")}
        self.w.press("button:Fork thread")
        self.j.until("the fork is stored", lambda: {x["id"] for x in self.run.sql("SELECT id FROM threads")} - known)
        self.w.settle()
        self.j.equal("the fork has the same messages", len(self.chat()), 4)
        self.j.say(f"In the fork {a}")
        fork = ({x["id"] for x in self.run.sql("SELECT id FROM threads")} - known).pop()
        self.quiet(fork)
        self.j.equal("the first thread doesn't get what is said in the fork", len(self.run.sql("SELECT 1 FROM messages WHERE thread_id = ?", t["id"])), 4)
        row = next(n for n in self.w.settle().nodes if n.role == "group" and n.label == f"In the fork {a}")
        self.w.move(*row.middle)
        self.w.press(min((n for n in self.w.settle().find("button:Edit") if n.y >= row.y), key=lambda n: n.y))
        self.w.fill("field:Message", f"Edited {a}")
        self.w.press("button:Save & Branch")
        self.j.shows(f"Echo: Edited {a}")
        self.quiet(fork)

    def captain(self):
        """A Captain with two of crew, who report to it."""
        if not getattr(self, "keeper", None):
            made = self.run.call("captain.create", title="Keeper", projectId=self.projects[0], providerId="claude", modelId="claude-sonnet-5-6", meta={"alias": "Keeper"})
            self.keeper = made.get("thread", made)["id"]
        self.w.settle()
        self.w.press(next(n for n in self.w.tree().find("button:~Keeper") if n.x < 100))
        tag = self.tag()
        self.j.say(f"Status {tag}")
        self.quiet(self.keeper)
        crew = []
        for i in range(2):
            got = self.run.mcp("crew_spawn", {"title": f"Crew {tag} {i}", "prompt": f"Work {tag} {i}", "provider_id": "claude", "model_id": "claude-sonnet-5-6", "worktree": "scratch"}, thread=self.keeper)
            text = got["result"]["content"][0]["text"]
            self.j.check("the Captain gets a crew member", not got["result"].get("isError"), text)
            crew += re.findall(r"thr_[0-9a-f-]{36}", text)[:1]
        for id in crew:
            if id != self.keeper: self.quiet(id)
        self.w.settle()
        self.j.check("the Captain's chat has its crew", self.w.has(f"~Crew {tag} 0"), self.w.tree().text()[-300:])
        time.sleep(0.3)
        self.settled(self.keeper)

    def settled(self, id, limit=20):
        """Waits until a thread's agent has nothing left to answer."""
        end = time.time() + limit
        while self.run.sql("SELECT 1 FROM runs WHERE thread_id = ? AND status IN ('starting', 'running')", id) and time.time() < end: time.sleep(0.1)

    def subagents(self):
        a, t = self.new("Parent")
        got = self.run.mcp("subagent_create", {"title": f"Helper {a}", "prompt": f"Help {a}", "provider_id": "claude", "model_id": "claude-sonnet-5-6"}, thread=t["id"])
        text = got["result"]["content"][0]["text"]
        self.j.check("a subagent starts", not got["result"].get("isError"), text)
        self.j.until("the parent shows it", lambda: self.w.has(f"~Helper {a}"))
        self.j.until("and it ends", lambda: not self.run.sql("SELECT 1 FROM runs WHERE status IN ('starting', 'running')"), limit=15)
        self.settled(t["id"])

    def outputs(self):
        """A log of 115 KB, loaded in full, and a chart of a year."""
        a, t = self.new("[tool] Read the log")
        self.w.press("button:~3 tool actions")
        self.w.press("button:Output Bash")
        self.w.press("button:Load full output")
        self.j.shows("=button:Load full output", gone=True, called="a long output is loaded in full")
        for _ in range(30): self.w.event(6, 0, 0, 1200 * 16)
        self.w.settle()
        for _ in range(30): self.w.event(6, 0, 0, -1200 * 16)
        self.w.settle()
        b, u = self.new("Chart")
        spec = {"version": 1, "root": {"type": "column", "children": [{"type": "chart", "chartKind": "bar", "title": f"Steps {b}", "categories": [f"Day {i}" for i in range(1, 366)], "height": 240, "series": [{"name": "Steps", "tone": "chart1", "values": [i % 90 + 10 for i in range(365)]}]}]}}
        got = self.run.mcp("show_visual", {"title": f"A year {b}", "spec": spec}, thread=u["id"])
        with open(self.run.dir + "/shown", "w") as f: json.dump(got["result"]["content"][0]["text"], f)
        self.j.say(f"[tool] Show it {b}")
        self.quiet(u["id"])
        os.unlink(self.run.dir + "/shown")
        self.j.shows(f"Steps {b}", called="the chart is in the chat")

    def panes(self, round):
        """Files, diffs and two terminals beside a chat of a project; one split off, then all closed."""
        self.j.page("New thread")
        self.w.settle()
        a, t = self.new("[tool] Change the notes")
        side = lambda name: next(n for n in self.w.settle().find("button:" + name) if n.y < 80)
        for name in ("Files", "Diffs"): self.w.press(side(name)); self.w.settle()
        self.w.press(side("Overview"))
        shells = len([p for p in below(self.run.state["daemon_pid"]) if p[1].strip() in ("/bin/sh", "-sh") or "sleep 600" in p[1]])
        self.w.press(next(n for n in self.w.tree().find("button:Shell")))
        self.j.shows("Connected", called="a shell starts")
        size = self.w.tree().size
        self.w.click(size[0] * 0.8, size[1] * 0.6)
        self.w.type("seq 1 20000; echo done")
        self.w.key("Enter")
        time.sleep(0.8)
        # A shell goes on after its tab is closed, and after its thread is deleted (264, for the user to decide). So it is ended first.
        self.w.type("sleep 600"); self.w.key("Enter"); time.sleep(0.3)
        self.w.key("Ctrl+C"); time.sleep(0.3)
        self.w.type("exit"); self.w.key("Enter")
        self.j.until("a shell that is told to exit leaves nothing behind", lambda: len([p for p in below(self.run.state["daemon_pid"]) if p[1].strip() in ("/bin/sh", "-sh") or "sleep 600" in p[1]]) <= shells, limit=6)
        strip = [n for n in self.w.settle().nodes if n.y < 80 and n.x > 600 and n.label.startswith("Close ")]
        tab = [n for n in strip if n.label == "Close Shell"]
        self.j.check("the terminal has its tab", tab, [n.label for n in strip])
        for n in tab: self.w.press(n)
        self.w.settle()
        self.only(a)

    def tabs(self, many=14):
        """Tabs by the dozen, opened and closed again."""
        names = ["Threads", "Issues", "Pull requests", "Automations", "Drive", "New thread"]
        start = len(self.closers())
        for i in range(many):
            self.w.key("Cmd+T")
            if i % 2: self.j.page(names[i % len(names)])
            else: self.go(list(self.known)[-1 - i // 2 % len(self.known)])
        for n in range(1, 9): self.w.key(f"Cmd+{n}")
        for _ in range(len(self.closers()) - max(start, 1)): self.w.key("Cmd+W")
        self.w.settle()
        self.j.equal("closed tabs are gone", len(self.closers()), max(start, 1))

    def closers(self): return [n for n in self.w.settle().nodes if n.label.startswith("Close ") and n.y < 30]

    def looks(self):
        """Light and dark, small and large, the sidebar away and back."""
        def theme(name):
            if self.w.has("button:Settings (⌘,)"): self.w.press("button:Settings (⌘,)")
            self.w.press("button:Appearance")
            self.w.press("button:" + name)
        size = self.w.tree().size
        theme("Light")
        for w, h in ((900, 620), (1100, 1000), (1800, 1100), size):
            self.resize(w, h)
            t = self.w.settle()
            self.j.equal(f"the window is {w:.0f} by {h:.0f}", t.size, (w, h))
            out = [n.line() for n in t.nodes if n.role == "button" and n.w > 0 and n.y < 60 and n.x + n.w > w + 1]
            self.j.check("nothing of the top lies beside it", not out, out[:4])
        theme("Dark")
        self.w.press("button:Back to Workspace")
        self.w.key("Cmd+B"); self.w.key("Cmd+B")

    def resize(self, w, h): self.w.event(2, 0, round(w * 16), round(h * 16))

    def pages(self):
        for name in ("Threads", "Issues", "Pull requests", "Automations", "Drive"):
            self.j.page(name)
            self.w.settle()
        for _ in range(3):
            self.w.key("Cmd+K"); self.w.type("K00"); self.w.settle(); self.w.key("Escape")
        self.w.settle()

    def older(self, count):
        """Threads from other days, 40 messages each, put into the database as if they had been had."""
        db = sqlite3.connect(self.run.data + "/nova.sqlite", timeout=20)
        db.row_factory = sqlite3.Row
        first = next(iter(self.known.values()))
        t = dict(db.execute("SELECT * FROM threads WHERE id = ?", (first,)).fetchone())
        two = [dict(r) for r in db.execute("SELECT * FROM messages WHERE thread_id = ? ORDER BY created_at, rowid LIMIT 2", (first,))]
        minute = 60 * 1000 * (1 if t["created_at"] < 10 ** 14 else 10 ** 6)
        have = db.execute("SELECT count(*) FROM threads").fetchone()[0]
        text = "Some **words** about `code` and a list:\n\n- one\n- two\n\n```go\nfunc main() {\n\tprintln(1)\n}\n```\n"
        def put(table, r): db.execute(f"INSERT INTO {table} ({', '.join(r)}) VALUES ({', '.join('?' * len(r))})", list(r.values()))
        for i in range(count):
            tag, id, at = self.tag(), f"thr_old_{have + i:05d}", t["created_at"] - (have + i) * 60 * minute
            r = {**t, "id": id, "title": f"Older {tag}", "created_at": at, "updated_at": at}
            for k in ("code", "worktree_path"):
                if r.get(k): r[k] = f"{r[k]}-{have + i}" if k == "code" else ""
            for k in r:
                if k.endswith("_at") and k not in ("created_at",) and r[k]: r[k] = at
            put("threads", r)
            for m in range(40):
                put("messages", {**two[m % 2], "id": f"{id}_{m}", "thread_id": id, "run_id": "", "parent_id": "", "version_group_id": f"{id}_{m}" if two[m % 2]["version_group_id"] else "", "text": f"{tag} question {m}" if m % 2 == 0 else f"{tag} answer {m}. {text}", "created_at": at + m * minute, "updated_at": at + m * minute})
        db.commit()
        db.close()

    # --- Outages ---

    def new_daemon(self):
        """The daemon goes in the middle of a turn and comes back; the app stays."""
        a, t = self.new("[hang] Interrupted", wait=False)
        self.j.shows("Working on it")
        self.run.stop_daemon()
        time.sleep(1)
        self.run.start_daemon()
        self.j.until("the turn is over in the database", lambda: self.run.sql("SELECT status FROM runs WHERE thread_id = ? ORDER BY rowid DESC", t["id"])[0]["status"] not in ("running", "starting"), limit=15)
        self.j.until("the app is connected again", lambda: not self.w.has("button:Stop") and self.answers(a, t), limit=30)
        self.only(a)

    def answers(self, tag, t):
        self.j.say(f"Again {tag}")
        end = time.time() + 6
        while time.time() < end:
            if self.run.sql("SELECT 1 FROM messages WHERE thread_id = ? AND text = ?", t["id"], f"Echo: Again {tag}"): return True
            time.sleep(0.1)
        return False

    def new_app(self):
        """Quits the app with a draft in it, and opens it again."""
        tag = list(self.known)[-1]
        self.go(tag)
        self.w.press(self.j.COMPOSER)
        self.run.stop_gui()
        self.j.check("nothing of the app is left", not [l for l in subprocess.run(["/bin/ps", "-axo", "command="], capture_output=True, text=True).stdout.splitlines() if self.run.state["driven"] in l and self.run.data in l])
        self.run.start_gui()
        self.j.ui = self.run.ui
        self.go(tag)
        self.only(tag)

    # --- Measuring ---

    def cost(self, what, pids, step, times):
        """What `times` of a step cost, each: CPU in ms and millions of instructions, by process."""
        before = [usage(p) for p in pids]
        for i in range(times): step(i)
        self.w.settle()
        after = [usage(p) for p in pids]
        return {k: round(v, 2) for k, v in (("app_ms", (after[0]["cpu"] - before[0]["cpu"]) / times), ("app_mi", (after[0]["instructions"] - before[0]["instructions"]) / times / 1e6),
                                            ("hub_ms", (after[1]["cpu"] - before[1]["cpu"]) / times), ("hub_mi", (after[1]["instructions"] - before[1]["instructions"]) / times / 1e6))}

    def measure(self, name):
        """The same place each time: one tab with the first thread, the pointer out of the way, nothing running."""
        self.settled(getattr(self, "keeper", ""))
        while len(self.closers()) > 1: self.w.key("Cmd+W")
        first = next(iter(self.known))
        self.go(first)
        self.w.settle()
        gui, hub = pids = self.run.state["gui_pid"], self.run.state["daemon_pid"]
        costs = {}
        self.w.press(self.j.COMPOSER)
        costs["a key typed"] = self.cost("key", pids, lambda i: (self.w.type("ab "[i % 3]), time.sleep(0.02)), 30)
        self.w.key("Cmd+A"); self.w.key("Backspace")
        box = self.w.tree().size
        self.w.move(box[0] * 0.35, box[1] * 0.4)
        costs["a step of the wheel"] = self.cost("wheel", pids, lambda i: (self.w.event(6, 0, 0, (-60 if i % 20 < 10 else 60) * 16), time.sleep(0.02)), 40)
        self.w.move(100, box[1] * 0.6)
        costs["a step in the sidebar"] = self.cost("sidebar", pids, lambda i: (self.w.event(6, 0, 0, (-60 if i % 20 < 10 else 60) * 16), time.sleep(0.02)), 40)
        some = [n for n in self.w.settle().nodes if n.role == "button" and n.x < 40 and n.w > 150 and 280 < n.y < box[1] - 90 and re.search(r"K\d{3}", n.label)][:4]
        # Without looking at the tree in between: that costs the app more than the switch itself.
        spots = [n.middle for n in some]
        if len(some) > 1: costs["another thread"] = self.cost("switch", pids, lambda i: (self.w.click(*spots[i % len(spots)]), time.sleep(0.6)), 8)
        self.go(first)
        rest = {}
        self.w.move(box[0] - 5, box[1] - 5)
        for mode, event in (("in front", 13), ("behind", 12)):
            self.w.event(event)
            time.sleep(1)
            a, t0 = [usage(p) for p in pids], time.time()
            time.sleep(4)
            b, s = [usage(p) for p in pids], time.time() - t0
            rest[mode] = {"app_cpu": round((b[0]["cpu"] - a[0]["cpu"]) / s / 10, 2), "app_wakeups": round((b[0]["wakeups"] - a[0]["wakeups"] + b[0]["idle_wakeups"] - a[0]["idle_wakeups"]) / s, 1),
                          "hub_cpu": round((b[1]["cpu"] - a[1]["cpu"]) / s / 10, 2), "hub_wakeups": round((b[1]["wakeups"] - a[1]["wakeups"]) / s, 1), "hub_writes_kb": round((b[1]["written"] - a[1]["written"]) / 1024 / s, 1)}
        self.w.event(13)
        calm = sum(self.w.tree().idle for _ in range(20))
        busy = self.run.sql("SELECT status, count(*) n FROM threads WHERE status NOT IN ('idle', 'error') AND archived = 0 GROUP BY status")
        db = self.run.sql("SELECT (SELECT count(*) FROM threads) t, (SELECT count(*) FROM messages) m")[0]
        r = {"when": name, "threads": db["t"], "messages": db["m"], "app_mb": round(b[0]["footprint"] / MB, 1), "app_peak": round(b[0]["peak"] / MB, 1), "hub_mb": round(b[1]["footprint"] / MB, 1), "hub_peak": round(b[1]["peak"] / MB, 1),
             "app_files": lsof(gui)[0], "hub_files": lsof(hub)[0], "app_threads": threads(gui), "hub_threads": threads(hub), "children": len(below(hub)), "calm": calm, "busy": {b["status"]: b["n"] for b in busy}, "rest": rest, "costs": costs}
        self.rows.append(r)
        self.say(f"{name}: {r['threads']} threads, {r['messages']} messages; app {r['app_mb']} MB (peak {r['app_peak']}), {r['app_threads']} threads, {r['app_files']} files; daemon {r['hub_mb']} MB (peak {r['hub_peak']}), {r['hub_threads']} threads, {r['hub_files']} files, {r['children']} processes below")
        self.say(f"   the window was still {calm} times of 20; threads that aren't idle: {r['busy'] or 'none'}")
        self.j.check("nothing works or moves once all is done", calm >= 15 and not busy, f"still {calm} of 20 times, {r['busy']}")
        self.say("   at rest:", "; ".join(f"{k}: app {v['app_cpu']} % and {v['app_wakeups']} wake-ups/s, daemon {v['hub_cpu']} % and {v['hub_wakeups']}/s, {v['hub_writes_kb']} KB/s written" for k, v in rest.items()))
        self.say("   each:", "; ".join(f"{k}: app {v['app_ms']} ms / {v['app_mi']} M, daemon {v['hub_ms']} ms / {v['hub_mi']} M" for k, v in costs.items()))
        return r

    def lap(self, i):
        """Through the same screens as before, adding nothing to the database."""
        tags = list(self.known)
        for tag in tags[:6]: self.go(tag)
        self.pages()
        self.tabs(8)
        self.looks()
        self.go(tags[0])
        self.w.settle()
        time.sleep(0.5)
        a, b = usage(self.run.state["gui_pid"]), usage(self.run.state["daemon_pid"])
        self.laps.append((round(a["footprint"] / MB, 1), round(b["footprint"] / MB, 1)))
        self.say(f"   lap {i + 1}: app {self.laps[-1][0]} MB, daemon {self.laps[-1][1]} MB")

    # --- The day ---

    def project(self, name):
        repo = self.run.seed_repo(name)
        self.projects.append(self.run.call("project.create", name=name, rootPath=repo)["id"])

    def whole(self):
        self.projects = []
        # A model thinks before its first tool. Without that the hub can't tell what the tool started from what the CLI did.
        told(self.j, f'''if (/"tool_use"/ && !$began++) {{ select(undef, undef, undef, 0.4); }}
if (/echo hello/ && -e "{self.run.dir}/shown") {{ s/"name":"Bash"/"name":"mcp__nova__show_visual"/; }}
if (/"content":"hello\\\\n"/) {{ my $f = -e "{self.run.dir}/shown" ? "{self.run.dir}/shown" : "{self.run.dir}/log"; open(F, $f); local $/; my $l = <F>; s/"content":"hello\\\\n"/"content":$l/; }}''')
        with open(self.run.dir + "/log", "w") as f: json.dump("".join(f"line {i:06d} of the log\n" for i in range(1, 5001)), f)
        for name in ("harbor", "orchard", "quarry"): self.project(name)
        self.new("Hello")
        self.measure("start")
        for r in range(self.a.rounds):
            self.say(f"round {r + 1}")
            for what, step in (("turns side by side", self.side_by_side), ("steering and the queue", self.steering), ("drafts", self.drafting), ("a fork and an edit", self.fork_and_edit), ("a Captain", self.captain),
                               ("subagents", self.subagents), ("long outputs", self.outputs), ("panes", lambda: self.panes(r)), ("tabs", self.tabs), ("theme and size", self.looks), ("the pages", self.pages)):
                self.attempt(what, step)
            if r == self.a.rounds // 2: self.attempt("the daemon restarted", self.new_daemon)
            self.attempt("older threads", self.older, self.a.threads)
            if r == self.a.rounds * 2 // 3: self.attempt("the app opened again", self.new_app)
            self.attempt("measuring", self.measure, f"after round {r + 1}")
        self.say("the same screens again")
        for i in range(self.a.laps): self.attempt("a lap", self.lap, i)
        if len(self.laps) > 5:
            for k, what in ((0, "app"), (1, "daemon")):
                a, b = self.laps[2][k], self.laps[-1][k]
                self.j.check(f"the {what} doesn't grow by going through the same screens", b - a < 4 * (len(self.laps) - 3), f"{a} MB after the third lap, {b} after the last, {len(self.laps)}")
        self.attempt("measuring", self.measure, "end")
        if self.a.rest: self.attempt("agents at rest", self.resting)

    def agents(self): return [c for _, c in below(self.run.state["daemon_pid"]) if "claude" in c]

    def resting(self):
        """An agent without work is ended after a while, and comes back with the next message."""
        before = len(self.agents())
        self.j.until("agents without work are ended", lambda: not self.agents(), limit=3 * self.a.rest + 30)
        self.say(f"   agents: {before} at the end of the day, {len(self.agents())} after a rest")

    def leftovers(self):
        """What is there after everything was quit."""
        self.run.stop_gui()
        left = [c for c in below(self.run.state["daemon_pid"])]
        self.j.check("with the app gone the daemon runs only the agents it keeps", not [c for _, c in left if "claude" not in c and "/usr/bin/perl" not in c], left[:8])
        kids = [p for p, _ in left]
        self.run.stop_daemon()
        time.sleep(1)
        self.j.check("the daemon takes all its processes along", not [p for p in kids if subprocess.run(["/bin/ps", "-p", str(p)], capture_output=True).returncode == 0])
        self.j.check("no temporary files are left", not os.listdir(self.run.dir + "/tmp"), os.listdir(self.run.dir + "/tmp")[:12])
        for log in ("gui.log", "daemon.log"):
            lines = [l for l in open(f"{self.run.dir}/{log}", errors="replace").read().splitlines() if l.strip() and "listening on" not in l and "daemon lock already held" not in l]  # the app starts a daemon too when ours is gone
            self.j.check(f"{log} has nothing to tell", not lines, f"{len(lines)} lines: " + " | ".join(l for l, _ in collections.Counter(re.sub(r"[0-9a-f]{8}-[0-9a-f-]{27}|\d+", "#", x) for x in lines).most_common(6)))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--rounds", type=int, default=6); p.add_argument("--threads", type=int, default=60); p.add_argument("--laps", type=int, default=10)
    p.add_argument("--rest", type=int, default=0); p.add_argument("--keep", action="store_true"); p.add_argument("--json")
    a = p.parse_args()
    if a.rest: os.environ["NOVA_AGENT_REST_MS"] = str(1000 * a.rest)
    r = runs.Run(f"nd-{time.strftime('%H%M%S')}")
    r.create(f"/tmp/nova-evidence/day-{time.strftime('%H%M%S')}")
    day = None
    try:
        r.start_daemon(); r.start_gui()
        day = Day(r, a)
        day.whole()
        day.leftovers()
    except (Exception, KeyboardInterrupt) as e:
        if day: day.j.check("the day comes to its end", False, traceback.format_exc()[-1500:])
        else: raise
    finally: r.cleanup(a.keep)
    bad = [x for x in day.j.results if not x[1]]
    print(f"\n{len(day.j.results) - len(bad)} of {len(day.j.results)} checks passed; pictures and logs in {r.state['evidence']}")
    for what, n in collections.Counter(re.sub(r"K\d{3}", "K", x[0]) for x in bad).items(): print(f"  WRONG {n}x {what}: " + next(x[2] for x in bad if re.sub(r'K\d{3}', 'K', x[0]) == what)[:500])
    if a.json: json.dump({"rows": day.rows, "laps": day.laps, "checks": day.j.results}, open(a.json, "w"), indent=1)
    return 1 if bad else 0


if __name__ == "__main__": sys.exit(main())
