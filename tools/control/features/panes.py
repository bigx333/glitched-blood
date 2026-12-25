"""The panes beside a chat: diffs, files, the terminal and the browser."""
from journeys_runner import journey


def pane(j, name): j.ui.press(next(n for n in j.ui.tree().find("button:" + name) if n.y < 80))


def in_project(j, text):
    repo = j.run.seed_repo("verify-sample")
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


@journey("Panes", needs="terminal pane")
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
