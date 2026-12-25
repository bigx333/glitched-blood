"""Projects: adding a folder, and starting a thread in it."""
import os
from journeys_runner import journey


@journey("Projects")
def add_a_project(j):
    repo, w = j.run.seed_repo("verify-sample"), j.ui
    w.press("button:Add a project")
    j.picture("add project")
    row = j.add_project(repo)
    if row: j.equal("with its branch", row["default_branch"], "main")
    j.shows("verify-sample", called="Home offers it")
    t = j.thread("[tool] In the project")
    j.turn(t["id"])
    j.check("the thread belongs to the project", row and t["project_id"] == row["id"], t)
    start = [x["start"] for x in j.run.heard() if "start" in x and "--print" in x["start"]["argv"]]
    j.check("the agent worked in the project or a worktree of it", os.path.exists(start[-1]["cwd"] + "/README.md") and "edited by claude" in open(start[-1]["cwd"] + "/notes.txt").read(), start[-1]["cwd"])
