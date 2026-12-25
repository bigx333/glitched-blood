"""The panes beside a chat: diffs, files, the terminal and the browser."""
import os, struct, time, zlib
from journeys_runner import journey


def pane(j, name): j.ui.press(next(n for n in j.ui.tree().find("button:" + name) if n.y < 80))


def in_project(j, text, files={}):
    repo = j.run.seed_repo("verify-sample")
    for name, data in files.items():
        with open(f"{repo}/{name}", "wb") as f: f.write(data)
    if files:
        j.run.git(repo, "add", "-A")
        j.run.git(repo, "commit", "-q", "-m", "More files")
    j.ui.press("button:Add a project")
    j.add_project(repo)
    j.shows("verify-sample")
    t = j.thread(text)
    j.turn(t["id"])
    return repo, t


@journey("Panes")
def diffs_of_a_project(j):
    _, t = in_project(j, "[tool] Edit")
    j.shows("+1", called="the diff stat counts the new line")
    pane(j, "Diffs")
    j.shows("notes.txt", called="the changed file is listed")
    j.shows("edited by claude", called="and the new line shown")


@journey("Panes")
def the_diff_viewer(j):
    """A long change, shown every way there is. Each must be drawn at once, without a redraw."""
    repo, t = in_project(j, "Hello", {"long.txt": LINES[:20000]})
    w = j.ui
    path = folder(t, j) + "/long.txt"
    old = open(path).read().split("\n")
    with open(path, "w") as f: f.write("\n".join(l + " changed, and long enough to need a second line in half a pane" if i % 7 == 0 else l for i, l in enumerate(old)))
    pane(j, "Diffs")
    if w.has("button:Refresh diffs"): w.press("button:Refresh diffs")
    j.shows("long.txt", limit=12)
    j.shows("changed, and long enough", called="the change shows")
    def drawn(what):
        time.sleep(0.3)
        left = w.undrawn()
        j.check(f"{what} is drawn at once", not left, f"a redraw changes {left}")
    w.undrawn()
    for name in ("Unified", "Split", "Wrap", "Wrap", "Collapse", "Collapse", "Toggle file list", "Toggle file list"):
        if not j.check(f"there is a button {name}", w.has("button:" + name)): continue
        w.press("button:" + name)
        drawn(name)
    w.move(1150, 600)
    w.event(6, 0, 0, round(-600 * 16))
    drawn("the wheel")
    j.picture("diff")


@journey("Panes")
def files_of_a_project(j):
    _, t = in_project(j, "Hello")
    pane(j, "Files")
    j.shows("README.md", called="the tree lists the files")
    j.ui.press("~README.md")
    j.shows("A repository to test with.", called="a file opens")


def folder(t, j): return j.run.sql("SELECT path FROM worktrees WHERE thread_id = ?", t["id"])[0]["path"]


def on_disk(t, j, name):
    """The thread's own copy of a file, in its worktree."""
    return open(f"{folder(t, j)}/{name}").read()


@journey("Panes")
def edit_a_file(j):
    repo, t = in_project(j, "Hello")
    w = j.ui
    pane(j, "Files")
    w.press("~README.md")
    j.shows("A repository to test with.")
    text = next(n for n in w.settle().nodes if "A repository to test with." in n.label + n.value)
    w.click(text.x + min(text.w, 200) / 2, text.y + min(text.h, 70) - 4)
    w.key("Cmd+Down")
    w.type("Edited by hand")
    w.settle()
    j.shows("Edited by hand", called="what is typed shows")
    j.check("nothing is written yet", "Edited by hand" not in on_disk(t, j, "README.md"))
    w.key("Cmd+S")
    j.until("⌘S writes the file", lambda: "Edited by hand" in on_disk(t, j, "README.md"))
    j.check("the project's own copy stays as it was", "Edited by hand" not in open(repo + "/README.md").read())
    w.press("button:Preview")
    j.shows("Edited by hand", called="the preview has it")
    j.drawn("button:Save", "button:Preview")
    pane(j, "Diffs")
    j.shows("README.md", called="the diffs list the file")


def red_square(side=64):
    """A PNG, made by hand so that nothing has to be installed."""
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = (b"\0" + b"\xe0\x20\x30" * side) * side
    return b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", side, side, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(rows)) + part(b"IEND", b"")


