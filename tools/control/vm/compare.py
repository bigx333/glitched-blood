#!/usr/bin/env python3
"""Compares what bundles, or themes, cost in the VM: the CPU of the app, the daemon and the window server, and how evenly
the display's picture changes. What it looks at (--only):
  rest     a thread at rest
  tool     one whose agent runs a command (spinners)
  begun    one whose agent has begun to answer, scrolling in that, and Home meanwhile
  home     Home in front
  thinks   a thread whose agent says nothing yet
  talks    one whose answer comes in, 400 characters a second
  long     both of these after 80 messages, half of them long
  threads  the Threads page while three agents work

    tools/control/vm/alone.sh tools/control/vm/compare.py OLD.app NEW.app [NEW.app@THEME ...] --fakes FILE [--runs 4]
        [--seconds 15] [--only rest,tool,begun,home] [--sample 0]

A bundle with @THEME gets that theme in Settings first. The bundles take turns (1 2 3, 3 2 1, ...), each time with an empty
home, so that what changes in the VM meanwhile meets all. Run it with alone.sh: a build beside it would be measured too.
--sample SECONDS also has `sample` look at the app in each state, beside the pictures; the CPU is measured before that."""
import json, os, statistics, subprocess, sys, time
sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import vm as machine
from vm import AREA, BUSY, TALK, App, Missing, hand, ready, run, vm
from start import tool

MEASURE = """import ctypes, json, subprocess, sys, time
secs, pids = float(sys.argv[1]), sys.argv[2:]
def used():
    t = {}
    for l in subprocess.run(["ps", "-o", "pid=,time=", "-p", ",".join(pids)], capture_output=True, text=True).stdout.splitlines():
        p, c = l.split(); m, s = c.rsplit(":", 1); t[p] = sum(int(x) * 60 ** i for i, x in enumerate(reversed(m.split(":")), 1)) + float(s)
    return time.monotonic(), t
def memory(pid):
    r = (ctypes.c_uint64 * 40)()
    return None if ctypes.CDLL(None).proc_pid_rusage(int(pid), 4, r) else round(r[9] / 1048576, 1)
a = used(); time.sleep(secs); b = used()
print(json.dumps([round(100 * (b[1][p] - a[1][p]) / (b[0] - a[0]), 2) if p in a[1] and p in b[1] else None for p in pids] + [memory(pids[0])]))
"""


def cpu(a, seconds):
    """Per cent of a core that the app, the daemon and the window server take, and the app's memory in MB."""
    daemon = json.loads(run("cat home/.nova-blood/daemon.json") or "{}").get("pid", 0)
    server = run("pgrep -x WindowServer").split()[0]
    return json.loads(run(f"python3 measure.py {seconds} {a.pid} {daemon} {server}"))


def settled(limit=300):
    """Waits until the VM, which works for minutes after its start, has been idle for two looks running."""
    end, calm = time.time() + limit, 0
    while time.time() < end and calm < 2:
        idle = int(run("iostat -n 0 -c 2 -w 2 | tail -1").split()[2])
        calm = calm + 1 if idle >= 85 else 0
    return calm == 2


def pace(seconds, meanwhile=""):
    """Pictures a second, and the share of gaps that are longer than one refresh of 60 Hz, and than two."""
    for _ in range(3):  # Now and then the VM's stream gives nothing at all.
        out = json.loads(run((f"({meanwhile}) > /dev/null 2>&1 & " if meanwhile else "") + f"./pace {seconds}; wait"))
        if out["pictures"]: break
    else: return {}
    g = out["gaps"]
    return {"pictures a second": out["pictures"] / out["seconds"], "gaps over 25 ms, %": 100 * sum(x > 25 for x in g) / max(len(g), 1), "longest gap, ms": max(g, default=0)}


# Puts 80 messages before those of the thread "Hello project", while neither app nor daemon runs.
LONG = r"""import sqlite3
db = sqlite3.connect("home/.nova-blood/nova.sqlite"); db.row_factory = sqlite3.Row
id = db.execute("SELECT id FROM threads WHERE title LIKE 'Hello project%'").fetchone()[0]
two = [dict(r) for r in db.execute("SELECT * FROM messages WHERE thread_id = ? ORDER BY created_at, rowid LIMIT 2", (id,))]
at = two[0]["created_at"]; minute = 60 * 1000 * (1 if at < 10 ** 14 else 10 ** 6)
text = "Some **words** about `code`, and what follows from them for the rest of the file, in a sentence that takes more than a line.\n\n- one thing\n- another, with `names` in it\n\n```go\nfunc main() {\n\tprintln(1)\n}\n```\n\n"
for m in range(80):
    r = {**two[m % 2], "id": f"{id}_{m}", "run_id": "", "parent_id": "", "text": f"Question {m}" if m % 2 == 0 else f"Answer {m}. " + text * 4, "created_at": at - (80 - m) * minute, "updated_at": at - (80 - m) * minute}
    if r.get("version_group_id"): r["version_group_id"] = r["id"]
    db.execute(f"INSERT INTO messages ({', '.join(r)}) VALUES ({', '.join('?' * len(r))})", list(r.values()))
db.commit()
"""


