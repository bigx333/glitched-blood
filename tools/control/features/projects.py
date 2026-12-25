"""Projects: adding a folder, and starting a thread in it."""
import os
from journeys_runner import journey


@journey("Projects")
def add_a_project(j):
    repo, w = j.run.seed_repo("verify-sample"), j.ui
    w.press("button:Add a project")
    j.picture("add project")
    w.press("button:Folder") if w.has("button:Folder") else None
    j.run.ui.pick(repo)
    w.press("button:~Choose")
    j.check("the picked folder is in the field", repo in w.tree().text(), w.tree().text()[-500:])
    w.press("button:~Add Project")
    row = j.until("it is stored", lambda: j.run.sql("SELECT * FROM projects WHERE root_path = ?", repo))
    if row: j.equal("with its branch", row[0]["default_branch"], "main")
    j.shows("verify-sample", called="Home offers it")
    t = j.thread("[tool] In the project")
    j.turn(t["id"])
    j.check("the thread belongs to the project", row and t["project_id"] == row[0]["id"], t)
    start = [x["start"] for x in j.run.heard() if "start" in x and "--print" in x["start"]["argv"]]
    j.check("the agent worked in the project or a worktree of it", os.path.exists(start[-1]["cwd"] + "/README.md") and "edited by claude" in open(start[-1]["cwd"] + "/notes.txt").read(), start[-1]["cwd"])
