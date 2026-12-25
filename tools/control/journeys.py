#!/usr/bin/env python3
"""Runs the journeys in features/ against the real app, each on a machine of its own.

    journeys.py [--daemon ours|original] [--jobs 3] [--keep] [--compare] [NAME...]     no name: all of them

A journey is a function with @journey. `j.check(what, ok, seen)` records a check and goes on; an error ends
the journey. A failed one leaves a picture, the tree and the logs in its evidence folder. Exit code 1 when
anything failed.
"""
import argparse, concurrent.futures, hashlib, importlib, json, os, sys, time, traceback
HERE = os.path.dirname(os.path.realpath(__file__))
sys.path.insert(0, HERE)
import run as runs
import ui

ALL = {}


def journey(area, daemons=("ours", "original"), gui=True, needs="", original=""):
    """`area` groups the results; `needs` names a screen that isn't finished yet; `original` says what the
    original gets wrong in the same way, so that the journey fails for both."""
    def add(f):
        ALL[f.__name__] = (f, area, daemons, gui, f"unfinished: {needs}" if needs else f"same as the original: {original}" if original else "")
        return f
    return add


class Journey:
    def __init__(self, run):
        self.run, self.ui, self.results, self.pictures = run, None, [], 0

    def check(self, what, ok, seen=""):
        self.results.append((what, bool(ok), "" if ok else str(seen)[:600]))
        if not ok: self.picture(what)
        return bool(ok)

    def equal(self, what, seen, wanted): return self.check(what, seen == wanted, f"wanted {wanted!r}, got {seen!r}")

    def picture(self, name):
        if self.ui is None: return
        self.pictures += 1
        stem = f"{self.run.state['evidence']}/{self.pictures:02d}-" + "".join(c if c.isalnum() else "-" for c in name)[:60].strip("-")
        try:
            t = self.ui.tree()
            self.ui.shot(stem + ".png")
            with open(stem + ".txt", "w") as f: f.write("\n".join("  " * sum(1 for _ in n.above()) + f"{n.ref} {n.line()}" for n in t.nodes))
        except (OSError, ui.Failed): pass

    def drawn(self, *what, least=0.008):
        """Takes a picture and checks that each of these can be seen in it, not only that it is laid out."""
        path = f"{self.run.state['evidence']}/drawn-{len(self.results):02d}.png"
        t = self.ui.settle()
        self.ui.shot(path)
        for w in what:
            found = t.find(w)
            share = self.ui.drawn(found[0], path) if found else 0
            self.check(f"{w} can be seen in the picture", found and share >= least, f"{share:.3f} of its place stands out, in {path}" if found else "it isn't in the tree")

    def until(self, what, ask, limit=8.0):
        """Asks until the answer is true, such as a row in the database."""
        end = time.time() + limit
        while True:
            a = ask()
            if a: self.check(what, True); return a
            if time.time() > end: self.check(what, False, f"still {a!r} after {limit:g} s"); return a
            time.sleep(0.05)

    def shows(self, what, limit=8.0, gone=False, called=None):
        try: self.ui.wait(what, gone=gone, limit=limit); return self.check(called or f"{'no longer shows' if gone else 'shows'} {what!r}", True)
        except ui.Failed as e: return self.check(called or f"{'no longer shows' if gone else 'shows'} {what!r}", False, e)

    COMPOSER = "key=room/text/editor"  # its name is its hint, which changes while a turn runs

    def model(self, provider="Anthropic", name="Sonnet 5.6"):
        """Chooses who answers; the fake CLIs answer for all of them."""
        if self.ui.has(f"button:Model: {name}"): return
        self.ui.press("button:~Model: ")
        self.ui.press("button:" + provider)
        self.ui.press("button:" + name)
        self.ui.key("Escape")

    def write(self, text):
        self.ui.press(self.COMPOSER)
        self.ui.type(text)
        self.ui.settle()

    def say(self, text):
        """Writes in the open thread and sends it with Enter."""
        self.write(text)
        self.ui.key("Enter")

    def thread(self, text, **how):
        """Starts a thread from Home and gives its row, once the fake CLI has answered or waits."""
        self.model(**how)
        known = {t["id"] for t in self.run.sql("SELECT id FROM threads")}
        self.write(text)
        self.ui.press("button:Start")
        end = time.time() + 10
        while time.time() < end:
            rows = [t for t in self.run.sql("SELECT * FROM threads") if t["id"] not in known]
            if rows: return rows[0]
            time.sleep(0.05)
        raise ui.Failed("no thread was stored within 10 s of pressing Start")

    def turn(self, thread, status="completed", limit=12.0, nth=-1):
        """Waits for the thread's last run to have the status."""
        def last():
            rows = self.run.sql("SELECT status FROM runs WHERE thread_id = ? ORDER BY rowid", thread)
            return rows and rows[nth]["status"]
        end = time.time() + limit
        while last() != status and time.time() < end: time.sleep(0.05)
        return self.equal(f"the run is stored as {status}", last(), status)

    def add_project(self, repo):
        """Adds a folder through the dialog and the file panel, and gives its row."""
        self.run.ui.pick(repo)
        self.ui.press("button:Choose Folder…")
        self.ui.wait(repo)
        self.ui.press(next(n for n in self.ui.settle().nodes if n.role == "button" and "Add Project" in n.label and not n.label.startswith("Close")))
        rows = self.until("the project is stored", lambda: self.run.sql("SELECT * FROM projects WHERE root_path = ?", repo))
        return rows and rows[0]

    def page(self, name, limit=5.0):
        """Goes to a page by its row in the sidebar, which isn't there while a dialog still closes."""
        end = time.time() + limit
        while True:
            row = next((n for n in self.ui.tree().find("button:" + name) if n.x < 20), None)
            if row: return self.ui.press(row)
            if time.time() > end: raise ui.Failed(f"the sidebar has no {name!r}")
            time.sleep(0.05)

    def restart(self):
        self.run.stop_gui()
        before = self.ui
        self.run.start_gui()
        self.ui = self.run.ui
        self.ui.compare, self.ui.late = before.compare, before.late


