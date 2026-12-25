"""The panes beside a chat: diffs, files, the terminal and the browser."""
from journeys_runner import journey


def pane(j, name): j.ui.press(next(n for n in j.ui.tree().find("button:" + name) if n.y < 80))


def in_project(j, text):
    repo = j.run.seed_repo("verify-sample")
    j.run.ui.pick(repo)
    j.ui.press("button:Add a project")
    j.ui.press("button:~Choose")
    j.ui.press("button:~Add Project")
    j.until("the project is stored", lambda: j.run.sql("SELECT id FROM projects WHERE root_path = ?", repo))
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


@journey("Panes", needs="the file viewer")
def files_of_a_project(j):
    _, t = in_project(j, "Hello")
    pane(j, "Files")
    j.shows("README.md", called="the tree lists the files")
    j.ui.press("~README.md")
    j.shows("A repository to test with.", called="a file opens")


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
