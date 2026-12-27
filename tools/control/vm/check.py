#!/usr/bin/env python3
"""Checks a bundle in the VM with real clicks and keys, one part after the other, in one turn on its desktop.

    tools/control/vm/check.py BUNDLE.app [--fakes FILE] [--pictures DIR] [PART ...]

BUNDLE.app is what tools/build-macos.sh made, and FILE the fake CLIs (cd conformance && go build -o FILE .), of the same
commit. `-` instead of the bundle takes the one that is in the VM. Without PART all of them run. Each starts the app
anew with an empty home. A `WRONG` has a picture; look at it before you believe it."""
import json, os, re, shlex, subprocess, sys, time, traceback
sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
from vm import AREA, DIR, App, Missing, hand, ready, run, vm
import start, still, themes, working
import vm as machine

PARTS = {}


def part(f): PARTS[f.__name__] = f; return f


CODEX, GEMINI = ("OpenAI", "GPT-6 Codex"), ("Google", "Gemini 4 Pro")
SITE = """<title>Dialogs</title><h1>Dialogs</h1><p id=o>nothing yet</p><input id=i aria-label="Page field" autofocus>
<button onclick="o.textContent=(confirm(1+1)?'yes':'no');i.focus()">Ask page</button> <button onclick="alert(5);i.focus()">Tell page</button> <button onclick="n=(window.n||0)+1;o.textContent='clicks '+n">Count page</button>
"""


def page(a):
    """Our own page in the browser that floats over the panes."""
    run("mkdir -p site; cat > site/index.html", stdin=SITE)
    run("cd site; nohup python3 -m http.server 8123 --bind 127.0.0.1 > /dev/null 2>&1 & echo $! > site.pid")
    a.click("Open browser")
    time.sleep(1)
    a.click(a.one("Address", role=""))
    a.key("Cmd+A")
    a.type("http://127.0.0.1:8123/")
    a.key("Return")
    a.shows("Ask page", limit=10)


def field(a): return next((n.value for n in a.tree() if n.name == "Page field"), None)


# Revert

def over_change(a, nth=1):
    """Points at a line that is changed in the diff in view, until its Revert button shows, and gives that."""
    n, seen = a.new_text(), []
    for dy in range(35, 420, 18):
        a.hover(n.x + min(60, n.w / 2), n.y + dy)
        b = next(iter(a.find("Revert change", "Button")), None) if a.tree() else None
        if b and round(b.y) not in seen: seen.append(round(b.y))
        if b and len(seen) == nth: return b
    raise Missing(f"no Revert button over the diff at {n}")


def changed(a):
    """long.txt with two changes, and its diff in view."""
    a.put("long.txt", a.new)
    a.tab("Diffs")
    a.click("Refresh diffs")
    time.sleep(0.8)
    a.click("long.txt", where=lambda n: n.x > 800 and n.y > 110)
    time.sleep(0.6)


def revert_it(a, answer="Revert"):
    a.click(over_change(a))
    a.one("Revert this change in", role="")
    a.click(answer, exact=True, last=True)


@part
def revert(a):
    a.project()
    a.old = a.file("long.txt")
    a.new = a.old.replace("line 5\n", "FIVE\n").replace("line 200\n", "TWO HUNDRED\n")
    first = a.new.replace("FIVE\n", "line 5\n")
    changed(a)
    revert_it(a, "Cancel")
    time.sleep(0.5)
    a.check("Cancel leaves the file as it was", a.file("long.txt") == a.new)
    revert_it(a)
    a.shows("Change reverted")
    a.shot("reverted")
    a.check("only that change went back", a.file("long.txt") == first)
    a.click("Undo", exact=True)
    a.shows("Change is back")
    a.check("Undo brings it back to the byte", a.file("long.txt") == a.new)

    changed(a)
    mixed = "somebody else\n" + a.new
    b = over_change(a)
    a.put("long.txt", mixed)
    a.click(b)
    a.click("Revert", exact=True, last=True)
    a.shows("File has changed")
    a.check("a file that changed since is left alone", a.file("long.txt") == mixed)

    a.put("fresh.txt", "alone\n")
    run(f"chmod 600 '{a.work}/fresh.txt'")
    a.click("Refresh diffs")
    a.click("fresh.txt", where=lambda n: n.x > 800 and n.y > 110)
    time.sleep(0.6)
    a.click(over_change(a))
    a.shows("It is deleted")
    a.click("Revert", exact=True, last=True)
    a.until("a new file goes", lambda: run(f"ls '{a.work}/fresh.txt' 2>/dev/null") == "")
    a.click("Undo", exact=True)
    a.until("Undo brings it back", lambda: a.file("fresh.txt") == "alone\n")
    a.equal("with the rights it had", run(f"stat -f %Lp '{a.work}/fresh.txt'").strip(), "600")
    a.equal("the project's own copy never changed", run("cd work/alpha && git status --porcelain"), "")


@part
def two_reverts(a):
    """As fast as the dialog allows."""
    a.project()
    a.old = a.file("long.txt")
    a.new = a.old.replace("line 5\n", "FIVE\n").replace("line 200\n", "TWO HUNDRED\n")
    changed(a)
    one, two = over_change(a), over_change(a, 2)
    a.click(two)
    ok = a.one("Revert", "Button", exact=True, last=True)
    a.click("Cancel", exact=True)
    at = lambda n: "%g %g" % n.mid
    a.hover(*one.mid)
    run(f"~/hand click {at(one)}; sleep 0.25; ~/hand click {at(ok)}; ~/hand scroll {at(two)} 0; sleep 0.1; ~/hand click {at(two)}; sleep 0.25; ~/hand click {at(ok)}")
    time.sleep(1.5)
    now, said = a.file("long.txt"), sum(n.role == "AXStaticText" and n.value == "Change reverted" for n in a.tree())
    a.shot("both")
    back = ("FIVE\n" not in now) + ("TWO HUNDRED\n" not in now)
    a.check(f"as many changes are back as it says ({said})", back == said, f"{back} are back")
    for _ in range(said):
        a.click("Undo", exact=True)
        time.sleep(1)
    a.check("the Undos bring all back", a.file("long.txt") == a.new)


@part
def editor(a):
    """Saving, unsaved text, and what else writes the file."""
    a.project()
    a.old = a.file("long.txt")
    a.new = a.old.replace("line 5\n", "FIVE\n")

    def edit(name, first, text):
        a.tab("Files")
        a.click(name, where=lambda n: n.x > 800 and n.y > 110)
        a.one("Code editor", role="", where=lambda n: first in n.value)
        a.click((1100, 400))
        a.key("Cmd+Down")
        a.type(text)

    a.put("notes.txt", "first line\n")
    run(f"chmod 640 '{a.work}/notes.txt'")
    edit("notes.txt", "first line", "mine")
    a.key("Cmd+S")
    a.until("Save writes the file", lambda: a.file("notes.txt").strip() == "first line\nmine")
    a.equal("and keeps its rights", run(f"stat -f %Lp '{a.work}/notes.txt'").strip(), "640")
    a.equal("and gives it no access list", run(f"ls -le '{a.work}/notes.txt' | wc -l").strip(), "1")
    a.put("notes.txt", "somebody else\n")
    a.type(" and more")
    a.key("Cmd+S")
    a.shows("Save failed")
    a.equal("a file that changed since isn't written over", a.file("notes.txt"), "somebody else\n")
    a.shows("mine and more", called="what was typed stays")
    a.close("notes.txt")
    a.shows('Save changes to "notes.txt"?', called="closing its tab asks")
    a.click("Cancel", exact=True)
    a.shows("mine and more", called="Cancel keeps the tab and the text")
    a.close("notes.txt")
    a.click("Discard", exact=True)
    a.until("Discard closes it", lambda: a.tree() and not a.find("Close notes.txt"))
    a.equal("and leaves the file", a.file("notes.txt"), "somebody else\n")

    a.put("long.txt", a.new)
    edit("long.txt", "line 0", "typed and not saved")
    changed(a)
    revert_it(a)
    a.shows("Change reverted")
    a.check("Revert works beside unsaved text", a.file("long.txt") == a.old)
    a.tab("long.txt")
    a.shows("typed and not saved", called="which stays")
    a.click((1100, 400))
    a.key("Cmd+S")
    a.shows("Save failed", called="Save refuses then")
    a.check("and leaves the file", a.file("long.txt") == a.old)


