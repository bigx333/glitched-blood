"""The panes beside a chat: diffs, files, the terminal and the browser."""
import fcntl, os, re, struct, time, zlib
from journeys_runner import journey
from ui import Failed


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
    for name in ("Unified", "Split", "Wrap", "Wrap", "Collapse", "Expand", "Toggle file list", "Toggle file list"):
        if not j.check(f"there is a button {name}", w.has("button:" + name)): continue
        w.press("button:" + name)
        drawn(name)
    w.move(1150, 600)
    w.event(6, 0, 0, round(-600 * 16))
    drawn("the wheel")
    j.picture("diff")


@journey("Panes", daemons=("ours",))
def a_comment_on_a_line_of_a_diff(j):
    """Typed at once, side by side and in one column, with the list of files open, in the pane as it opens and in a narrow one."""
    old = "".join(f"line {i}\n" for i in range(1, 41))
    repo, t = in_project(j, "Hello", {"list.txt": old.encode()})
    w = j.ui
    with open(folder(t, j) + "/list.txt", "w") as f: f.write(old.replace("line 5\n", "FIVE\n").replace("line 30\n", "THIRTY\n"))
    pane(j, "Diffs")
    w.press("button:Refresh diffs")
    j.shows("FIVE", limit=12)
    def field(): return next((n for n in w.settle().nodes if n.role == "field" and n.label == "Review comment"), None)
    def comments(how, name):
        """Points at line 5 and asks to comment on it, writes, and queues that with the button."""
        w.settle()
        n = next(n for n in w.tree().nodes if n.role == "field" and n.label == "New text")
        w.move(60, 500)
        w.move(n.x + 20, n.y + 32 + 3.5 * 19.5)
        w.settle()
        if how == "number": w.click(n.x + 20, n.y + 32 + 3.5 * 19.5)
        else: w.press("button:Line 5")
        w.settle()
        w.type("why " + name)
        f = field()
        j.check(f"{name}: the letters are in the field at once", f and f.value == "why " + name, f and f.value)
        j.check(f"{name}: there is room to write", f and f.w >= 120, f and f.w)
        j.picture("comment-" + name.replace(" ", "-"))
        w.press("button:Queue")
        j.check(f"{name}: its button takes it", not field())
    comments("button", "side by side")
    w.press("button:Unified")
    comments("number", "in one column")
    w.press("button:Split")
    edge = w.one("group:Resize tile panes")
    right = next(n for n in w.tree().nodes if n.role == "field" and n.label == "New text")
    w.drag(*edge.middle, right.x + right.w - 300, edge.middle[1])
    comments("button", "in a narrow pane")
    j.shows("3 queued inline comments")
    # Each way that one goes while it is in view. The app ended with some of them.
    def another(text):
        n = next(n for n in w.settle().nodes if n.role == "field" and n.label == "New text")
        w.move(60, 500)
        w.move(n.x + 20, n.y + 32 + 3.5 * 19.5)
        w.settle()
        w.press("button:Line 5")
        w.type(text)
        w.settle()
    another("no")
    w.key("Escape")
    j.check("Escape takes it away", not field())
    another("no")
    w.press("button:Cancel")
    j.check("Cancel takes it away", not field())
    w.press(next(n for n in w.tree().nodes if n.label.startswith("Remove queued comment")))
    j.shows("2 queued inline comments", called="one can be removed")
    w.press("button:Clear")
    j.shows("queued inline comment", gone=True, called="and all of them")
    another("Really?")
    w.key("Enter")
    j.check("Enter sends it", not field())
    j.shows("Really?", called="and it stays under its line")


@journey("Panes", daemons=("ours",))
def a_change_is_reverted_in_its_file(j):
    old = "".join(f"line {i}\r\n" for i in range(1, 41)).encode()
    repo, t = in_project(j, "Hello", {"list.txt": old, "run.sh": b"#!/bin/sh\n"})
    w, dir = j.ui, folder(t, j)
    def raw(name): return open(f"{dir}/{name}", "rb").read()
    new = old.replace(b"line 5\r", b"FIVE\r").replace(b"line 30\r", b"THIRTY\r")
    def refreshed(text):
        with open(dir + "/list.txt", "wb") as f: f.write(text)
        w.press("button:Refresh diffs")
        w.settle()
    def revert():
        """Points at the first change, under a header and three lines, and presses its Revert."""
        n = next(n for n in w.settle().nodes if n.role == "field" and n.label == "New text")
        w.move(60, 500)
        w.move(n.x + 90, n.y + 101)
        w.settle()
        w.press("button:Revert change")
        w.settle()
    pane(j, "Diffs")
    refreshed(new)
    j.shows("FIVE", limit=12)
    revert()
    j.shows("Revert this change in list.txt?", called="it asks first")
    w.press("button:Cancel")
    j.check("Cancel leaves the file alone", raw("list.txt") == new)
    revert()
    w.press("button:Revert")
    j.until("only that change goes back, with the file's line ends", lambda: raw("list.txt") == new.replace(b"FIVE", b"line 5"))
    j.shows("Change reverted", called="and it says so")
    j.shows("FIVE", gone=True, called="the diff is read again")
    j.check("the project's own copy stays as it was", open(repo + "/list.txt", "rb").read() == old)
    w.press("button:Undo")
    j.until("Undo brings it back to the byte", lambda: raw("list.txt") == new)
    j.shows("FIVE", called="and into the diff")
    # Somebody else wrote it since.
    with open(dir + "/list.txt", "wb") as f: f.write(b"first\r\n" + new)
    revert()
    w.press("button:Revert")
    j.shows("File has changed", called="a file that changed since is left alone")
    j.check("and has what was written", raw("list.txt") == b"first\r\n" + new)
    j.shows("first", called="the diff shows it now")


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


