"""Issues, pull requests and automations."""
from journeys_runner import journey


def open_issues(j):
    j.ui.press(next(n for n in j.ui.tree().find("button:Issues") if n.x < 20))
    j.ui.one("button:New Issue")


def make(j, title, about="", who=""):
    j.ui.press(next(n for n in j.ui.tree().find("button:New Issue")))
    j.ui.fill("field:Issue title...", title)
    if about: j.ui.press("~Description (Markdown supported)"); j.ui.type(about); j.ui.settle()
    if who: j.ui.fill("field:Assignee (optional)", who)
    j.ui.press("button:Create Issue")
    row = j.until("the issue is stored", lambda: j.run.sql("SELECT * FROM issues WHERE title = ?", title))
    j.ui.wait("=field:Issue title...", gone=True)
    return row[0] if row else {"code": "?", "id": ""}


@journey("Issues")
def issues(j):
    w = j.ui
    open_issues(j)
    w.press("button:New Issue")
    j.check("New Issue opens with the caret in the title", (lambda t: (n := t.by_id.get(t.focus)) and n.label == "Issue title...")(w.tree()))
    w.key("Escape")
    j.check("Escape closes it", not w.has("field:Issue title..."))
    i = make(j, "Verify parser crash", "Reproduced with an empty payload.", "qa-bot")
    j.check("with its text and assignee", i.get("assignee") == "qa-bot" and "empty payload" in str(i), i)
    name = f"{i['code']} Verify parser crash"
    j.check("the row has its code", w.has("~" + name), w.tree().text()[-500:])
    make(j, "Second issue")
    w.press("button:Close panel")  # a new issue opens
    w.fill("field:Search issues (code, title, assignee)...", "parser")
    j.check("the search narrows the list", w.has("~" + name) and not w.has("button:~Second issue"))
    w.fill("field:Search issues (code, title, assignee)...", "no-such-issue")
    j.shows("No issues match", limit=3)
    w.fill("field:Search issues (code, title, assignee)...", "")
    w.press("button:Board")
    j.check("the board has both", w.has("~" + name) and w.has("~Second issue"))
    w.press("~" + name)
    j.shows("Reproduced with an empty payload.", called="a card opens the panel")
    j.picture("the panel")
    field = next((n for n in w.settle().nodes if "omment" in n.label and n.role in ("field", "group")), None)
    if j.check("the panel has a field for a comment", field):
        w.press(field)
        w.type("Confirmed root cause in tokenizer.")
        w.settle()
        w.press("button:Comment")
        j.until("the comment is stored", lambda: j.run.sql("SELECT * FROM issue_comments WHERE body = 'Confirmed root cause in tokenizer.'"))
    w.press("button:Close panel")
    j.check("the panel closes", not w.has("button:Close panel"))
    j.restart()
    open_issues(j)
    j.check("both are there after a restart", j.ui.has("~" + name) and j.ui.has("~Second issue"))


@journey("Issues")
def issue_state_and_priority(j):
    w = j.ui
    open_issues(j)
    i = make(j, "Change me")
    w.press(f"~{i['code']} Change me")
    w.press("button:~State: ")
    w.press("button:In Progress")
    state = lambda: j.run.sql("SELECT s.name FROM issues i JOIN issue_states s ON s.id = i.state_id WHERE i.id = ?", i["id"])
    j.until("the state is stored", lambda: state() and state()[0]["name"] == "In Progress")
    w.press("button:~Priority: ")
    w.press("button:Urgent")
    j.until("the priority is stored", lambda: j.run.sql("SELECT priority FROM issues WHERE id = ?", i["id"])[0]["priority"] != i["priority"])
    w.press("button:Close panel")
    w.press("button:Board")
    card = next(n for n in w.settle().nodes if "Change me" in n.label and n.role in ("button", "item"))
    todo = next((n for n in w.tree().nodes if n.label == "Add issue to Todo" or n.label == "New issue in Todo"), None)
    if j.check("the board has a Todo column", todo):
        w.drag(*card.middle, todo.x + todo.w / 2, card.middle[1])
        j.until("a card dragged to Todo is stored there", lambda: state()[0]["name"] == "Todo")


@journey("Issues")
def issue_made_by_an_agent(j):
    open_issues(j)
    a = j.run.mcp("issue_create", {"title": "Made by an agent"})
    j.check("the tool makes it", not a.get("result", {}).get("isError"), a)
    j.shows("Made by an agent", limit=4, called="it appears by itself")


@journey("Issues")
def last_label_off(j):
    """The original brings the last label back (docs/original-bugs.md, 16)."""
    w = j.ui
    open_issues(j)
    i = make(j, "Labelled")
    j.run.call("issue.labelUpsert", name="bug", color="#E5484D")
    on = lambda: j.run.sql("SELECT * FROM issue_label_assignments WHERE issue_id = ?", i["id"])
    labels = j.run.sql("SELECT * FROM issue_labels")
    if not j.check("there is a label to choose", labels): return
    j.ui.settle()
    name = labels[0]["name"]
    if not on():
        w.press(next(n for n in w.settle().nodes if n.label == "Labels" and n.role == "button"))
        w.press(name)
        w.key("Escape")
        j.until("a label is stored", on)
    j.picture("with a label")
    name = next(l["name"] for l in labels if l["id"] == on()[0]["label_id"])
    w.press(next(n for n in w.settle().nodes if n.label == "Labels" and n.role == "button"))
    w.press([n for n in w.settle().find(name) if n.role in ("button", "item", "switch")][-1])
    w.key("Escape")
    j.until("the last label is taken off", lambda: not on())
    j.restart()
    open_issues(j)
    j.ui.press(f"button:~{i['code']} Labelled")
    j.check("and stays off after a restart", not on() and name not in j.ui.settle().text().split("\n"))