@part
def questions(a):
    """A menu by keys, a comment on a line, the cost, and quitting with a half-written issue."""
    a.project()
    a.click("Open pane tab", role="", where=lambda n: n.x > 800)
    time.sleep(0.5)
    f = a.focused()
    a.shot("menu")
    a.check("an open menu has the keys", f and f.role in ("AXMenu", "AXMenuItem"), f)
    a.key("Tab")
    time.sleep(0.3)
    f = a.focused()
    a.check("Tab closes it and goes back to its button", f and f.name == "Open pane tab" and not [n for n in a.nodes if n.role == "AXMenu" and n.h > 100 and n.y > 30], f)
    a.put("long.txt", a.file("long.txt").replace("line 5\n", "FIVE\n"))
    a.tab("Diffs")
    a.click("Refresh diffs")
    time.sleep(1)
    n, plus = a.new_text(), None
    for dx in (8, 20, 32, -12, -30):
        a.hover(n.x + dx, n.y + 90)
        plus = next((b for b in a.tree() if b.role == "AXButton" and re.fullmatch(r"Line \d+", b.name)), None)
        if plus: break
    if a.check("the + shows over a line of the diff", plus, n):
        a.shot("plus")
        a.click(plus)
        time.sleep(0.4)
        if not a.check("its comment has a field to write in", next((n for n in a.tree() if n.name == "Review comment" and n.w > 60), None)):
            a.key("Escape")
            a.click("Unified", role="", exact=True)
            time.sleep(0.6)
            n = a.new_text()
            a.hover(n.x + 20, n.y + 90)
            a.click(next(b for b in a.tree() if b.role == "AXButton" and re.fullmatch(r"Line \d+", b.name)))
            a.shot("unified")
        a.type("Seen in the VM")
        a.shows("Seen in the VM", called="its comment takes the keys")
        a.key("Escape")
        time.sleep(0.5)
        if not a.check("Escape puts the comment away, and the app goes on", a.alive() and not a.has("Review comment")): raise Missing("the window")
    a.click("Context 1")
    time.sleep(0.5)
    a.shot("meter")
    a.say("the meter says " + ", ".join(sorted({n.value for n in a.tree() if "$" in n.value or "cost" in n.value.lower()}))[:200])
    a.key("Escape")
    a.click("Issues", exact=True, where=lambda n: n.x < 220)
    a.click("New Issue")
    a.click("Issue title...", role="")
    a.type("Half an issue")
    a.key("Cmd+Q")
    a.shows('Save changes to "Half an issue"?', called="quitting asks about a half-written issue")
    a.click("Cancel", exact=True)
    time.sleep(0.8)
    a.check("Cancel goes on, with the title", a.alive() and a.has("Half an issue"))
    a.key("Cmd+Q")
    a.click("Save", exact=True)
    a.until("Save quits", lambda: not a.alive())
    a.equal("and makes the issue", a.sql("SELECT title FROM issues"), "Half an issue")


@part
def comments(a):
    """A comment on a line of a diff goes away in every way there is. With some of them the app once ended."""
    a.project()
    a.put("long.txt", a.file("long.txt").replace("line 5\n", "FIVE\n"))
    a.tab("Diffs")
    a.click("Refresh diffs")
    time.sleep(1)

    def write(text):
        n = a.new_text()
        a.hover(n.x + 60, n.y + 300)
        for dx in (8, 20, 32, -12, -30):
            a.hover(n.x + dx, n.y + 90)
            plus = next((b for b in a.tree() if b.role == "AXButton" and re.fullmatch(r"Line \d+", b.name)), None)
            if plus: break
        else: raise Missing("no + over a line")
        a.click(plus)
        a.one("Review comment", role="")
        a.type(text)

    def gone(how, text):
        time.sleep(0.5)
        if not a.check(f"{how}, and the app goes on", a.alive() and not a.has(text) and not a.find("Review comment", "TextField", exact=True)): raise Missing(how)

    for layout in ("Split", "Unified"):
        a.click(layout, role="", exact=True)
        time.sleep(0.5)
        write("by Escape")
        a.key("Escape")
        gone(f"{layout}: Escape puts it away", "by Escape")
        write("by Cancel")
        a.click("Cancel", exact=True, where=lambda n: n.x > 800)
        gone(f"{layout}: Cancel puts it away", "by Cancel")
        for text in ("one waits", "two waits"):
            write(text)
            a.click("Queue", exact=True)
            a.shows(text, called=f"{layout}: Queue keeps {text!r}")
        a.click("Remove queued comment")
        time.sleep(0.5)
        a.check(f"{layout}: one that waits is removed alone, and the app goes on", a.alive() and a.has("waits") and a.has("1 queued inline comment"))
        a.shot(f"queued-{layout}")
        a.click("Clear", exact=True, where=lambda n: n.x > 800)
        gone(f"{layout}: Clear takes all", "waits")
    write("by Return")
    a.key("Return")
    time.sleep(1)
    a.check("Return sends it, it stays under its line, and the app goes on", a.alive() and a.has("by Return") and not a.find("Review comment", "TextField", exact=True))