@journey("Panes")
def a_file_tab_with_unsaved_text_asks_before_it_closes(j):
    _, t = in_project(j, "Hello", {"note.txt": b"one"})
    w = j.ui
    asked = lambda: w.has("text:~Save changes to")
    typed = lambda: next((n.value for n in w.settle().nodes if n.role == "field" and n.label == "Code editor"), "")
    def opened():
        pane(j, "Files")
        w.press("~note.txt")
        text = next(n for n in w.settle().nodes if n.role == "field" and n.label == "Code editor")
        w.click(text.x + 200, text.y + 8)
        w.key("Cmd+Right")
    opened()
    w.press("button:Close note.txt")
    j.check("without edits the tab closes at once", not asked() and not w.has("button:Close note.txt"))
    opened()
    w.type(" two")
    w.press("button:Close note.txt")
    j.shows('Save changes to "note.txt"?', called="with edits it asks first")
    j.picture("the question")
    w.press("button:Cancel")
    j.check("Cancel keeps the tab and the text", w.has("button:Close note.txt") and typed() == "one two" and on_disk(t, j, "note.txt") == "one")
    w.press("button:Close note.txt")
    w.press("button:Discard")
    j.check("Discard closes it and writes nothing", not asked() and not w.has("button:Close note.txt") and on_disk(t, j, "note.txt") == "one")
    opened()
    w.type(" three")
    w.settle()
    with open(f"{folder(t, j)}/note.txt", "w") as f: f.write("theirs")
    w.press("button:Close note.txt")
    w.press("button:Save", limit=5)
    j.shows("conflict", called="a file that changed meanwhile isn't overwritten, and the question says why")
    j.check("and has what was written", on_disk(t, j, "note.txt") == "theirs")
    w.press("button:Cancel")
    j.check("the tab and the text are still there", w.has("button:Close note.txt") and typed() == "one three")
    with open(f"{folder(t, j)}/note.txt", "w") as f: f.write("one")
    w.press("button:Close note.txt")
    w.press("button:Save", limit=5)
    j.until("Save writes it", lambda: on_disk(t, j, "note.txt") == "one three")
    j.check("and the tab closes", not asked() and not w.has("button:Close note.txt"))


@journey("Panes")
def a_file_keeps_its_line_ends_and_what_was_typed(j):
    _, t = in_project(j, "Hello", {"mixed.txt": b"one\r\ntwo\nthree\r\n"})
    w = j.ui
    def raw(): return open(f"{folder(t, j)}/mixed.txt", "rb").read()
    pane(j, "Files")
    w.press("~mixed.txt")
    j.shows("three")
    text = next(n for n in w.settle().nodes if n.role == "field" and n.label == "Code editor")
    w.click(text.x + 200, text.y + 8)
    w.key("Cmd+Right")
    w.type("!")
    w.key("Cmd+S")
    j.until("a line typed at keeps its end, and so do the others", lambda: raw() == b"one!\r\ntwo\nthree\r\n")
    w.type("mine")
    w.settle()
    with open(f"{folder(t, j)}/mixed.txt", "wb") as f: f.write(b"theirs\n")
    w.key("Cmd+S")
    j.shows("Save failed", called="a file changed on the disk isn't overwritten")
    j.check("the disk keeps it", raw() == b"theirs\n")
    w.press("button:Reload file")
    w.press("button:Discard")
    j.shows("theirs", called="Reload shows it, once what was typed is given up")
    w.click(text.x + 200, text.y + 8)
    w.key("Cmd+Z")
    j.shows("mine", called="and undoing brings back what was typed")