@journey("Panes")
def tables_pictures_and_binaries(j):
    in_project(j, "Hello", {"people.csv": b"name,town\nAda,London\n\"Lovelace, A.\",Paris\n", "square.png": red_square(), "blob.bin": bytes(range(256)) * 8, "long.txt": b"".join(b"line %d\n" % i for i in range(5000))})
    w = j.ui
    def open_file(name):
        pane(j, "Files")
        w.press("~" + name)
        w.settle()
    open_file("people.csv")
    if w.has("button:Table"): w.press("button:Table")
    j.shows("Lovelace, A.", called="a table keeps a comma inside quotes")
    first = lambda: min((n for n in w.settle().nodes if n.role == "text" and n.label in ("Ada", "Lovelace, A.") and n.x > 880), key=lambda n: n.y).label
    was = first()
    title = next(n for n in w.tree().nodes if n.label == "name" and n.x > 880 and n.y < 200)
    w.press(title)
    w.press(title) if first() == was else None
    j.check("a click on a title sorts", first() != was, first())
    j.picture("table")
    open_file("square.png")
    j.picture("picture")
    path = f"{j.run.state['evidence']}/square.png"
    w.shot(path)
    j.check("a picture is drawn", w.count_color(path, (0xE0, 0x20, 0x30)) > 500, "no red pixels")
    open_file("blob.bin")
    j.check("a binary isn't shown as text to save", not [n for n in w.settle().find("button:Save") if "disabled" not in n.flags], w.tree().text()[-300:])
    j.picture("binary")


LINES = b"".join(b"line %d\n" % i for i in range(5000))


def try_editor(j, editor):
    """Moves through a file of 5,000 lines every way there is. Each must be drawn at once, without a redraw."""
    w = j.ui
    def drawn(what):
        time.sleep(0.3)
        left = w.undrawn()
        j.check(f"{what} is drawn at once", not left, f"a redraw changes {left}")
        path = f"{j.run.state['evidence']}/{what.replace(' ', '-')}.png"
        w.shot(path)
        return w.part(path, editor)
    w.undrawn()
    top = drawn("the open file")
    w.click(editor.x + 80, editor.y + 200)
    drawn("a click")
    w.key("Cmd+Down")
    end = drawn("⌘↓")
    j.check("⌘↓ goes elsewhere", end != top)
    w.key("Cmd+Up")
    j.check("⌘↑ leaves the end", drawn("⌘↑") != end)
    for key in ("PageDown", "Down"):
        w.key(key)
        drawn(key)
    w.key("Cmd+F")
    if j.check("⌘F opens Find", w.has("field:Find")):
        before = drawn("Find")
        w.type("line 4321")
        w.settle()
        j.check("Find goes to what it found", drawn("a match") != before)
        w.key("Escape")
        j.check("Escape closes it", not w.has("field:Find"))
    w.key("Ctrl+G")
    if j.check("⌃G opens Go to line", w.has("field:Go to line")):
        before = drawn("Go to line")
        w.type("2500")
        w.key("Enter")
        j.check("Go to line goes there", drawn("line 2500") != before)
    before = drawn("rest")
    w.move(editor.x + 80, editor.y + 200)
    w.event(6, 0, 0, round(-400 * 16))
    j.check("the wheel scrolls", drawn("the wheel") != before)


@journey("Panes")
def the_editor_follows_the_caret(j):
    in_project(j, "Hello", {"long.txt": LINES})
    pane(j, "Files")
    j.ui.press("~long.txt")
    j.shows("line 0")
    j.ui.settle()
    try_editor(j, [n for n in j.ui.tree().nodes if n.label == "long.txt" and n.h > 200][-1])


@journey("Panes")
def terminal(j):
    """What the shell shows isn't in the accessibility tree, so its commands leave files."""
    _, t = in_project(j, "Hello")
    w = j.ui
    w.press(next(n for n in w.tree().find("button:Shell")))
    j.shows("Connected", called="a shell starts")
    w.settle()
    out = lambda name: on_disk(t, j, name).strip() if os.path.exists(folder(t, j) + "/" + name) else ""
    w.click(1150, 500)  # it has no focus when it opens, as in the original
    w.settle()
    w.type("echo $((40+2)) > typed")
    w.key("Enter")
    j.until("after a click it takes commands, in the thread's own folder", lambda: out("typed") == "42")
    w.type("seq 1 3000; echo done > long")
    w.key("Enter")
    j.until("a long output ends", lambda: out("long") == "done")
    time.sleep(0.5)
    left = w.undrawn()
    j.check("and is drawn at once", not left, f"a redraw changes {left}")
    w.type("sleep 60")
    w.key("Enter")
    time.sleep(0.5)
    w.key("Ctrl+C")
    w.type("echo $? > stopped")
    w.key("Enter")
    j.until("⌃C stops a command", lambda: out("stopped") == "130")
    j.picture("shell")


@journey("Panes")
def overview_todos(j):
    t = j.thread("Hello")
    j.turn(t["id"])
    a = j.run.mcp("todos_set", {"todos": [{"title": "Write the test", "status": "in_progress"}, {"title": "Run it", "status": "pending"}]}, thread=t["id"])
    j.check("the tool takes them", "error" not in a, a)
    j.shows("Write the test", called="the agent's todos show up by themselves")