def one(a, seconds, theme, only, sample=0):
    got = {}

    def state(name, moves=True):
        time.sleep(4)
        for what, v in zip(("app, % of a core", "daemon, % of a core", "window server, % of a core", "app, MB"), cpu(a, seconds)): got[name, what] = v
        if moves:
            for k, v in pace(6).items(): got[name, k] = v
        if sample:
            file = name.replace(" ", "-").replace(",", "") + ".txt"
            run(f"sudo -n sample {a.pid} {sample} 1 -mayDie -file {file} > /dev/null 2>&1; sudo -n chmod 644 {file}")
            vm("get", AREA, file, f"{a.pictures}/{a.name}-{file}")

    def talks(what, name, picture):
        """A turn that says nothing, or does without end."""
        run(f"echo {what} > talk")
        a.send("[hang] Go on")
        if what == "text": a.one("The parser reads", role="", limit=15)
        else: a.one("Stop", exact=True, limit=15)
        state(name)
        a.shot(picture)
        a.click("Stop", exact=True)
        time.sleep(3)

    def home():
        a.key("Cmd+N")
        a.one("What should we build?", role="")

    run("mkdir -p kept; ln -sf $PWD/fakes kept/claude; rm bin/claude; cat > bin/claude; chmod +x bin/claude", stdin=BUSY)
    if theme:
        a.theme(theme)
        time.sleep(2)
        a.click("Back to Workspace")
    a.project()
    a.send("Lines: " + "a long line of words that wraps " * 60)
    a.one("Echo: Lines", role="", limit=15)
    time.sleep(6)  # The notification
    if "rest" in only: state("a thread at rest", moves=False)
    if "tool" in only:
        run("touch busy")
        a.send("[hang] Test it")
        time.sleep(3)
        state("an agent that runs a tool")
        a.shot("runs")
        a.click("Stop", exact=True)
        time.sleep(2)
        run("rm busy")
    if "begun" in only:
        a.send("[hang] Work on")
        a.one("Working on it", role="", limit=15)
        state("an agent that has begun")
        wheel = "for i in 1 2 3 4 5; do ~/hand scroll 500 400 -400; ~/hand scroll 500 400 400; done"
        for k, v in pace(3, wheel).items(): got["scrolling beside it", k] = v
        a.shot("working")
        home()
        state("Home in front, an agent works")
        a.click("Hello project", where=lambda n: n.x < 220)
        a.click("Stop", exact=True)
    if {"thinks", "talks", "long", "threads"} & set(only):
        # Those that hang now do as `talk` says. A thread's own process may still run, so it starts anew.
        run("cat > bin/claude; chmod +x bin/claude", stdin=TALK)
        a.stop()
        a.start()
        a.click("Hello project", where=lambda n: n.x < 220)
        if "thinks" in only: talks("nothing", "an agent that says nothing yet", "thinks")
        if "talks" in only: talks("text", "an answer that comes in", "talks")
    if "long" in only:
        a.stop()
        run("python3 -", stdin=LONG)
        a.start()
        a.click("Hello project", where=lambda n: n.x < 220)
        talks("nothing", "a long chat, says nothing yet", "long-thinks")
        talks("text", "a long chat, an answer comes in", "long-talks")
    if "threads" in only:
        run("echo nothing > talk")
        for n in ("One", "Two", "Three"):
            home()
            a.send(f"[hang] {n}")
            a.one("Stop", exact=True, limit=15)
        a.click("Threads", exact=True, where=lambda n: n.x < 220)
        time.sleep(2)
        state("the Threads page, three agents work")
        a.shot("threads")
    if "home" in only:
        home()
        time.sleep(6)
        state("Home in front")
        a.shot("home")
    return got


def main():
    args = sys.argv[1:]
    opt = {"--fakes": "", "--runs": "4", "--seconds": "15", "--only": "rest,tool,begun,home", "--sample": "0"}
    sides = []
    while args:
        x = args.pop(0)
        if x in opt: opt[x] = args.pop(0)
        else:
            path, _, theme = x.partition("@")
            sides.append((os.path.realpath(path), theme))
    if len(sides) < (1 if int(opt["--sample"]) else 2): print(__doc__); return 2
    pictures = f"/tmp/nova-port/control/compare-{time.strftime('%H%M%S')}"
    os.makedirs(pictures)
    print("pictures and numbers:", pictures, flush=True)
    for i, (path, theme) in enumerate(sides, 1): print(f"{i}: {path} {theme}", flush=True)
    subprocess.run([machine.ROOT + "/tools/vm.sh", "take", AREA], check=True)
    seen = [[] for _ in sides]
    try:
        if opt["--fakes"]: machine.fakes(opt["--fakes"])
        for i in range(int(opt["--runs"])):
            for k in list(range(len(sides)))[::-1 if i % 2 else 1]:
                ready(sides[k][0])
                a = App(pictures)
                a.stop()
                if not settled(): print("the VM isn't quiet", flush=True)
                a.name = f"{k + 1}-run{i + 1}"
                print(f"== {a.name} {time.strftime('%T')}", flush=True)
                a.clear()
                tool("pace", "IOSurface")
                run("cat > measure.py", stdin=MEASURE)
                a.start()
                try: seen[k].append(one(a, int(opt["--seconds"]), sides[k][1], opt["--only"].split(","), int(opt["--sample"])))
                except Missing as e: a.check("the steps went through", False, e)
        App(pictures).stop()
    finally: subprocess.run([machine.ROOT + "/tools/vm.sh", "free", AREA])
    with open(pictures + "/numbers.json", "w") as f: json.dump([[{" | ".join(x): v for x, v in r.items()} for r in rs] for rs in seen], f, indent=1)
    first = next((rs[0] for rs in seen if rs), None)
    if not first: print("no run went through"); return 1
    print(f"\n{'':31}{'':29}" + "".join(f"{f'{i}: median (each)':38}" for i in range(1, len(sides) + 1)))
    for key in first:
        cells = []
        for rs in seen:
            v = [r[key] for r in rs if r.get(key) is not None]
            cells.append(f"{statistics.median(v):6.1f}  ({' '.join(f'{x:.1f}' for x in v)})" if v else "-")
        print(f"{key[0]:31}{key[1]:29}" + "".join(f"{c:38}" for c in cells))
    return 0


if __name__ == "__main__": sys.exit(main())