@journey("Panes", daemons=("ours",))
def files_while_the_daemon_is_gone(j):
    _, t = in_project(j, "Hello")
    with open(folder(t, j) + "/new-here.txt", "w") as f: f.write("Read again.\n")
    # The app starts another at once, so the journey takes the daemon's lock, and with it its place.
    with open(j.run.data + "/daemon.lock", "r+") as lock:
        for _ in range(8):
            j.run.stop_daemon()
            try: fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB); break
            except BlockingIOError: j.run.state["daemon_pid"] = j.run.status().get("pid") or 0
        else: raise Failed("the daemon's lock is never free")
        pane(j, "Files")
        # As in the original: the folder on this Mac is only read by an app that has no client for a daemon.
        j.shows("client not connected", called="the pane says that the daemon is gone")
    s = j.until("the app starts another one", lambda: (x := j.run.status()).get("ready") and x, limit=20)
    if s: j.run.state["daemon_pid"] = s["pid"]; j.run.save()
    def listed():
        w = j.ui.settle()
        if any("new-here.txt" in n.label for n in w.nodes): return True
        for n in w.find("button:Refresh")[:1]: j.ui.press(n)
        return False
    j.until("once it is back, Refresh lists the files", listed)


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
    try_editor(j, next(n for n in j.ui.tree().find("field:Code editor") if n.h > 200))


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


def scrolled(w, name, pitch):
    """How far a list or text in the side pane has gone up, by a line whose name has its number: `name` is the pattern, `pitch` how far such lines are apart."""
    for _ in range(20):
        seen = [(n.y, int(m[1])) for n in w.tree().nodes if n.x > 900 and 160 < n.y < 700 and (m := re.search(name, n.label))]
        if seen: return min(seen)[1] * pitch - min(seen)[0]
        time.sleep(0.05)
    raise Failed(f"no line like {name!r}")


def paragraphs_apart(w):
    w.settle()
    y = {int(m[1]): n.y for n in w.tree().nodes if n.x > 900 and (m := re.search(r"^Paragraph (\d+)", n.label))}
    return (y[8] - y[1]) / 7


def scrolls_by_keys(j, what, where, focus=None):
    """Each key scrolls it: with nothing focused it is what the pointer is over, else what is around the focus. `where` says how far it is scrolled."""
    w = j.ui
    at = lambda: (w.settle(), where())[1]
    def key(name):
        w.key(name)
        return at()
    w.move(1180, 520)
    if focus: focus()
    how = f"{what}, with the focus in it" if focus else f"{what}, under the pointer"
    top = key("Home")
    page = key("PageDown") - top
    j.check(f"{how}: Page Down goes on by a page", page > 200, page)
    # A button that still has the focus is what Space presses.
    space, back_space = ("Space", "Shift+Space") if focus else ("PageDown", "PageUp")
    two = key(space) - top
    j.check(f"{how}: so does {space}", abs(two - 2 * page) < 4, (page, two))
    line = key("Down") - top - two
    j.check(f"{how}: Down goes on by a line", abs(line - 40) < 3, line)
    j.check(f"{how}: Up goes back", abs(key("Up") - top - two) < 3)
    back = key("PageUp") - top
    j.check(f"{how}: Page Up goes back by a page", abs(back - page) < 4, (page, back))
    j.check(f"{how}: and {back_space}", abs(key(back_space) - top) < 4)
    j.check(f"{how}: End goes to the end", key("End") - top > two)
    j.check(f"{how}: Home goes to the start", abs(key("Home") - top) < 3)


