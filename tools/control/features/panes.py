"""The panes beside a chat: diffs, files, the terminal and the browser."""
import struct, time, zlib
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
def files_of_a_project(j):
    _, t = in_project(j, "Hello")
    pane(j, "Files")
    j.shows("README.md", called="the tree lists the files")
    j.ui.press("~README.md")
    j.shows("A repository to test with.", called="a file opens")


def on_disk(t, j, name):
    """The thread's own copy of a file: in its worktree, or in the project."""
    w = j.run.sql("SELECT path FROM worktrees WHERE thread_id = ?", t["id"])
    return open(f"{w[0]['path']}/{name}").read()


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
    j.picture("table")
    open_file("square.png")
    j.picture("picture")
    path = f"{j.run.state['evidence']}/square.png"
    w.shot(path)
    j.check("a picture is drawn", w.count_color(path, (0xE0, 0x20, 0x30)) > 500, "no red pixels")
    open_file("blob.bin")
    j.check("a binary isn't shown as text to save", not [n for n in w.settle().find("button:Save") if "disabled" not in n.flags], w.tree().text()[-300:])
    j.picture("binary")


@journey("Panes")
def the_editor_follows_the_caret(j):
    """What a key does must be drawn by itself, not only once the pointer moves."""
    in_project(j, "Hello", {"long.txt": b"".join(b"line %d\n" % i for i in range(5000))})
    w = j.ui
    pane(j, "Files")
    w.press("~long.txt")
    j.shows("line 0")
    w.settle()
    editor = [n for n in w.tree().nodes if n.label == "long.txt" and n.h > 200][-1]
    w.undrawn()
    w.click(editor.x + 80, editor.y + 200)
    for key in ("", "Cmd+Down", "Cmd+Up", "PageDown", "Down"):
        if key: w.key(key)
        time.sleep(0.5)
        left = w.undrawn()
        j.check(f"{key or 'a click'} is drawn at once", not left, f"a redraw changes {left}")


@journey("Panes", needs="the app doesn't pass on the daemon's terminal news yet")
def terminal(j):
    _, t = in_project(j, "Hello")
    j.ui.press("key=shell") if j.ui.has("key=shell") else j.ui.press(next(n for n in j.ui.tree().find("button:Shell")))
    j.ui.settle()
    j.ui.type("echo $((40+2))-shell")
    j.ui.key("Enter")
    j.shows("42-shell", called="the shell answers")


@journey("Panes")
def overview_todos(j):
    t = j.thread("Hello")
    j.turn(t["id"])
    a = j.run.mcp("todos_set", {"todos": [{"title": "Write the test", "status": "in_progress"}, {"title": "Run it", "status": "pending"}]}, thread=t["id"])
    j.check("the tool takes them", "error" not in a, a)
    j.shows("Write the test", called="the agent's todos show up by themselves")