def play(name, daemon, keep, stamp, compare):
    f, area, _, gui, needs = ALL[name]
    r = runs.Run(f"nj-{stamp}-{name[:10]}{hashlib.md5(name.encode()).hexdigest()[:4]}-{daemon[0]}")
    j, error, began = Journey(r), "", time.time()
    try:
        r.create(f"/tmp/nova-evidence/{stamp}/{name}-{daemon}", daemon)
        r.start_daemon()
        if gui:
            r.start_gui()
            j.ui = r.ui
            j.ui.compare = compare
        f(j)
    except Exception as e:
        error = "what the journey looks for isn't on the screen" if isinstance(e, StopIteration) else str(e) if isinstance(e, (ui.Failed, runs.Error)) else traceback.format_exc()
        where = [x for x in traceback.extract_tb(e.__traceback__) if "/features/" in x.filename]
        if where: error += f"  (at {os.path.basename(where[-1].filename)}:{where[-1].lineno}: {where[-1].line})"
        j.picture("the-end")
    finally:
        for step, boxes in (j.ui.late if j.ui else []): j.results.append(("everything is drawn after " + step, False, f"a redraw changes {boxes} (x, y, width, height)"))
        try:
            pid = r.state.get("gui_pid")
            if gui and pid and not runs.alive(pid, r.data): error = (error + "\n" if error else "") + "the app is no longer running:\n" + r.tail("gui.log", 15)
            restless = r.restless() if gui and r.state else ""
            if restless: j.results.append(("the window's loop rests", False, restless))
            if r.state: r.cleanup(keep)
        except Exception as e: error += f"\ncleanup: {e}"
    return {"name": name, "area": area, "daemon": daemon, "needs": needs, "checks": j.results, "error": error, "seconds": round(time.time() - began, 1), "evidence": r.state.get("evidence", "")}


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("names", nargs="*"); p.add_argument("--daemon", default="ours"); p.add_argument("--jobs", type=int, default=3); p.add_argument("--keep", action="store_true"); p.add_argument("--json"); p.add_argument("--compare", action="store_true", help="after each step, look for what only a redraw shows")
    a = p.parse_args()
    for f in sorted(os.listdir(HERE + "/features")):
        if f.endswith(".py"): importlib.import_module("features." + f[:-3])
    names = a.names or [n for n, x in ALL.items() if a.daemon in x[2]]
    for n in names:
        if n not in ALL: p.error(f"no journey {n!r}; there are: {' '.join(ALL)}")
    stamp = time.strftime("%H%M%S")
    with concurrent.futures.ThreadPoolExecutor(a.jobs) as pool: done = list(pool.map(lambda n: play(n, a.daemon, a.keep, stamp, a.compare), names))
    bad = 0
    for area in sorted({d["area"] for d in done}):
        print(f"\n{area}")
        for d in (d for d in done if d["area"] == area):
            failed = [c for c in d["checks"] if not c[1]]
            ok = not failed and not d["error"]
            bad += not ok
            print(f"  {'pass' if ok else 'FAIL'}  {d['name']}  {len(d['checks']) - len(failed)}/{len(d['checks'])} checks, {d['seconds']} s" + (f"  [{d['needs']}]" if d["needs"] and not ok else ""))
            for what, _, seen in failed: print(f"        - {what}: {seen}")
            if d["error"]: print("        ! " + d["error"].strip().replace("\n", "\n          "))
            if not ok: print(f"        {d['evidence']}")
    told = sum(1 for d in done if d["needs"] and (d["error"] or any(not c[1] for c in d["checks"])))
    print(f"\n{len(done) - bad} of {len(done)} journeys pass, daemon: {a.daemon}" + (f"; {told} of the others are expected to fail" if told else ""))
    if a.json: json.dump(done, open(a.json, "w"), indent=1)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.modules["journeys_runner"] = sys.modules["__main__"]
    sys.exit(main())