def page(j, name): j.ui.press(next(n for n in j.ui.tree().find("button:" + name) if n.x < 20))


def with_pulls(j):
    repo = j.run.seed_repo("alpha")
    j.run.publish(repo)
    j.ui.press("button:Add a project")
    j.add_project(repo)
    page(j, "Pull requests")
    j.ui.press("button:Refresh")  # the list isn't fetched before, as in the original
    j.shows("Add new line", limit=12, called="the pull request is listed")
    return repo


@journey("Pull requests")
def read_and_comment_a_pull_request(j):
    w = j.ui
    with_pulls(j)
    w.fill("field:Filter PRs by title, branch, repo...", "nothing like it")
    j.check("the filter narrows", not w.has("button:Add new line"))
    w.fill("field:Filter PRs by title, branch, repo...", "")
    w.press("button:Add new line")
    j.shows("First look", called="the page shows the comments")
    w.fill("field:Add a comment on #7...", "Looks good from here")
    w.press("button:Comment")
    j.until("the comment reaches gh", lambda: "Looks good from here" in [c["body"] for c in j.run.pulls()[7]["comments"]])
    j.shows("Looks good from here", called="and the page")
    w.press("button:Diff (1)")
    j.shows("notes.txt", called="the diff lists the file")
    j.shows("from the feature branch", called="and shows the new line")
    w.press("button:Unified")
    j.shows("from the feature branch", called="in one column too")
    w.press("button:Approve")
    w.press("button:Submit Review")
    j.until("the approval reaches gh", lambda: j.run.pulls()[7]["reviewDecision"] == "APPROVED")
    w.press("button:Back to Pull requests")
    j.check("and one gets back", w.has("button:New PR"))


@journey("Pull requests")
def change_and_merge_a_pull_request(j):
    w = j.ui
    with_pulls(j)
    w.press("button:Add new line")
    w.press("button:Convert to Draft")
    j.until("it is a draft", lambda: j.run.pulls()[7]["isDraft"])
    w.press("button:Mark Ready for Review", limit=10)
    j.until("it is ready again", lambda: not j.run.pulls()[7]["isDraft"])
    w.press("button:Close PR", limit=10)
    j.until("it is closed", lambda: j.run.pulls()[7]["state"] == "CLOSED")
    w.press("button:Reopen PR", limit=10)
    j.until("it is open again", lambda: j.run.pulls()[7]["state"] == "OPEN")
    w.press("button:Squash & Merge", limit=10)
    j.until("it is merged", lambda: j.run.pulls()[7]["state"] == "MERGED")
    w.press("button:Back to Pull requests")
    w.press("button:Merged")
    j.shows("Add new line", called="the Merged tab has it")


@journey("Pull requests")
def open_a_pull_request(j):
    w = j.ui
    with_pulls(j)
    w.press("button:New PR")
    w.fill("field:Pull request title...", "Second one")
    w.fill("field:Head branch (e.g. feat/ui)", "feature")
    w.press("button:Create PR")
    row = j.until("gh has a second one", lambda: j.run.pulls().get(2) or next((p for p in j.run.pulls().values() if p["title"] == "Second one"), None))
    if row: j.equal("from the right branch", (row["headRefName"], row["baseRefName"]), ("feature", "main"))
    j.shows("Second one", limit=12, called="the list has it")


@journey("Automations")
def automations(j):
    w = j.ui
    page(j, "Automations")
    w.press("button:New Automation")
    w.fill("field:Daily PR Digest", "Say hello each day")
    w.press("~Instructions for the agent run...")
    w.type("Hello from the schedule")
    w.settle()
    w.press("button:Weekdays 9am")
    w.press("button:Save Automation")
    row = lambda: j.run.sql("SELECT * FROM automations WHERE name = 'Say hello each day'")
    a = j.until("it is stored", row)
    if not a: return
    j.check("with its schedule and words", "0 9 * * 1-5" in str(a[0]) and "Hello from the schedule" in str(a[0]), a[0])
    w.press("button:Run Now")
    runs = j.until("Run Now makes a run", lambda: j.run.sql("SELECT * FROM automation_runs"))
    if runs: j.until("which finishes", lambda: j.run.sql("SELECT status FROM automation_runs")[0]["status"] in ("completed", "succeeded", "success"), limit=20)
    if w.has("button:Close editor"): w.press("button:Close editor")
    j.restart()
    page(j, "Automations")
    rows = [n for n in j.ui.settle().find("button:~Say hello each day") if n.x > 240 and n.y > 80]
    if not j.check("it is there after a restart", rows): return
    j.ui.press(rows[0])
    j.ui.press("button:Delete")
    if j.ui.has("dialog:"): j.ui.press([n for n in j.ui.tree().find("button:~Delete")][-1])
    j.until("Delete takes it away", lambda: not row())
