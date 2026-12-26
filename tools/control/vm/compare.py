#!/usr/bin/env python3
"""Compares what bundles, or themes, cost in the VM: the CPU of the app, the daemon and the window server, and how evenly
the display's picture changes, for a thread at rest, one whose agent runs a command (spinners), one whose agent has begun
to answer, scrolling in that, and Home in front.

    tools/control/vm/alone.sh tools/control/vm/compare.py OLD.app NEW.app [NEW.app@THEME ...] --fakes FILE [--runs 4]
        [--seconds 15] [--only rest,tool,begun,home]

A bundle with @THEME gets that theme in Settings first. The bundles take turns (1 2 3, 3 2 1, ...), each time with an empty
home, so that what changes in the VM meanwhile meets all. Run it with alone.sh: a build beside it would be measured too."""
import json, os, statistics, subprocess, sys, time
sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import vm as machine
from vm import AREA, BUSY, App, Missing, hand, ready, run, vm
from start import tool

MEASURE = """import json, subprocess, sys, time
secs, pids = float(sys.argv[1]), sys.argv[2:]
def used():
    t = {}
    for l in subprocess.run(["ps", "-o", "pid=,time=", "-p", ",".join(pids)], capture_output=True, text=True).stdout.splitlines():
        p, c = l.split(); m, s = c.rsplit(":", 1); t[p] = sum(int(x) * 60 ** i for i, x in enumerate(reversed(m.split(":")), 1)) + float(s)
    return time.monotonic(), t
a = used(); time.sleep(secs); b = used()
print(json.dumps([round(100 * (b[1][p] - a[1][p]) / (b[0] - a[0]), 2) if p in a[1] and p in b[1] else None for p in pids]))
"""


def cpu(a, seconds):
    """Per cent of a core that the app, the daemon and the window server take."""
    daemon = json.loads(run("cat home/.nova-blood/daemon.json") or "{}").get("pid", 0)
    server = run("pgrep -x WindowServer").split()[0]
    return json.loads(run(f"python3 measure.py {seconds} {a.pid} {daemon} {server}"))


def pace(seconds, meanwhile=""):
    """Pictures a second, and the share of gaps that are longer than one refresh of 60 Hz, and than two."""
    for _ in range(3):  # Now and then the VM's stream gives nothing at all.
        out = json.loads(run((f"({meanwhile}) > /dev/null 2>&1 & " if meanwhile else "") + f"./pace {seconds}; wait"))
        if out["pictures"]: break
    else: return {}
    g = out["gaps"]
    return {"pictures a second": out["pictures"] / out["seconds"], "gaps over 25 ms, %": 100 * sum(x > 25 for x in g) / max(len(g), 1), "longest gap, ms": max(g, default=0)}


def one(a, seconds, theme, only):
    got = {}

    def state(name, moves=True):
        time.sleep(4)
        for who, v in zip(("app", "daemon", "window server"), cpu(a, seconds)): got[name, who + ", % of a core"] = v
        if moves:
            for k, v in pace(6).items(): got[name, k] = v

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
    if "home" in only:
        home()
        time.sleep(6)
        state("Home in front")
        a.shot("home")
    return got


def main():
    args = sys.argv[1:]
    opt = {"--fakes": "", "--runs": "4", "--seconds": "15", "--only": "rest,tool,begun,home"}
    sides = []
    while args:
        x = args.pop(0)
        if x in opt: opt[x] = args.pop(0)
        else:
            path, _, theme = x.partition("@")
            sides.append((os.path.realpath(path), theme))
    if len(sides) < 2: print(__doc__); return 2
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
                a.name = f"{k + 1}-run{i + 1}"
                print(f"== {a.name} {time.strftime('%T')}", flush=True)
                a.clear()
                tool("pace", "IOSurface")
                run("cat > measure.py", stdin=MEASURE)
                a.start()
                try: seen[k].append(one(a, int(opt["--seconds"]), sides[k][1], opt["--only"].split(",")))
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
