"""Every long list on the pages scrolls by the keys, without being a Tab stop for it."""
import json
import os
import re
from journeys_runner import journey
from ui import Failed

QUIET = (760, 58)  # the header above a page, where nothing scrolls


class Rows:
    """How far a list is scrolled, by rows whose names have a number: `name` is the pattern, `left` and `right` where they start and end."""
    def __init__(self, j, name, left, right, roles=("button", "item")):
        self.j, self.w, self.name, self.left, self.right, self.roles = j, j.ui, name, left, right, roles
        seen = self.seen()
        for _ in range(100):
            if len(seen) > 5: break
            self.w.settle()
            seen = self.seen()
        else: raise Failed(f"no rows like {name!r} from {left} to {right}: {seen}")
        order = sorted(seen, key=seen.get)
        self.pitch = (seen[order[5]] - seen[order[1]]) / 4
        self.sign = 1 if order[5] > order[1] else -1

    def seen(self):
        out = {}
        for n in self.w.tree().nodes:
            m = re.search(self.name, n.label) if n.role in self.roles and self.left <= n.x < self.right and 90 < n.y < 880 else None
            if m: out[int(m[1])] = min(n.y, out.get(int(m[1]), 9999))
        return out

    def at(self):
        self.w.settle()
        seen = self.seen()
        if not seen: raise Failed(f"no rows like {self.name!r} show any more")
        n = min(seen, key=seen.get)
        return self.sign * n * self.pitch - seen[n]

    def key(self, name):
        self.w.key(name)
        return self.at()

    def focused(self):
        t = self.w.tree()
        n = t.by_id.get(t.focus)
        return n if n and self.left <= n.x < self.right and re.search(self.name, n.label) else None


def goes(j, how, r, back_from_end=True):
    top = r.key("Home")
    page = r.key("PageDown") - top
    j.check(f"{how}: Page Down goes on by a page", page > 150, page)
    line = r.key("Down") - top - page
    j.check(f"{how}: Down goes on by a line", abs(line - 40) < 3, line)
    j.check(f"{how}: Up goes back", abs(r.key("Up") - top - page) < 3)
    j.check(f"{how}: Page Up goes back by a page", abs(r.key("PageUp") - top) < 4)
    j.check(f"{how}: End goes to the end", (end := r.key("End") - top) > page * 1.5, (page, end))
    if back_from_end: j.check(f"{how}: Home goes to the start", abs((back := r.key("Home") - top)) < 3, back)


def scrolls(j, what, r, before, over):
    """`before` is the control that Tab goes on from to a row, `over` a point in the list."""
    w = j.ui
    w.click(*QUIET)
    w.move(*over)
    t = w.settle()
    j.check(f"{what}: nothing has the focus", not t.by_id.get(t.focus), t.by_id.get(t.focus) and t.by_id[t.focus].line())
    goes(j, f"{what}, under the pointer", r)
    on = to_row(w, r, before)
    if not j.check(f"{what}: Tab comes to a row", on): return
    w.move(*QUIET)
    goes(j, f"{what}, with the focus on a row", r, back_from_end=False)  # a_row_far_out_of_view_keeps_the_focus


def to_row(w, r, before):
    w.press(before)
    for _ in range(80):
        w.key("Tab")
        if n := r.focused(): return n
    return None


def page(j, name): j.ui.press(next(n for n in j.ui.tree().find("button:" + name) if n.x < 20))


@journey("Lists", daemons=("ours",))
def threads_and_automations_scroll_by_the_keys(j):
    for i in range(70):
        j.run.call("thread.create", title=f"Thread number {i}", providerId="claude", modelId="sonnet")
        j.run.call("automation.create", name=f"Automation number {i}", prompt="Say hello", cronExpr="0 9 * * *", enabled=False)
    page(j, "Threads")
    scrolls(j, "Threads", Rows(j, r"Thread number (\d+)", 240, 700), "field:~Search threads", (800, 500))
    page(j, "Automations")
    scrolls(j, "Automations", Rows(j, r"Automation number (\d+)", 240, 700), "field:~Search automations", (800, 500))


@journey("Lists", daemons=("ours",))
def issues_and_their_board_scroll_by_the_keys(j):
    for i in range(70): j.run.call("issue.create", title=f"Issue number {i}")
    page(j, "Issues")
    scrolls(j, "Issues", Rows(j, r"Issue number (\d+)", 240, 700), "field:~Search issues", (800, 500))
    j.ui.press("button:Board")
    r = Rows(j, r"Issue number (\d+)", 250, 1440)
    first = next(n for n in j.ui.tree().nodes if n.x > 250 and re.search(r.name, n.label))
    scrolls(j, "a column of the board", r, "field:~Search issues", (first.x + 60, 520))