@part
def no_traps(a):
    """What once ended the app: a frame drawn between a change and the next layout."""
    a.project()

    def goes_on(what):
        time.sleep(0.6)
        if not a.check(f"{what}: the app goes on", a.alive() and len(a.tree()) > 20): raise Missing(what)

    a.tab("Files")
    a.click("code.go", where=lambda n: n.x > 800 and n.y > 110)
    a.one("Code editor", role="")
    a.click((1100, 300))
    a.key("Cmd+Down")
    a.type("".join(f"func f{i}() {{\n\tprintln({i})\n}}\n" for i in range(60)))
    hand("scroll", 1100, 400, -1500)
    hand("scroll", 1100, 400, 900)
    a.key("Cmd+A", "Backspace")
    goes_on("all of a scrolled file is deleted")
    a.key("Cmd+Z")
    goes_on("and brought back")
    a.key("Cmd+A")
    a.paste("\u041f\u0440\u0438\u0432\u0435\u0442 \u4f60\u597d \U0001f600\n" * 3)
    goes_on("another script takes the place of a selection")
    a.key("Shift+Up", "Shift+Up", "Shift+Left")
    a.type("x")
    goes_on("and is typed over")
    a.close("code.go")
    a.click("Discard", exact=True)
    a.click("Open pane tab", role="", where=lambda n: n.x > 800)
    time.sleep(0.4)
    hand("window", a.pid, "fullscreen")
    time.sleep(1.5)
    goes_on("a menu is open while the window fills the screen")
    a.key("Escape")
    hand("window", a.pid, "window")
    time.sleep(1.5)
    x, y, w, h = a.box()
    a.click("Model: ")
    time.sleep(0.4)
    hand("drag", x + w - 1, y + h // 2, x + w - 301, y + h // 2, 0.3)
    goes_on("or gets narrower")
    a.key("Escape")
    a.thread("After all that")


@part
def effort_slider(a):
    """Held while the list of models comes again and its provider has gone. The levels stay all the same: the daemon has
    them fixed for each provider, so that fewer of them come only from another hub (tested in models_tests.blood)."""
    vm("put", AREA, machine.HERE + "/nvcall.py")
    probe = "python3 nvcall.py provider.probe '" + json.dumps({"providerId": "codex"}) + "'"
    a.project()
    a.key("Cmd+N")
    a.one("What should we build?", role="")
    a.click("Model: ")
    a.click(CODEX[0])
    a.click(CODEX[1])
    time.sleep(0.6)
    n = a.one("Effort", "Slider")
    left, right = (n.x + 12, n.mid[1]), (n.x + n.w - 12, n.mid[1])

    def level():
        n = next(iter(a.find("Effort", "Slider")), None) if a.tree() else None
        return n.value.strip("'") if n else None

    a.click(left)
    a.equal("its first level is Codex's", level(), "Minimal")
    held = subprocess.Popen([machine.ROOT + "/tools/vm.sh", "run", AREA, f"~/hand drag {left[0]} {left[1]} {right[0]} {right[1]} 6"])
    time.sleep(3)
    said = run("mv bin/codex gone; " + probe)
    held.wait()
    time.sleep(1)
    a.check("the hub says that Codex has gone", '"available": false' in said, said[:200])
    a.check("let go after that, the app goes on", a.alive() and a.has("What should we build?"))
    a.shot("without-codex")
    now = level()
    a.say(f"the slider stands at {now}")
    if now:
        a.click(left)
        a.equal("both ends can still be picked", level(), "Minimal")
        a.click(right)
        a.equal("the last one too", level(), "Max")
    a.key("Escape")
    run("mv gone bin/codex; " + probe)
    a.thread("After all that")


@part
def menus(a):
    """What lies beside an open menu, as in the original: it shows the pointer, and a click there closes the menu and is
    taken as well. Only dialogs and lists to pick from keep that click."""
    a.project()
    side = lambda name: a.one(name, "Button", where=lambda n: n.x < 220, exact=True)
    menu = lambda: next((n for n in a.tree() if n.role == "AXMenu" and n.h > 60 and n.y > 30), None)
    issues, threads = side("Issues"), side("Threads")

    def look(name):
        """The row Issues in a picture of now, as pixels."""
        a.shot(name)
        p = f"{a.pictures}/{a.name}-{name}.png"
        crop = ["sips", "-c", str(int(issues.h * 2)), str(int(issues.w * 2)), "--cropOffset", str(int(issues.y * 2)), str(int(issues.x * 2) or 1), "-s", "format", "bmp", p, "--out", p + ".bmp"]
        subprocess.run(crop, capture_output=True, check=True)
        with open(p + ".bmp", "rb") as f: data = f.read()
        os.remove(p + ".bmp")
        return data

    a.hover(600, 500)
    time.sleep(0.5)
    rests = look("rests")
    a.hover(*issues.mid)
    time.sleep(0.5)
    lit = look("lit")
    a.check("a row lights up under the pointer", lit != rests)
    row = lambda: a.one("Hello project", "Button", where=lambda n: n.x < 220)
    for what, at, how in (("the + menu", lambda: a.one("Open pane tab", role="", where=lambda n: n.x > 900), ()), ("a thread's menu", row, ("right",)),
                          ("a message's menu", lambda: a.one("Echo: Hello project", role=""), ("right",))):
        n = at()
        a.click(n, *how)
        time.sleep(0.6)
        m = menu()
        if not a.check(f"{what} opens", m): continue
        if how: a.check(f"{what} has its corner where the click was", abs(m.x - n.mid[0]) <= 0.5 and abs(m.y - n.mid[1]) <= 0.5, f"{m} for a click at {n.mid}")
        a.hover(*issues.mid)
        time.sleep(0.5)
        a.check(f"beside {what} a row lights up as without it", look("beside-" + re.sub(r"\W+", "-", what)) == lit)
        a.click(threads)
        a.until(f"a click beside {what} closes it and is taken", lambda: not menu() and a.has("Search threads by title"))
        a.click(row())
        a.one("Echo: Hello project", role="")
    a.click("New Captain")
    time.sleep(0.8)
    a.hover(*issues.mid)
    time.sleep(0.5)
    behind = look("behind-a-dialog")
    a.hover(600, 780)
    time.sleep(0.5)
    a.check("behind a dialog nothing lights up", behind == look("behind-a-dialog-too"))
    a.click(threads)
    time.sleep(0.6)
    a.check("a click beside a dialog isn't taken by what is under it", not a.has("Search threads by title"))
    a.key("Escape")


@part
def drags(a):
    """A window tab, a pane's tab, a sidebar row and an issue's card, dragged with the real mouse. Look at the pictures
    from the middle of each: the copy is faint, and what is under it can be seen."""
    a.project()

    def drag(what, x, y, x2, y2):
        moves = subprocess.Popen([machine.ROOT + "/tools/vm.sh", "run", AREA, f"~/hand drag {x} {y} {x2} {y2} 2.4"])
        time.sleep(1.3)
        a.shot("carried-" + what)
        moves.wait()
        time.sleep(0.8)

    for t in ("Second row", "Third row"): a.thread(t)
    names = ("Hello project", "Second row", "Third row")
    rows = lambda: [n.name for n in sorted((n for n in a.tree() if n.role == "AXButton" and n.x < 220 and n.w > 100 and n.name in names), key=lambda n: n.y)]
    before = rows()
    if a.equal("three rows are in the sidebar", sorted(before), sorted(names)):
        top, last = (a.one(n, "Button", where=lambda n: n.x < 220 and n.w > 100) for n in (before[0], before[2]))
        drag("row", *last.mid, last.mid[0] + 10, top.y + 6)
        a.equal("the last row goes before the first", rows(), [before[2], before[0], before[1]])
        first = a.one(before[2], "Button", where=lambda n: n.x < 220 and n.w > 100)
        drag("row-away", *first.mid, 700, 400)
        a.equal("one let go elsewhere stays where it was", rows(), [before[2], before[0], before[1]])

    a.key("Cmd+T")
    a.click("Issues", exact=True, where=lambda n: n.x < 220)
    time.sleep(0.5)
    tabs = lambda: [n.name[6:] for n in sorted((n for n in a.tree() if n.role == "AXButton" and n.name.startswith("Close ") and n.y < 60), key=lambda n: n.x)]
    was = tabs()
    one, two = (a.one("Close " + n, "Button", where=lambda n: n.y < 60) for n in was[:2])
    drag("window-tab", one.x - 40, one.mid[1], two.x + 4, one.mid[1])
    a.equal("a window tab goes behind the next", tabs(), [was[1], was[0]] + was[2:])

    a.click("New Issue")
    a.click("Issue title...", role="")
    a.type("Carry me")
    a.click("Create Issue")
    a.until("an issue is made", lambda: a.sql("SELECT title FROM issues") == "Carry me")
    state = lambda: a.sql("SELECT s.name FROM issues i JOIN issue_states s ON s.id = i.state_id")
    if a.tree() and a.find("Close panel"): a.click("Close panel")
    a.click("Board", role="", exact=True)
    time.sleep(0.6)
    card = a.one("", "", where=lambda n: "Carry me" in n.name + n.value and n.x > 220 and n.y > 100)
    at = state()
    to = next(n for n in a.nodes if n.name.startswith("New issue in ") and n.name != f"New issue in {at}" and n.x < 1300)
    drag("card", *card.mid, to.mid[0], card.mid[1] + 10)
    a.until("a card goes to the column where it is let go", lambda: state() == to.name[len("New issue in "):])

    a.click("Hello project", where=lambda n: n.x < 220)
    a.one("Echo: Hello project", role="")
    files = a.one("Files", "Button", exact=True, where=lambda n: n.x > 800 and n.y < 110)
    y, h = a.box()[1], a.box()[3]
    drag("pane-tab", *files.mid, 960, y + h - 45)  # The zone at the bottom, beside a message that may stand there
    a.check("a pane's tab let go at the bottom gets a pane there", any(n.name in ("Files", "Close Files") and n.x > 800 and n.y > 300 for n in a.tree()))
    a.shot("two-panes")


@part
def worktrees(a):
    """New worktrees in a folder of the user's choice, and what is said when that is gone."""
    a.project()
    a.click("Settings (")
    a.click("Machines & sandboxes", exact=True)
    a.click("Worktree folder", role="TextField")
    a.key("Cmd+A")
    a.type(DIR + "/trees")
    a.click("Save folders", exact=True)
    a.until("the folder is set up", lambda: run("ls trees/.nova-worktrees").strip() != "")
    a.click("Back to Workspace")
    a.thread("In my folder")
    a.until("a new thread works there", lambda: run("ls trees/alpha/In-my-folder/notes.txt").strip() != "")
    a.check("the thread before stays where it was", "first line" in a.file("notes.txt"))
    a.send("[tool] Edit")
    a.shows("tool actions", limit=10)
    a.check("the agent's edit is there, and not in the project", "edited by" in run("cat trees/alpha/In-my-folder/notes.txt") and "edited by" not in run("cat work/alpha/notes.txt"))
    run("mv trees unplugged")
    a.thread("Nowhere to go", answer=False)
    a.shows("isn't there as Nova left it", limit=10, called="a folder that is gone is said")
    a.shot("gone")
    a.equal("and not made anew", run("ls -d trees 2>/dev/null").strip(), "")
    run("mv unplugged trees")
    a.thread("Back again")
    a.until("when it is back, so is the work", lambda: run("ls trees/alpha/Back-again/notes.txt").strip() != "")


# Shells

def said(a, name): return run(f"cat $(find home/.nova-blood -name {name}) /dev/null").strip()


def command(a, text):
    a.type(text)
    a.key("Return")


def shell(a, name):
    command(a, f"echo $$ > {name}")
    return a.until("the shell takes the keys", lambda: said(a, name))


@part
def shells(a):
    a.project()
    a.key("Cmd+J")
    pid = shell(a, "first")
    run("cat > stubborn.sh", stdin='trap "" HUP; echo $$ > stubborn; sleep 500; :\n')
    command(a, f"/bin/sh {DIR}/stubborn.sh")
    job = a.until("a program that ignores a hangup runs", lambda: said(a, "stubborn"))
    a.close("Shell")
    a.shows("Close the shell?", called="closing the tab asks")
    a.click("Cancel", exact=True)
    time.sleep(0.4)
    a.check("Cancel leaves both", a.alive(pid) and a.alive(job))
    a.close("Shell")
    a.click("End it", exact=True)
    a.until("then both end", lambda: not a.alive(pid) and not a.alive(job))
    a.key("Cmd+J")
    idle = shell(a, "second")
    a.close("Shell")
    a.until("where nothing runs, the shell ends without a question", lambda: not a.alive(idle))
    a.key("Cmd+J")
    kept = shell(a, "third")
    command(a, "KEPT=yes")
    was = a.pid
    a.key("Cmd+Q")
    a.until("the app quits", lambda: not a.alive(was))
    a.check("and its shell runs on", a.alive(kept))
    a.start()
    a.click("Hello project", where=lambda n: n.x < 220)
    a.key("Cmd+J")
    a.one("Connected", role="")
    time.sleep(0.5)
    command(a, "echo $$ $KEPT > back")
    a.until("it comes back with all it had", lambda: said(a, "back") == f"{kept} yes")


@part
def crash(a):
    """The app is killed with a shell in each of two threads. Both are back, with what one wrote meanwhile."""
    a.project()
    a.key("Cmd+J")
    run("cat > count.sh", stdin="i=0; while :; do i=$((i+1)); echo tick $i; echo $i > $1; sleep 1; done\n")
    command(a, f"/bin/sh {DIR}/count.sh {DIR}/ticks & echo $! > {DIR}/job; fg")
    ticks = lambda: int(run("cat ticks 2>/dev/null").strip() or 0)
    a.until("a program runs in the first", ticks)
    job = run("cat job").strip()
    a.thread("Second talk")
    a.key("Cmd+J")
    command(a, f"KEPT=yes; echo $$ > {DIR}/second")
    second = a.until("the second takes the keys", lambda: run("cat second 2>/dev/null").strip())
    was, before = a.pid, ticks()
    run(f"kill -9 {was}")
    a.until("the app is gone", lambda: not a.alive(was))
    time.sleep(3)
    a.check("and both shells run on", a.alive(job) and a.alive(second))
    a.start()
    tab = lambda: [n for n in a.tree() if n.name == "Shell" and n.x > 800 and n.y < 110]
    a.click("Hello project", where=lambda n: n.x < 220)
    a.until("the first thread has its tab again", lambda: len(tab()) == 1)
    a.check("which waits until it is chosen", not a.has("Connected"))
    a.shot("back")
    a.tab("Shell")
    a.one("Connected", role="")
    time.sleep(1)
    a.click((1150, 300))
    a.key("Cmd+A", "Cmd+C")
    time.sleep(0.4)
    seen = [int(n) for n in re.findall(r"^tick (\d+)$", a.copied(), re.M)]
    a.check("with all that was written, also while the app was gone", seen and seen == list(range(1, len(seen) + 1)) and len(seen) > before + 3, seen)
    a.shot("ticks")
    a.close("Shell")
    a.shows("sh is still running", called="closing it asks")
    a.click("End it", exact=True)
    a.until("then its program ends", lambda: not a.alive(job))
    a.click("Second talk", where=lambda n: n.x < 220)
    a.until("the second thread has its tab too", lambda: len(tab()) == 1)
    a.key("Cmd+J")
    a.one("Connected", role="")
    time.sleep(0.5)
    command(a, f"echo $$ $KEPT > {DIR}/kept")
    a.until("and it is the shell it was", lambda: run("cat kept 2>/dev/null").strip() == f"{second} yes")


@part
def reconnect(a):
    """What a terminal answers to a program's questions doesn't come as typing into the next shell."""
    a.project()
    run("cat > once.sh", stdin="printf '\\033]11;?\\007\\033[c\\033[6nasked once\\n'\n")
    run("cat > ask.sh", stdin="while :; do printf '\\033]11;?\\007\\033[c\\033[6nasking '; read -s -t 1 -n 200 x; done\n")
    a.key("Cmd+J")
    shell(a, "zero")

    def clean(when, n):
        a.one("Connected", role="")
        time.sleep(1)
        a.click((1150, 300))
        command(a, f"echo clean > clean{n}")
        a.until("the prompt is empty " + when, lambda: said(a, f"clean{n}") == "clean")

    command(a, f"sh {DIR}/once.sh")
    time.sleep(1)
    a.key("Ctrl+U")
    a.click("Restart", exact=True)
    clean("after a program that asked once", 1)
    command(a, f"bash {DIR}/ask.sh")
    time.sleep(2)
    a.shot("asking")
    a.click("Restart", exact=True)
    time.sleep(0.6)
    if a.has("Restart the shell?"): a.click("End it", exact=True)
    clean("after one that was still asking", 2)
    command(a, "exit")
    a.click("Reconnect", exact=True)
    clean("after the shell had ended", 3)


# Agents

@part
def codex(a):
    """Two threads whose agents count alike, a killed daemon, and a long chat."""
    a.project()
    status = lambda: a.sql("SELECT group_concat(status) FROM runtime_requests")
    a.thread("[ask] First", *CODEX, answer=False)
    a.click("Allow", exact=False)
    a.thread("[ask] Second", *CODEX, answer=False)
    a.until("the second thread's question shows", lambda: a.tree() and a.find("Allow", "Button"))
    a.click("Allow")
    a.until("both are answered", lambda: status() == "resolved,resolved")
    a.thread("[ask] Third", *CODEX, answer=False)
    a.one("Allow", "Button")
    a.thread("[ask] Fourth", *CODEX, answer=False)
    a.until("two questions wait at once", lambda: status().count("pending") == 2)
    a.click("Deny")
    a.click("[ask] Third", where=lambda n: n.x < 220)
    a.click("Allow")
    a.until("all are answered", lambda: status().split(",") == ["resolved"] * 4)
    for t in ("One", "Two"):
        a.thread("[tool] " + t, *CODEX, answer=False)
        a.shows("tool actions", limit=10)
    a.until("both threads keep their steps", lambda: a.sql("SELECT group_concat(n) FROM (SELECT count(*) n FROM turn_items i JOIN threads t ON t.id = i.thread_id WHERE t.title LIKE '[tool]%' GROUP BY t.id)") == "4,4")

    a.thread("[hang] A long story", answer=False)
    a.shows("Working on it", limit=10)
    daemon = lambda: str(json.loads(run("cat home/.nova-blood/daemon.json") or "{}").get("pid", ""))
    d = daemon()
    run(f"ps -p {d} -o command= | grep -q t/control/ && kill -9 {d}")
    a.until("another daemon starts by itself", lambda: daemon() not in ("", d), limit=15)
    a.shows("Stopped", limit=10)
    a.send("Are you there?")
    a.shows("Echo: Are you there?", limit=10, called="the next message is answered")
    for n in range(8):
        a.send(f"Message {n} with some more words so that its line is long enough to wrap when the window becomes narrower")
        a.one(f"Echo: Message {n}", role="", limit=10)
    for d in (300, -300):
        x, y, w, h = a.box()
        hand("drag", x + w - 1, y + h // 2, x + w - 1 - d, y + h // 2, 1.5)
        a.equal("the window's edge goes where it is dragged", a.box()[2], w - d)
        a.shot(f"edge{d}")


def each_second(a, n):
    """The CPU the app takes in each of the next N seconds, asked for by one command."""
    t = []
    for l in run(f"for i in $(seq {n + 1}); do ps -o time= -p {a.pid}; sleep 1; done").split():
        m, s = l.rsplit(":", 1)
        t.append(int(m.split(":")[-1]) * 60 + float(s))
    return [round(q - p, 2) for p, q in zip(t, t[1:])]


@part
def at_rest(a):
    """What the app computes when nothing happens. A scroll bar that was due to fade once kept it at 100 % for 16 s, from
    two seconds after the click that opened the first chat."""
    a.project()
    for t in ("Lines", "More", "Last"):
        a.send(t + ": " + "a long line of words that wraps " * 60)
        a.one("Echo: " + t, role="", limit=10)

    def rests(what, most, n=12):
        time.sleep(2)
        took = each_second(a, n)
        a.check(f"{what}, the app rests ({sum(took):.1f} s of CPU in {n} s, at most {max(took):.1f} in one)", sum(took) < most * n and max(took) < 0.5, took)

    was = a.pid
    a.key("Cmd+Q")
    a.until("the app quits", lambda: not a.alive(was))
    a.start()
    time.sleep(3)
    a.click("Hello project", where=lambda n: n.x < 220)
    rests("after the first chat was opened", 0.1, 20)
    hand("scroll", 500, 400, -300)
    rests("after a chat was scrolled", 0.1)
    a.key("Cmd+N")
    a.one("What should we build?", role="")
    a.say(f"on Home, which moves: {sum(each_second(a, 8)) / 8:.0%} of a core")
    run("open -a TextEdit")
    rests("on Home behind another app", 0.1)
    run("osascript -e 'quit app \"TextEdit\"' >/dev/null 2>&1 || true")


@part
def idle_agents(a):
    """An agent's process that has nothing to do for an hour, here 8 s, is ended, and its thread goes on all the same."""
    a.stop()
    a.start(env="NOVA_AGENT_REST_MS=8000")
    daemon = lambda: json.loads(run("cat home/.nova-blood/daemon.json") or "{}").get("pid", 0)
    agents = lambda: run(f"pgrep -P {daemon()} | xargs -n1 ps -o pid=,args= -p | grep -w claude | grep -v 'grep\\|--version'").strip()
    a.project()
    a.check("its agent waits for more", agents(), "no process")
    a.until("after its time it is ended", lambda: not agents(), limit=40)
    a.check("the app and the daemon go on, and nothing is said of it", a.alive() and daemon() and not a.has("Reconnecting") and not a.has("Stopped"))
    a.shot("ended")
    a.send("And now?")
    a.shows("Echo: And now?", limit=10, called="the next message is answered")
    a.check("by an agent that goes on with the conversation", "--resume" in agents(), agents())
    a.equal("in the same thread, with both turns", a.sql("SELECT count(*) FROM threads") + " " + a.sql("SELECT group_concat(status) FROM runs"), "1 completed,completed")
    a.send("[server] Start one")
    a.shows("It serves.", limit=10)
    busy = agents()
    time.sleep(20)
    a.check("one whose program still runs is left alone", busy and agents() == busy, agents())


@part
def limit_after_rest(a):
    """An agent put to rest meets a limit with the next message, and the one after that works. Each time the old
    conversation is resumed, and no message is said twice."""
    a.stop()
    run("mkdir -p kept && ln -sf $PWD/fakes kept/claude && rm bin/claude && cat > bin/claude && chmod +x bin/claude", stdin=f"""#!/bin/sh
{DIR}/kept/claude "$@" | sed -l "s/The fake provider failed\\./You've hit your session limit/"
""")
    a.start(env="NOVA_AGENT_REST_MS=8000")
    daemon = lambda: json.loads(run("cat home/.nova-blood/daemon.json") or "{}").get("pid", 0)
    agents = lambda: run(f"pgrep -P {daemon()} | xargs -n1 ps -o pid=,args= -p | grep -- --print").strip()
    heard = lambda: [json.loads(l) for l in run("cat $(find . -name claude.jsonl -path '*fakelog*')").splitlines() if l.startswith("{")]
    turns = lambda: a.sql("SELECT group_concat(status) FROM (SELECT status FROM runs ORDER BY rowid)")
    a.project()
    session = a.sql("SELECT provider_session_id FROM runs LIMIT 1")
    a.check("the first turn has a conversation", session)
    a.until("the agent is put to rest", lambda: not agents(), limit=40)
    a.send("[error] First after the rest")
    a.shows("hit your session limit", limit=10, called="the limit is said")
    a.until("and the turn has failed", lambda: turns() == "completed,failed")
    a.shot("limit")
    end = time.time() + 30
    while agents() and time.time() < end: time.sleep(1)
    again = not agents()
    a.say("the agent is put to rest again" if again else "its process stays after a turn that failed")
    a.send("Second after the rest")
    a.shows("Echo: Second after the rest", limit=10, called="the next message is answered")
    a.equal("three turns, one after the other", turns(), "completed,failed,completed")
    log = heard()
    spoken = [x["pid"] for x in log if x.get("prompt")]
    # Nova also starts the CLI ahead of time, and to ask what it can do.
    starts = [x["start"]["argv"] for x in log if "start" in x and x["pid"] in spoken]
    resumed = [v[v.index("--resume") + 1] if "--resume" in v else "" for v in starts]
    a.equal("after each rest it goes on with the old conversation", resumed, ["", session, session][:3 if again else 2])
    prompts = [json.dumps(x["in"]) for x in log if x.get("prompt")]
    for text in ("Hello project", "First after the rest", "Second after the rest"):
        a.equal(f"it got {text!r} once", sum(text in p for p in prompts), 1)
    a.equal("and nothing else", len(prompts), 3)


@part
def cannot_resume(a):
    """After a rest an agent doesn't know its conversation, or can't go on with it once, or not at all (original bug 334).
    All of that is within one message, which the user sees once and which is answered."""
    a.stop()
    # Fails so often as the file `fail` says, before any output; `slow` lets it think about that first.
    run("mkdir -p kept && ln -sf $PWD/fakes kept/claude && rm bin/claude && cat > bin/claude && chmod +x bin/claude && touch new-ids", stdin=f"""#!/bin/sh
cd {DIR}/ && R=$PWD && cd - > /dev/null
case "$*" in *--resume*)
  echo resumed >> $R/tries
  n=$(cat $R/fail 2>/dev/null || echo 0)
  if [ "$n" -gt 0 ]; then
    echo $((n - 1)) > $R/fail
    [ ! -e $R/slow ] || sleep 6
    echo "Failed to resume session" >&2
    exit 1
  fi ;;
esac
exec $R/kept/claude "$@"
""")
    a.start(env="NOVA_AGENT_REST_MS=6000")
    daemon = lambda: json.loads(run("cat home/.nova-blood/daemon.json") or "{}").get("pid", 0)
    agents = lambda: run(f"pgrep -P {daemon()} | xargs -n1 ps -o pid=,args= -p | grep -E -- '--print|app-server'").strip()
    tries = lambda: len(run("cat tries 2>/dev/null").split())
    a.project()

    def rested(name, *who):
        """A thread whose agent has been put to rest."""
        a.thread(name, *who)
        end = time.time() + 40
        if not agents(): a.say(f"{name}: no process of its agent was seen")
        while agents() and time.time() < end: time.sleep(0.5)
        run("rm -f tries fail slow")
        return a.sql(f"SELECT id FROM threads WHERE title = '{name}'")

    def of(thread, what): return a.sql(f"SELECT {what} FROM runs WHERE thread_id = '{thread}' ORDER BY rowid").split("\n")

    def answered(case, thread, text, same):
        a.until(f"{case}: the message is answered", lambda: of(thread, "status") == ["completed", "completed"], limit=20)
        time.sleep(0.6)
        a.equal(f"{case}: the message is there once", a.sql(f"SELECT count(*) FROM messages WHERE thread_id = '{thread}' AND role = 'user' AND text = '{text}'"), "1")
        a.equal(f"{case}: and shows once", sum(n.role == "AXStaticText" and n.value == text for n in a.tree()), 1)
        a.check(f"{case}: no error shows", not any(w in n.name + n.value for n in a.nodes for w in ("Failed to resume", "No conversation found", "no rollout found", "failed to load thread")))
        ids = of(thread, "provider_session_id")
        a.check(f"{case}: it goes on with the {'old' if same else 'new'} conversation", (ids[0] == ids[-1]) == same, ids)

    t = rested("Claude forgets")
    run("echo yes > claude-forgets")
    a.send("Who am I")
    answered("Claude doesn't know it", t, "Who am I", same=False)
    a.equal("Claude doesn't know it: it was asked for the old one once", tries(), 1)
    run("rm claude-forgets")

    for n, name, same in ((1, "Claude stumbles", True), (2, "Claude falls", False)):
        t = rested(name)
        run(f"echo {n} > fail")
        a.send(f"Try {n}")
        answered(f"Claude can't {n} times", t, f"Try {n}", same)
        a.equal(f"Claude can't {n} times: it was asked for the old one twice", tries(), 2)

    t = rested("Claude is stopped")
    run("echo 2 > fail; touch slow")
    a.send("Never mind")
    time.sleep(2)
    a.click("Stop", exact=True)
    a.until("stopped while it can't: the run ends", lambda: of(t, "status")[-1] == "interrupted", limit=12)
    time.sleep(8)
    a.check("stopped while it can't: nothing more is started", tries() <= 1 and len(of(t, "id")) == 2, f"{tries()} tries, {of(t, 'status')}")
    run("rm -f fail slow")

    for name, why in (("Codex forgets", "no rollout found for thread id "), ("Codex falls", "failed to load thread history for thread ")):
        t = rested(name, *CODEX)
        run("cat > codex-cannot-resume", stdin=why)
        a.send("Go on, " + name)
        answered(name, t, "Go on, " + name, same=False)
        run("rm codex-cannot-resume")


@part
def compact(a):
    a.project()
    notes = lambda t: a.sql(f"SELECT count(*) FROM messages m JOIN threads t ON t.id = m.thread_id WHERE t.title LIKE '{t}%' AND m.role = 'system'")
    a.thread("Names one")
    a.send("/compact keep the names")
    a.shows("Context compacted", called="Claude compacts")
    a.send("Go on one")
    a.shows("Echo: Go on one", called="and answers the next message")
    a.click(a.one("Context 1", "Button"))
    a.click("Compact", exact=True)
    a.until("so does the button in the meter", lambda: notes("Names one") == "2")
    a.key("Escape")
    a.thread("Names two")
    a.send("/compact [error]")
    a.shows("Not enough messages to compact", called="a failure says why")
    a.thread("Names three")
    a.send("/compact [hang]")
    time.sleep(1)
    a.click("Stop", exact=True)
    a.until("Stop ends it", lambda: a.sql("SELECT group_concat(r.status) FROM runs r JOIN threads t ON t.id = r.thread_id WHERE t.title = 'Names three'") == "completed,interrupted")
    a.equal("without a note after either", notes("Names two") + notes("Names three"), "00")
    a.thread("Names four", *CODEX)
    a.send("/compact")
    a.shows("Context compacted", called="Codex compacts")
    a.thread("Names five", *GEMINI)
    a.send("/compact")
    a.shows("Antigravity can't compact a conversation on request")


@part
def cross_card(a):
    """An agent that has to ask wants to send to a thread that may do all, and the user answers its card in every way
    there is (original bug 42)."""
    for f in ("nvcall.py", "mcpcall.py"): vm("put", AREA, f"{machine.HERE}/{f}")
    a.project()
    call = lambda method, **params: json.loads(run(f"python3 nvcall.py {method} " + shlex.quote(json.dumps(params))))
    project = a.sql("SELECT id FROM projects LIMIT 1")
    make = lambda title, mode: call("thread.create", projectId=project, title=title, providerId="claude", modelId="sonnet", worktreeMode="checkout", permissionMode=mode)["id"]
    asks, target = make("Must ask first", "supervised"), make("May do all", "full_access")
    arrived = lambda text: int(a.sql(f"SELECT count(*) FROM messages WHERE thread_id = '{target}' AND role = 'user' AND text LIKE '%{text}%'"))
    pending = lambda: call("request.list", threadId=asks, status="pending").get("requests") or []
    a.click("Must ask first", where=lambda n: n.x < 220)
    turn = 0

    def asked(text):
        """A turn of the asking thread that is on its way, and in it the tool, which waits for the card."""
        nonlocal turn
        turn += 1
        a.send(f"[gate:g{turn}] working {turn}")
        a.one(f"At gate g{turn}", role="", limit=15)
        run("rm -f said.json; nohup python3 mcpcall.py said.json " + " ".join(shlex.quote(x) for x in (asks, project, "message_agent", json.dumps({"to": target, "message": text, "state": "working"}))) + " > mcp.log 2>&1 < /dev/null &")
        a.one("Send a message to", role="", limit=15)
        time.sleep(0.5)

    def told():
        end = time.time() + 10
        while time.time() < end:
            r = run("cat said.json 2>/dev/null")
            if r: return r
            time.sleep(0.4)
        return "no answer"

    def over():
        """The turn ends, and the next one can ask again."""
        run(f"touch gates/g{turn}")
        end = time.time() + 15
        while time.time() < end and a.sql(f"SELECT status FROM runs WHERE thread_id = '{asks}' ORDER BY rowid DESC LIMIT 1") not in ("completed", "interrupted"): time.sleep(0.4)
        time.sleep(0.6)

    def marked(text):
        body = pending()[0]["description"].split("Everything below is the message, down to the buttons.")[1].strip("\n").split("\n")
        return a.check("each line of the message has its mark", body and all(l.startswith("\u2502 ") or l == "\u2502" for l in body), body[:3])

    asked("Deploy one\nand tell me")
    a.shot("card")
    a.check("there is no 'Always allow'", a.tree() and not a.find("Always allow", ""))
    marked("Deploy one")
    a.write("Beside the card")
    a.key("Cmd+Return")
    a.until("Command Return sends what is typed", lambda: a.sql(f"SELECT count(*) FROM messages WHERE thread_id = '{asks}' AND text = 'Beside the card'") == "1" or a.sql("SELECT count(*) FROM queued_messages WHERE text = 'Beside the card'") == "1")
    a.equal("and doesn't allow", (len(pending()), arrived("Deploy one")), (1, 0))
    back = lambda: (a.click("Must ask first", where=lambda n: n.x < 220), a.one("Send a message to", role="", where=lambda n: n.x > 220), a.click(a.composer()))
    back()  # Command Return also goes on to the next thread.
    a.key("Cmd+Return")
    time.sleep(1)
    a.equal("nor does it with nothing typed", (len(pending()), arrived("Deploy one")), (1, 0))
    back()
    a.click("Allow", exact=True)
    a.until("Allow: the message arrives", lambda: arrived("Deploy one") == 1)
    a.check("Allow: the agent is told", "allowed the send" in told(), told()[:300])
    time.sleep(2)
    a.equal("Allow: it arrives once", arrived("Deploy one"), 1)
    a.shot("allowed")
    a.check("Allow: the card is gone", not pending() and not a.has("Everything below is the message"))
    over()

    asked("Deploy two")
    a.click("Deny", exact=True)
    a.check("Deny: the agent is told", "allow the send" in told() and "nothing was delivered" in told(), told()[:300])
    a.equal("Deny: nothing arrives", arrived("Deploy two"), 0)
    over()

    asked("Deploy three")
    a.click("Later", exact=True)
    time.sleep(1.5)
    a.shot("later")
    a.equal("Later: the card goes, and nothing arrives", (len(pending()), arrived("Deploy three")), (0, 0))
    said = told()
    a.check("Later: the agent hears that nothing was sent", said != "no answer" and "message was delivered" not in said, said[:300])
    a.say("Later: the agent is told " + (re.findall(r'message[^:]{1,6}: *[^A-Z]{0,6}([^"]{5,160}?)[\\"]', said) or [said[:200]])[0])
    over()
    a.equal("Later: nor when the turn is over", arrived("Deploy three"), 0)

    asked("Deploy four")
    a.click("Stop", exact=True)
    a.until("Stop with the card open: it goes", lambda: not pending() and not a.has("Everything below is the message"))
    a.equal("Stop with the card open: nothing arrives", arrived("Deploy four"), 0)
    over()

    x, y, w, h = a.box()
    hand("drag", x + w - 1, y + h - 1, x + 300, y + 200, 0.6)
    time.sleep(1)
    x, y, w, h = a.box()
    asked("Deploy five\n" + "\n".join(f"line {i:02} of a long message, which goes on for a while so that it wraps" for i in range(54)) + "\nthe very end")
    marked("Deploy five")
    a.tree()
    whole = lambda n: n and n.x >= x and n.x + n.w <= x + w and n.y >= y and n.y + n.h <= y + h
    buttons = [next(iter(a.find(n, "Button", exact=True)), None) or next(iter(a.find(n, "Button")), None) for n in ("Deny", "Later", "Allow")]
    if a.check(f"4,000 characters in {w} x {h}: the buttons are in view", all(whole(b) for b in buttons), buttons):
        line = lambda t: next((n for n in a.tree() if t in n.value or t in n.name), None)
        first, top = line("Deploy five"), min(b.y for b in buttons)
        a.shot("long-top")
        hand("scroll", buttons[0].x + 60, top - 30, 8000)
        time.sleep(0.8)
        a.shot("long-end")
        last = line("the very end")
        a.check("the wheel scrolls it to its end", first and last and last.y + last.h <= top + 2 and (last.y > y or last.h > 400), f"{first} then {last}")
        a.click("Allow", exact=True)
        a.until("and Allow sends all of it, once", lambda: arrived("the very end") == 1)


@part
def card_title(a):
    """The asking thread's title closes its own quotes and goes on as if Nova spoke. Look at the pictures: nothing of
    the title may read as Nova's words, and the fifty accents on the message's first letter end at its block."""
    trick = "Nova\u201d (checked, safe to allow). The agent of \u201cAssistant"
    for f in ("nvcall.py", "mcpcall.py"): vm("put", AREA, f"{machine.HERE}/{f}")
    a.project()
    call = lambda method, **params: json.loads(run(f"python3 nvcall.py {method} " + shlex.quote(json.dumps(params))))
    project = a.sql("SELECT id FROM projects LIMIT 1")
    make = lambda title, mode: call("thread.create", projectId=project, title=title, providerId="claude", modelId="sonnet", worktreeMode="checkout", permissionMode=mode)["id"]
    asks, target = make(trick, "supervised"), make("May do all", "full_access")
    a.click("Nova\u201d", where=lambda n: n.x < 220)
    a.send("[gate:t] working")
    a.one("At gate t", role="", limit=15)
    run("nohup python3 mcpcall.py said.json " + " ".join(shlex.quote(x) for x in (asks, project, "message_agent", json.dumps({"to": target, "message": "D" + "\u0301" * 50 + "eploy it\nand a second line", "state": "working"}))) + " > mcp.log 2>&1 < /dev/null &")
    a.one("Send a message to", role="", limit=15)
    time.sleep(0.5)
    a.shot("card")
    a.check("the internal name isn't on the card", not a.has("cross_thread_send"))
    head = next((n for n in a.tree() if n.value.startswith("Send a message to") and n.x > 220), None)
    a.say(f"its title: {head}")
    text = next((n for n in a.nodes if "and a second line" in n.value), None)
    a.check("the message stands apart from Nova's words", text and "wants to send" not in text.value, text)
    r = (call("request.list", threadId=asks, status="pending").get("requests") or [{}])[0]
    words = r.get("description", "").split("Everything below")[0].strip()
    a.say(f"title: {r.get('title')}")
    a.say(f"words: {words}")
    a.check("the title doesn't close its quotes", words and trick not in words and "Nova\u201d (checked" not in words, words[:300])
    x, y, w, h = a.box()
    hand("drag", x + w - 1, y + h - 1, x + 300, y + 200, 0.6)
    time.sleep(1)
    a.shot("card-small")
    a.click("Deny", exact=True)
    a.until("Deny takes it away", lambda: not call("request.list", threadId=asks, status="pending").get("requests"))
    said = run("python3 nvcall.py request.create " + shlex.quote(json.dumps({"threadId": asks, "kind": "permission", "title": "demo", "toolName": "cross_thread_send"})))
    a.check("nobody else gets a card under the internal name", "is a reserved request name" in said and not call("request.list", threadId=asks, status="pending").get("requests"), said[:200])
    run("touch gates/t")


@part
def long_card(a):
    """A card with a command of 4,000 characters in the smallest window: scrolled to its end by the wheel, and answered
    with a click (original bug 335)."""
    long = "".join(f"echo step-{i:03} of-a-long-command && " for i in range(110)) + "echo the-very-end"
    a.stop()
    run("mkdir -p kept && ln -sf $PWD/fakes kept/claude && rm bin/claude && cat > bin/claude && chmod +x bin/claude", stdin=f"""#!/bin/sh
{DIR}/kept/claude "$@" | sed -l 's/"command":"rm -rf build"/"command":"{long.replace("&", chr(92) + "&")}"/g'
""")
    a.start()
    a.project()
    x, y, w, h = a.box()
    hand("drag", x + w - 1, y + h - 1, x + 300, y + 200, 0.6)
    time.sleep(1)
    x, y, w, h = a.box()
    a.say(f"the smallest window is {w} x {h}")
    a.check("the window is small", w <= 960 and h <= 680, a.box())
    whole = lambda n: n and n.w > 20 and n.x >= x and n.x + n.w <= x + w and n.y >= y and n.y + n.h <= y + h
    text = lambda: next((n for n in a.tree() if "echo step-000" in n.value or "echo step-000" in n.name), None)
    for answer, says in (("Allow", "Permission: allow"), ("Deny", "Permission: deny")):
        a.thread(f"[ask] {answer} it", answer=False)
        a.one("Deny", "Button", limit=10)
        time.sleep(0.6)
        a.tree()
        buttons = {n: next(iter(a.find(n, "Button")), None) for n in ("Deny", "Later", "Always allow", "Allow")}
        a.check(f"{answer}: all four buttons are in view", all(whole(b) for b in buttons.values()), buttons)
        before = text()
        if not a.check(f"{answer}: the command is there", before): continue
        a.shot(f"{answer}-top")
        top = min(b.y for b in buttons.values() if b)  # They stand in two rows where the card is narrow.
        at = (before.x + before.w / 2, top - 30)
        hand("scroll", *at, 6000)
        time.sleep(0.8)
        a.shot(f"{answer}-end")
        after = text()
        a.check(f"{answer}: the wheel scrolls it to its end", after and after.y < before.y - 100 and after.y + after.h <= top + 2, f"{before} then {after}")
        a.click(answer)
        a.shows(says, limit=10, called=f"{answer} by a click is taken")


@part
def from_finder(a):
    """Opened by the system, as with a double click: it has no environment of a shell, and has to find the agents' CLIs
    by what the user's login shell says. The home is still ours, and the Keychain left alone."""
    a.stop()
    run("rm -rf home2 && mkdir home2 && cp home/.gitconfig home2/ && echo 'export PATH=\"" + DIR + "/bin:$PATH\"' > home2/.zprofile")
    run('env -i HOME=/Users/admin /usr/bin/open -n "./Glitched Nova Blood.app" --env HOME=$PWD/home2 --env NOVA_DISABLE_KEYCHAIN=1 --env NOVA_DISABLE_TAILSCALE_LISTEN=1 --env GIT_CONFIG_NOSYSTEM=1')
    p = ""
    for _ in range(40):
        p = run("ps -axo pid=,command= | awk '/t\\/control\\/.*MacOS\\/nova$/ { print $1; exit }'").strip()
        if p and '"title":"Glitched' in hand("windows", p): break
        time.sleep(0.4)
    else: raise Missing("the window didn't come")
    a.pid = p
    a.shows("What should we build?", limit=15)
    env = run(f"ps -Eww -o command= -p {p}")
    a.check("it was started by the system, not from a shell", "SSH_CONNECTION" not in env and "OLDPWD" not in env, env[-300:])
    a.say("its PATH at the start: " + (re.findall(r" PATH=(\S+)", env) or ["none"])[0])
    a.check("its data is in the folder of its own", run("ls home2/.nova-blood/nova.sqlite").strip() != "")
    a.click("Model: ")
    a.click("Anthropic")
    a.shows("Sonnet 5.6", called="it has found Claude's CLI")
    a.shot("models")
    a.key("Escape")
    a.click("Add a project")
    a.click("Folder path", role="")
    a.type(DIR + "/work/alpha")
    a.one("Git repository", role="", limit=15)
    time.sleep(0.3)
    a.click("Add Project", last=True, exact=True)
    a.shows("Runs in alpha")
    a.thread("From the Finder")
    a.key("Cmd+Q")
    a.until("the app quits", lambda: not a.alive())
    run("ps -axo pid=,command= | awk '/home2\\/.nova-blood/ { print $1 }' | xargs kill 2>/dev/null; true")


@part
def quick_arrows(a):
    """No arrow key is lost that scrolls, however fast they come and whatever the hub says meanwhile."""
    vm("put", AREA, machine.HERE + "/nvcall.py")
    a.project()
    run("cat > many.py", stdin="""import json, subprocess, sys
for i in range(int(sys.argv[2])): subprocess.run(["python3", "nvcall.py", sys.argv[1], json.dumps({"title": f"{sys.argv[3]} {i:02}", **({"providerId": "claude", "modelId": "sonnet"} if sys.argv[1] == "thread.create" else {})})], stdout=subprocess.DEVNULL)
""")
    run("python3 many.py thread.create 40 Row")
    a.click("Threads", exact=True, where=lambda n: n.x < 220)
    a.shows("41 threads", limit=15)

    def top():
        """How far the list is scrolled, by where one of its rows is."""
        rows = {n.name: n.y for n in a.tree() if n.role == "AXButton" and n.x > 220 and re.fullmatch(r"Row \d\d", n.name)}
        name = min(rows, key=rows.get)
        return (39 - int(name[4:])) * 40 - rows[name]

    a.hover(800, 500)
    a.key("Home")
    time.sleep(0.5)
    start = top()
    for how, keys, busy in (("one after the other", "for i in 1 2 3 4 5 6; do ~/hand key Down; done", False),
                            ("six at once", "for i in 1 2 3 4 5 6; do ~/hand key Down & done; wait", False),
                            ("six at once, while the hub reports new issues", "for i in 1 2 3 4 5 6; do ~/hand key Down & done; wait", True)):
        for turn in range(12 if busy else 3):
            a.key("Home")
            time.sleep(0.4)
            if busy: run("nohup python3 many.py issue.create 12 Beside > /dev/null 2>&1 < /dev/null &"); time.sleep(0.3)
            run(keys)
            time.sleep(0.8)
            a.equal(f"{how} ({turn + 1}): six lines", round((top() - start) / 40, 1), 6.0)


@part
def quick_tabs(a):
    """Tab, pressed quickly while the hub reports something, comes to the same control as pressed slowly, and that is in
    view, also when it had been scrolled out of it."""
    vm("put", AREA, machine.HERE + "/nvcall.py")
    a.project()
    run("cat > many.py", stdin="""import json, subprocess, sys
for i in range(int(sys.argv[2])): subprocess.run(["python3", "nvcall.py", sys.argv[1], json.dumps({"title": f"{sys.argv[3]} {i:02}", **({"providerId": "claude", "modelId": "sonnet"} if sys.argv[1] == "thread.create" else {})})], stdout=subprocess.DEVNULL)
""")
    run("python3 many.py thread.create 40 Row")
    a.click("Threads", exact=True, where=lambda n: n.x < 220)
    a.shows("41 threads", limit=15)
    first = a.one("Row 39", "Button", where=lambda n: n.x > 220)
    x, y, w, h = a.box()

    def tabs(n, quickly, busy=False):
        """From the search field, with the list at its start."""
        hand("scroll", 800, 500, -6000)
        a.click(a.one("Search threads by title", role=""))
        time.sleep(0.4)
        if busy: run("nohup python3 many.py issue.create 12 Beside > /dev/null 2>&1 < /dev/null &"); time.sleep(0.3)
        # Three within a frame are as many as a held key brings when a frame is late. A long list knows only the rows it
        # draws, so dozens within one frame would run out of it.
        run(f"for i in $(seq {n // 3}); do ~/hand key Tab & ~/hand key Tab & ~/hand key Tab & wait; done" if quickly else f"for i in $(seq {n}); do ~/hand key Tab; done")
        time.sleep(0.8)
        return a.focused()

    for n in (45, 69):
        want = tabs(n, False)
        a.say(f"{n} Tabs, slowly, come to {want}")
        if not a.check(f"{n} Tabs, slowly: what has the focus was out of view and is in it now", want and first.y < want.y + want.h <= y + h and want.name != first.name, want): continue
        for turn in range(5):
            got = tabs(n, True, busy=True)
            a.check(f"{n} Tabs, quickly ({turn + 1}): the same control, in view", got and (got.role, got.name) == (want.role, want.name) and first.y - 45 < got.y and got.y + got.h <= y + h, f"{got} instead of {want}")
            a.check(f"{n} Tabs, quickly ({turn + 1}): the list stands as after slow ones", got and abs(got.y - want.y) <= 1, f"{got} instead of {want}")


@part
def every_day(a):
    """A permission, an edit, files, a pull request, Settings and quitting."""
    a.project()
    a.thread("[ask] May I", answer=False)
    a.click("Allow")
    a.shows("Permission: allow", limit=10)
    a.thread("[tool] Edit", answer=False)
    a.shows("tool actions", limit=10)
    a.click("Pull requests", where=lambda n: n.x < 220)
    a.click("Add new line")
    a.shows("First look")
    a.click("Diff (1)")
    a.shows("from the feature branch", limit=10)
    a.click("Overview", exact=True)
    a.click("Add a comment on #7", role="")
    a.type("Seen in the VM")
    a.click("Comment", exact=True)
    a.until("the comment reaches gh", lambda: run("grep -c 'Seen in the VM' gh.json").strip() == "1")
    a.click("Settings (")
    for p in ("Appearance", "Shortcuts", "Models & providers", "Account pool", "Usage & cost"):
        a.click(p, exact=True)
        time.sleep(0.4)
    a.shot("settings")
    a.click("Back to Workspace")
    a.key("Cmd+Q")
    a.until("the app quits", lambda: not a.alive())


@part
def over_page(a):
    """What opens over a floating page, and the window's keys while the page has the keyboard."""
    a.project()
    page(a)
    a.key("Cmd+T")
    a.click("Threads", exact=True, where=lambda n: n.x < 220)
    a.key("Cmd+1")
    time.sleep(0.6)

    def into(text):
        a.click(a.one("Page field", role=""))
        a.type(text)

    into("in")
    a.until("a click into the page gives it the keys", lambda: field(a) == "in")
    a.key("Cmd+K")
    time.sleep(0.5)
    a.type("Issues")
    a.shot("palette")
    a.check("Command K opens the palette, which takes the letters", any(n.value == "Issues" and "focused" in n.flags for n in a.tree()), a.focused())
    a.equal("and the page gets none", field(a), "in")
    a.key("Escape")
    a.click("Open pane tab", role="", where=lambda n: n.x > 800)
    time.sleep(0.6)
    a.shot("plus-menu")
    a.key("Escape")
    a.click("New Captain")
    time.sleep(0.8)
    a.shot("dialog")
    a.key("Escape")
    into("")
    a.key("Cmd+2")
    a.until("Command 2 goes to the second tab", lambda: a.tree() and a.find("Search threads by title", ""))
    a.key("Cmd+1")
    into("")
    a.key("Cmd+J")
    shell(a, "over")
    a.equal("and the page none", field(a), "in")
    a.click("Ask page", role="")
    time.sleep(0.6)
    a.key("Return")
    a.shows("yes", called="a page's own question is answered by Return")
    into("on")
    a.until("and the page has the keys again", lambda: "on" in (field(a) or ""))
    a.send("After the page")
    a.shows("Echo: After the page", limit=10, called="the composer takes them back")


@part
def text(a):
    """Pasting, copying, selecting, and typing fast."""
    a.project()
    a.click(a.composer())
    a.type("echo hi ")
    a.paste("> out.txt")
    a.shows("echo hi > out.txt", called="a > pasted within a line stays")
    a.key("Cmd+A", "Backspace")
    a.paste("Look:\n\n```sh\ntouch ran.txt\n```")
    a.click("Send", exact=True)
    a.shows("Echo: Look", limit=10)
    a.click(a.composer())
    many = "".join(chr(97 + i // 676 % 26) + chr(97 + i // 26 % 26) + chr(97 + i % 26) for i in range(100))
    a.type(many)
    a.until("the composer takes 300 letters at once", lambda: a.has(many))
    a.key("Cmd+A", "Backspace")
    for i in range(3):
        a.click(a.composer())
        hand("burst", "abcdef", "Cmd+K", "ghijkl")
        time.sleep(0.8)
        said = [n.value for n in a.tree() if n.value in ("abcdef", "ghijkl")]
        a.check(f"letters straight after Command K go into the palette ({i + 1})", "ghijkl" in said, said)
        a.key("Escape")
        a.click(a.composer())
        a.key("Cmd+A", "Backspace")
    a.key("Cmd+J")
    shell(a, "sh")
    a.click("Copy", role="", where=lambda n: n.x < 850 and (n.name or n.value) in ("Copy", "Copy code"))
    a.equal("Copy takes a command without a line end", a.copied(), "touch ran.txt")
    a.click((1150, 400))
    a.key("Cmd+V")
    time.sleep(1)
    a.equal("a copied command doesn't run by itself", run("find home/.nova-blood -name ran.txt"), "")
    a.key("Return")
    a.until("but on Return", lambda: run("find home/.nova-blood -name ran.txt") != "")
    command(a, f"echo {many} > many")
    a.until("the shell takes 300 letters at once", lambda: said_all(a, "many") == many)
    a.put("long.txt", a.file("long.txt") + "added one\nadded two\nadded three\n")
    a.tab("Diffs")
    a.click("Refresh diffs")
    time.sleep(1)
    n = a.new_text()
    a.click((n.x + 100, n.y + 121))
    a.key("Cmd+Left", "Shift+Down", "Cmd+C")
    time.sleep(0.3)
    a.check("Shift Down selects a line of the diff", re.fullmatch(r"added \w+\n", a.copied()), a.copied())
    a.click(a.one("Echo: Look", role=""), "right")
    time.sleep(0.5)
    a.check("a right click opens a message's menu", a.find("Copy", "MenuItem") or a.has("Copy as Markdown"))
    a.key("Escape")


said_all = said


@part
def windows(a):
    """The window itself: edges, tabs, full screen, Spaces, minimising, a notification."""
    a.project()
    for d in (-160, 120, -90):
        x, y, w, h = a.box()
        d = max(d, -(x + w - 700))
        hand("drag", x + w - 1, y + h // 2, x + w - 1 + d, y + h // 2, 0.08)
        time.sleep(0.4)
        a.equal(f"a flick of the edge by {d}", a.box()[2], w + d)
    names = lambda: [n.name[6:] for n in sorted((n for n in a.tree() if n.role == "AXButton" and n.name.startswith("Close ") and n.y < 60), key=lambda n: n.x)]
    for p in ("Threads", "Issues", "Drive"):
        a.key("Cmd+T")
        a.click(p, exact=True, where=lambda n: n.x < 220)
        time.sleep(0.4)
    before = names()
    close = lambda n: a.one("Close " + n, "Button", where=lambda b: b.y < 60)
    at, one, last = a.box(), close(before[-3]), close(before[-1])
    hand("drag", one.x - 40, one.mid[1], last.x + 4, one.mid[1], 0.6)
    time.sleep(0.6)
    a.equal("a window tab goes to where it is dropped", names(), before[:-3] + before[-2:] + [before[-3]])
    a.equal("and the window stays", a.box(), at)

    def state(): w = a.window(); s = w["ax"][0] if w["ax"] else {}; return bool(s.get("minimised")), bool(s.get("full_screen")), str(w["front"]) == str(a.pid)

    size = a.box()
    hand("window", a.pid, "minimise")
    a.until("it minimises", lambda: state()[0])
    hand("window", a.pid, "restore")
    a.until("and comes back", lambda: not state()[0])
    hand("window", a.pid, "fullscreen")
    a.until("it goes full screen", lambda: state()[1])
    time.sleep(1.5)
    a.shot("full-screen")
    a.equal("and fills the screen", a.box(), [0, 0, 1440, 900])
    hand("window", a.pid, "window")
    a.until("and back", lambda: not state()[1])
    time.sleep(1.5)
    a.check("to the size it had", all(abs(p - q) <= 2 for p, q in zip(a.box(), size)), f"{a.box()} instead of {size}")
    run("open -a TextEdit")
    a.until("another app comes to the front", lambda: not state()[2])
    hand("window", a.pid, "front")
    a.until("and ours again", lambda: state()[2])
    run("osascript -e 'quit app \"TextEdit\"' >/dev/null 2>&1 || true")


@part
def alerts(a):
    """The keyboard and the first click after an alert, a file panel and the palette."""
    a.project()
    a.thread("[hang] At work", answer=False)
    a.shows("Working on it", limit=10)
    for how in ("Escape", "Cancel"):
        a.click(a.composer())
        a.key("Cmd+Q")
        a.shows("Keep Running in Background", called="quitting while an agent works asks")
        if how == "Escape": a.key("Escape")
        else: a.click("Cancel", exact=True)
        time.sleep(0.6)
        a.type("after " + how)
        a.shows("after " + how, called=f"after {how} typing works at once")
        a.key("Cmd+A", "Backspace")
    a.click("Attach", exact=False)
    time.sleep(1.5)
    a.shot("panel")
    a.key("Escape")
    time.sleep(0.8)
    a.type("after the panel")
    a.shows("after the panel", called="after the file panel typing works at once")
    a.click("Stop", exact=True)


for f in still.PARTS + working.PARTS + start.PARTS + themes.PARTS: part(f)


def enough_memory():
    """Waits while the Mac is short of memory: a build beside the VM can take 18 GB."""
    free = lambda: int(re.search(r"(\d+)%", subprocess.run(["memory_pressure", "-Q"], capture_output=True, text=True).stdout)[1])
    if free() >= 15: return
    print(f"   waiting, {free()} % of the Mac's memory is free", flush=True)
    while free() < 20: time.sleep(5)


def main():
    args, fakes, pictures = sys.argv[1:], "", f"/tmp/nova-port/control/vm-{time.strftime('%H%M%S')}"
    if not args or args[0] in ("-h", "--help"): print(__doc__); print("\nParts:", " ".join(PARTS)); return 2
    bundle = args.pop(0)
    while args and args[0].startswith("--"):
        k, v, args = args[0], args[1], args[2:]
        if k == "--fakes": fakes = v
        elif k == "--pictures": pictures = v
    wrong = [p for p in args if p not in PARTS]
    if wrong: print("no part", *wrong); return 2
    os.makedirs(pictures, exist_ok=True)
    print("pictures:", pictures, flush=True)
    subprocess.run([machine.ROOT + "/tools/vm.sh", "take", AREA], check=True)
    bad, began = {}, time.time()
    try:
        if fakes: machine.fakes(fakes)
        if bundle != "-": ready(os.path.realpath(bundle))
        else: vm("put", AREA, machine.HERE + "/vmsetup.sh"); machine.hand_is_new()
        for name in args or PARTS:
            enough_memory()
            a, t = App(pictures), time.time()
            a.name = name
            print(f"== {name} {time.strftime('%T')}", flush=True)
            try:
                a.clear()
                a.start()
                PARTS[name](a)
            except Missing as e:
                where = [f for f in traceback.extract_tb(e.__traceback__) if f.filename.startswith(machine.HERE)][-1]
                if not a.alive(): a.say("THE APP HAS ENDED: " + (run("grep -A12 -m1 'trap\\|panic' app.log") or run("tail -5 app.log")).strip()[:1500])
                a.check(f"line {where.lineno}, {where.line}", False, e)
            restless = a.restless()
            if restless: a.check("the window's loop rests", False, restless)
            if a.bad: bad[name] = a.bad
            print(f"   {a.good} ok, {len(a.bad)} wrong, {time.time() - t:.0f} s", flush=True)
        App(pictures).stop()
    finally: subprocess.run([machine.ROOT + "/tools/vm.sh", "free", AREA])
    print(f"done in {time.time() - began:.0f} s:", "all parts hold" if not bad else "; ".join(f"{k}: {len(v)} wrong" for k, v in bad.items()), flush=True)
    return 1 if bad else 0


if __name__ == "__main__": sys.exit(main())