@journey("Panes", daemons=("ours",))
def panes_scroll_by_the_keys(j):
    """Nothing here is a Tab stop for its keys: those that nobody takes scroll it."""
    guide = "# Guide\n\n" + "\n\n".join(f"Paragraph {i} says something about part {i} of the guide." for i in range(120))
    repo, t = in_project(j, "Hello", {"guide.md": guide.encode(), "many.txt": LINES[:4000]})
    w = j.ui
    pane(j, "Files")
    w.press("~guide.md")
    w.press("button:Preview")
    pane(j, "guide.md")  # Home would choose the first of the two segments
    w.settle()
    pitch = paragraphs_apart(w)
    page = lambda: scrolled(w, r"^Paragraph (\d+)", pitch)
    scrolls_by_keys(j, "a Markdown preview", page)
    def in_text():
        w.click(1100, 300)
    scrolls_by_keys(j, "a Markdown preview", page, in_text)
    w.click(1100, 300, times=2)
    w.key("Cmd+C")
    j.until("a word picked with two clicks is copied", lambda: w.clipboard().strip() and w.clipboard().strip() in guide)
    path = folder(t, j) + "/many.txt"
    with open(path, "a") as f: f.write("".join(f"added {i}\n" for i in range(300)))
    pane(j, "Diffs")
    if w.has("button:Refresh diffs"): w.press("button:Refresh diffs")
    j.shows("added 3", limit=12, called="the diff shows the new lines")
    def line():
        """The number of the line in the middle, which a click there and Command+C copy."""
        w.click(1385, 420)
        w.key("Cmd+C")
        w.settle()
        time.sleep(0.2)
        for _ in range(40):
            m = re.match(r"added (\d+)\n$", w.clipboard())
            if m: return int(m[1])
            time.sleep(0.05)
        return -1
    first = line()
    pane(j, "Diffs")  # the focus is on the tab, and the pointer over the diff
    w.move(1385, 420)
    w.key("PageDown")
    page = line() - first
    j.check("Page Down scrolls the diff under the pointer by a page", 25 < page < 45, page)
    w.key("Cmd+Up")
    w.key("PageDown")
    w.key("PageDown")
    w.key("Shift+Down")
    w.key("Shift+Down")
    w.key("Cmd+C")
    j.until("in it, the keys move its caret, and Shift selects", lambda: re.fullmatch(r"added \d+\nadded \d+\n", w.clipboard()))
    w.key("Cmd+Up")
    j.equal("and the view goes with the caret", line(), first)
    w.key("Shift+Tab")
    j.check("Shift+Tab goes to the line between the columns", w.tree().by_id[w.settle().focus].label == "Divider", w.tree().focus)
    w.key("Shift+Tab")
    j.check("and on to the old text", w.tree().by_id[w.settle().focus].label == "Old text", w.tree().focus)
    w.key("Cmd+A")
    w.key("Cmd+C")
    j.until("which has its own caret", lambda: "added" not in w.clipboard() and w.clipboard().startswith("line 453\n"))
    w.click(1385, 420)
    w.key("Cmd+A")
    w.key("Cmd+C")
    j.until("a diff's text is copied", lambda: "added 299" in w.clipboard())


@journey("Panes", daemons=("ours",))
def a_long_line_in_a_diff_scrolls_sideways(j):
    """The bar over a side lets presses on the text through, and moves that side alone."""
    repo, t = in_project(j, "Hello", {"wide.txt": b"start\n"})
    w = j.ui
    with open(folder(t, j) + "/wide.txt", "a") as f: f.write("".join(f"line {i} " + "goes on and on " * 12 + "\n" for i in range(80)))
    pane(j, "Diffs")
    if w.has("button:Refresh diffs"): w.press("button:Refresh diffs")
    j.shows("line 3 goes on", limit=12, called="the diff shows the new lines")
    w.click(1385, 420)
    w.key("Cmd+A")
    w.key("Cmd+C")
    j.until("text under the bar can be picked and copied", lambda: "line 79 goes on" in w.clipboard())
    seen = f"{j.run.state['evidence']}/before.png", f"{j.run.state['evidence']}/after.png"
    w.move(1385, 884)
    w.settle()
    w.shot(seen[0])
    w.drag(1335, 884, 1375, 884)
    w.settle()
    w.shot(seen[1])
    j.check("the bar moves the text", open(seen[0], "rb").read() != open(seen[1], "rb").read())


@journey("Panes", daemons=("ours",))
def an_issue_and_a_captains_issues_scroll_by_the_keys(j):
    repo = j.run.seed_repo("verify-sample")
    j.ui.press("button:Add a project")
    project = j.add_project(repo)
    made = j.run.call("captain.create", title="Keeper", projectId=project["id"], meta={"alias": "Keeper"})
    cap = made.get("thread", made)["id"]
    long = "\n\n".join(f"Paragraph {i} of the description." for i in range(120))
    for i in range(90): j.run.call("issue.create", title=f"Issue number {i}", captainId=cap, description=long)
    w = j.ui
    w.press("button:~Keeper")
    j.until("the Overview has the button", lambda: [n for n in w.tree().find("button:Issues") if n.x > 900])
    w.press(next(n for n in w.tree().find("button:Issues") if n.x > 900))
    j.until("the list shows them", lambda: w.tree().find("~Issue number 3"))
    row = lambda: scrolled(w, r"^CAP-\d+ Issue number (\d+)", 41)
    scrolls_by_keys(j, "a Captain's issues", row)
    w.press(next(n for n in w.tree().nodes if n.role == "button" and n.x > 900 and "Issue number" in n.label))
    w.settle()
    pitch = paragraphs_apart(w)
    sheet = lambda: scrolled(w, r"^Paragraph (\d+)", pitch)
    scrolls_by_keys(j, "an issue", sheet)
    scrolls_by_keys(j, "an issue", sheet, lambda: w.click(1100, 480))