@journey("Lists", daemons=("ours",))
def pull_requests_and_their_files_scroll_by_the_keys(j):
    repo = j.run.seed_repo("alpha")
    j.run.publish(repo)
    path = j.run.dir + "/gh.json"
    gh = json.load(open(path))
    one = gh["pulls"][0]
    gh["pulls"] = [{**one, "number": 100 + i, "title": f"Pull number {i}", "url": f"https://github.com/octo/alpha/pull/{100 + i}", "changedFiles": 70} for i in range(70)]
    gh["diff"] = "".join(f"diff --git a/src/file{i}.txt b/src/file{i}.txt\nindex 1111111..2222222 100644\n--- a/src/file{i}.txt\n+++ b/src/file{i}.txt\n@@ -1 +1,2 @@\n one\n+two\n" for i in range(70))
    json.dump(gh, open(path, "w"))
    w = j.ui
    w.press("button:Add a project")
    j.add_project(repo)
    page(j, "Pull requests")
    j.shows("Pull number", limit=15, called="the pull requests are listed")
    scrolls(j, "Pull requests", Rows(j, r"Pull number (\d+)", 240, 700), "field:~Filter PRs", (800, 500))
    w.press(next(n for n in w.tree().nodes if n.role == "button" and "Pull number" in n.label and n.x > 240))
    w.press("button:~Diff (")
    j.until("the changed files show", lambda: [n for n in w.tree().nodes if n.role == "button" and re.search(r"file\d+\.txt", n.label)])
    first = next(n for n in w.tree().nodes if n.role == "button" and re.search(r"file\d+\.txt", n.label))
    scrolls(j, "Changed Files", Rows(j, r"file(\d+)\.txt", first.x - 1, first.x + 1), "button:~Diff (", (first.x + 40, 600))


@journey("Lists", daemons=("ours",))
def drive_scrolls_by_the_keys(j):
    for i in range(70):
        j.run.call("memory.save", scope="user", file=f"topic-{i}.md", title=f"Topic number {i}", body="Text.")
        os.makedirs(f"{j.run.data}/skills/skill-{i:02d}")
        with open(f"{j.run.data}/skills/skill-{i:02d}/SKILL.md", "w") as f: f.write(f"---\nname: Skill number {i:02d}\ndescription: About it\n---\n\nText.\n")
    v = j.run.call("drive.volumeCreate", scope="user", name="Docs")
    for i in range(70): j.run.call("drive.write", volumeId=v["id"], path=f"file-{i:02d}.txt", content="Text.\n", message=f"Change number {i}")
    j.restart()
    w = j.ui
    page(j, "Drive")
    w.press("button:~Memory")
    scrolls(j, "Memory topics", Rows(j, r"Topic number (\d+)", 240, 560), "button:New Topic", (400, 500))
    w.press("button:~Skills")
    scrolls(j, "Skills", Rows(j, r"Skill number (\d+)", 240, 560), "button:Check updates", (400, 500))
    w.press("button:Files")
    r = Rows(j, r"Change number (\d+)", 1100, 1440, ("text",))
    w.click(*QUIET)
    w.move(1300, 500)
    goes(j, "Volume History, under the pointer", r)

    # The file tree keeps its own keys: they move the choice, and the list only follows it.
    r = Rows(j, r"file-(\d+)\.txt", 240, 520)
    w.click(*QUIET)
    w.move(380, 500)
    goes(j, "the file tree, under the pointer", r)
    w.press("~file-03.txt")
    chosen = lambda: (n := r.focused()) and int(re.search(r.name, n.label)[1])
    start = r.at()
    def moves(key, to):
        at = r.key(key)
        j.equal(f"in the file tree {key} goes to file {to}", chosen(), to)
        return at
    j.check("and Down doesn't scroll a row that shows", abs(moves("Down", 4) - start) < 1)
    j.check("nor does Up", abs(moves("Up", 3) - start) < 1)
    j.check("End brings the last row into view", moves("End", 69) - start > 300)
    j.check("Home brings the first back", abs(moves("Home", 0) - start) < 1)
    r.key("PageDown")
    j.check("Page Down goes on by a page of rows", (chosen() or 0) > 8, chosen())
    moves("Home", 0)
    # One Tab stop: from the row Tab leaves the tree, and comes back to it.
    w.key("Tab")
    j.check("Tab leaves the tree", r.focused() is None, r.focused() and r.focused().line())
    w.key("Shift+Tab")
    j.equal("Shift+Tab comes back to the chosen row", chosen(), 0)


@journey("Lists", daemons=("ours",), needs="pkg/ui: the focus is lost when a list no longer draws the row that has it")
def a_row_far_out_of_view_keeps_the_focus(j):
    """In the original every row stays, so the keys and Tab go on from the row that has the focus, however far away it is."""
    for i in range(70): j.run.call("memory.save", scope="user", file=f"topic-{i}.md", title=f"Topic number {i}", body="Text.")
    w = j.ui
    page(j, "Drive")
    w.press("button:~Memory")
    r = Rows(j, r"Topic number (\d+)", 240, 560)
    top = r.key("Home")
    to_row(w, r, "button:New Topic")
    w.key("Down")
    w.move(*QUIET)
    r.key("End")
    t = w.tree()
    j.check("something in the list still has the focus", t.by_id.get(t.focus), "nothing has it")
    j.check("Home goes back to the start", abs((at := r.key("Home") - top)) < 3, at)
    r.key("End")
    w.key("Tab")
    t = w.tree()
    n = t.by_id.get(t.focus)
    j.check("Tab goes on in the page, not from the window's start", n and n.x > 240, n and n.line())
