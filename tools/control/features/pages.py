"""Issues, pull requests and automations."""
import json
import os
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


def page(j, name): j.page(name)


def with_pulls(j):
    repo = j.run.seed_repo("alpha")
    j.run.publish(repo)
    j.ui.press("button:Add a project")
    j.add_project(repo)
    page(j, "Pull requests")
    j.shows("Add new line", limit=12, called="the pull request is listed without asking for it")
    return repo


def lists(j):
    """The folders in which `gh` was asked for the list, in order."""
    return [x["start"]["cwd"] for x in j.run.heard("gh") if "start" in x and x["start"]["argv"][:2] == ["pr", "list"]]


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
def lists_load_by_themselves(j):
    """The original shows nothing until Refresh, and then the first project only."""
    w = j.ui
    first = with_pulls(j)
    j.equal("gh is asked once", lists(j), [first])
    page(j, "Issues")
    page(j, "Pull requests")
    w.settle()
    j.equal("and not again on coming back", lists(j), [first])
    second = j.run.seed_repo("beta")
    j.run.git(second, "remote", "add", "origin", "https://github.com/octo/alpha.git")
    page(j, "New thread")
    w.press("~Add a project") if w.has("~Add a project") else None
    if not w.has("button:Choose Folder…"):
        w.key("Cmd+K")
        w.type(">Add Project")
        w.settle()
        w.press("button:Add Project")
    j.add_project(second)
    page(j, "Pull requests")
    j.until("a new project's list comes by itself", lambda: lists(j) == [first, second])
    w.press("button:Refresh")
    j.until("Refresh asks for every project", lambda: sorted(lists(j)[2:]) == sorted([first, second]))


@journey("Pull requests")
def a_list_that_fails_says_why(j):
    repo = j.run.seed_repo("alpha")
    j.run.publish(repo)
    os.rename(j.run.dir + "/gh.json", j.run.dir + "/gh.away")  # the fake is signed out without it
    j.ui.press("button:Add a project")
    j.add_project(repo)
    page(j, "Pull requests")
    j.shows("Couldn't load pull requests", limit=12)
    j.shows("gh auth login", called="with what gh said")
    os.rename(j.run.dir + "/gh.away", j.run.dir + "/gh.json")
    j.ui.press("button:Refresh")
    j.shows("Add new line", limit=12, called="Refresh gets it once gh works")


@journey("Pull requests")
def guide_chat_and_reviews(j):
    w = j.ui
    with_pulls(j)
    w.press("button:Add new line")
    w.press("button:Guide")
    j.shows("Structured PR Walkthrough")
    j.shows("Walkthrough Guide for #7")
    w.press("button:Diff (1)")
    j.shows("from the feature branch")
    w.press("button:Request Changes")
    w.fill("field:Leave a review comment on notes.txt...", "Please say why")
    w.press("button:Submit Review")
    j.until("the request for changes reaches gh", lambda: j.run.pulls()[7]["reviewDecision"] == "CHANGES_REQUESTED")
    j.shows("Review submitted")
    w.press("button:Comment")
    field = "field:Leave a review comment on notes.txt..."
    j.equal("the field is empty again", w.one(field).value, "")
    w.fill(field, "About this line")
    w.press("button:Submit Review")
    # As a comment on that file, not on the pull request as in the original (docs/original-bugs.md, 122).
    sent = j.until("a comment on the file reaches gh", lambda: [c for c in j.run.pulls()[7].get("fileComments", []) if "About this line" in c["body"]])
    if sent: j.equal("as one on that file", sent[0]["path"], "notes.txt")
    w.press("button:Overview")
    j.shows("About this line", called="and the overview has it")
    about = [n for n in w.tree().nodes if n.label == "About this line"]
    j.check("with the name of its file", any(n.role == "text" and n.label == "notes.txt" and about and 0 < about[0].y - n.y < 60 for n in w.tree().nodes))
    w.press("button:Diff (1)")
    w.press("button:Toggle selection")
    j.check("a file can be marked as viewed", "checked" in w.one("button:Toggle selection").flags, w.one("button:Toggle selection").line())
    w.press("button:Chat with Nova")
    j.check("the chat opens", w.has("button:Open in Thread"))
    w.press("button:Close panel")
    j.check("and closes", not w.has("button:Open in Thread"))
    w.press("button:Chat with Nova")
    w.press("button:Open in Thread")
    j.until("Open in Thread starts one about the pull request", lambda: j.run.sql("SELECT * FROM threads WHERE title LIKE '%#7%' OR title LIKE '%Add new line%'"))
    j.check("and shows it", w.has("button:Chat"))


def with_owner(j):
    """The pull request's page, with a thread on its branch, which the daemon links to it with the next list."""
    repo = with_pulls(j)
    side = repo + "-feature"
    j.run.git(repo, "worktree", "add", "-q", side, "feature")
    project = j.run.sql("SELECT id FROM projects")[0]["id"]
    j.run.call("thread.create", projectId=project, title="Owner", worktreeMode="existing_worktree", worktreePath=side)
    j.ui.press("button:Refresh")
    j.ui.settle()
    j.ui.press("button:Add new line")
    return j.run.sql("SELECT id FROM threads WHERE title = 'Owner'")[0]["id"]


def change_gh(j, change):
    """Changes what the fake `gh` knows, in one step, as it may be reading."""
    path = j.run.dir + "/gh.json"
    state = json.load(open(path))
    change(state)
    with open(path + ".new", "w") as f: json.dump(state, f)
    os.replace(path + ".new", path)


@journey("Pull requests")
def autopilot_of_the_linked_thread(j):
    w = j.ui
    owner = with_owner(j)
    pull = j.run.pulls()[7]
    seen = {"state": "OPEN", "url": pull["url"], "headRefOid": pull["headRefOid"], "headRefName": "feature", "baseRefName": "main", "baseRefOid": j.run.git(j.run.dir + "/work/alpha", "rev-parse", "main"), "mergeable": "MERGEABLE", "reviewDecision": "",
            "headRepository": {"nameWithOwner": "octo/alpha"}, "isCrossRepository": False, "author": {"login": "octotester"}, "latestOpinionatedReviews": {"nodes": []}, "reviewThreads": {"nodes": []}, "commits": {"nodes": []}}
    change_gh(j, lambda s: s.update(graphql={"data": {"repository": {"pullRequest": seen}}}))  # nothing to fix
    now = lambda: j.run.call("pr.autopilot.get", threadId=owner) or {}
    if not j.until("the page has Autopilot", lambda: w.has("button:Autopilot")): return
    recheck = lambda: w.one("Recheck pull request")  # a group while it is disabled
    j.check("a recheck needs Autopilot", "disabled" in recheck().flags, recheck().line())
    w.press("button:Autopilot")
    j.until("Autopilot is stored for the thread", lambda: now().get("enabled") and now().get("prNumber") == 7)
    j.until("the daemon looks at the pull request", lambda: now().get("headSha") == pull["headRefOid"], limit=15)
    j.until("a recheck is possible now", lambda: "disabled" not in recheck().flags)
    asked = lambda: sum("start" in x and "graphql" in x["start"]["argv"] for x in j.run.heard("gh"))
    n = asked()
    w.press("button:Recheck pull request")
    j.until("Recheck asks gh again", lambda: asked() > n, limit=15)
    w.press("button:Autopilot")
    j.until("Autopilot is off again", lambda: not now().get("enabled"))
    w.press("button:Auto-Review")
    j.until("Auto-Review is stored by itself", lambda: now().get("autoReviewEnabled") and not now().get("enabled"))
    j.check("no agent got to work", not any(x.get("prompt") for x in j.run.heard("claude")) and not j.run.sql("SELECT * FROM messages WHERE thread_id = ?", owner))
    w.press("button:Chat with Nova")
    w.press("button:Open Linked Thread")
    j.until("Open Linked Thread shows the thread", lambda: w.has("button:Chat") and w.has("~Owner"))


@journey("Pull requests")
def ask_about_a_pull_request(j):
    w = j.ui
    with_pulls(j)
    w.press("button:Add new line")
    w.press("button:Chat with Nova")
    w.press("~Ask Nova to review diffs, explain changes, or fix failing checks...")
    w.type("Is this line safe?")
    w.settle()
    w.press("button:Open in Thread")
    j.until("the question is the thread's first message", lambda: "Is this line safe?" in str(j.run.sql("SELECT * FROM messages ORDER BY rowid LIMIT 1")))
    j.shows("Is this line safe?", called="and the thread shows it")


@journey("Pull requests")
def refused_words_stay(j):
    w = j.ui
    with_pulls(j)
    w.press("button:Add new line")
    w.press("button:Diff (1)")
    j.shows("from the feature branch")
    w.press("button:~Overview")
    j.shows("First look")
    kept = []
    change_gh(j, lambda s: kept.extend(s["pulls"]) or s.update(pulls=[]))
    field = "field:Add a comment on #7..."
    w.fill(field, "Keep these words")
    w.press("button:Comment")
    j.shows("Comment failed")
    j.shows("Could not resolve to a PullRequest", called="with what gh said")
    j.equal("the comment stays in its field", w.one(field).value, "Keep these words")
    w.press("button:Diff (1)")
    w.press("button:Request Changes")
    field = "field:Leave a review comment on notes.txt..."
    w.fill(field, "And these")
    w.press("button:Submit Review")
    j.shows("Review failed")
    j.equal("the review stays too", w.one(field).value, "And these")
    change_gh(j, lambda s: s.update(pulls=kept))
    w.press("button:Submit Review")
    j.until("and goes out once gh works", lambda: j.run.pulls()[7]["reviewDecision"] == "CHANGES_REQUESTED")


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


@journey("Issues")
def choose_the_project_of_a_new_issue(j):
    w = j.ui
    ids = {n: j.run.call("project.create", name=n, rootPath=j.run.seed_repo(n))["id"] for n in ("alpha", "beta")}
    open_issues(j)
    def made(title, choose):
        w.press(next(n for n in w.settle().find("button:New Issue")))
        w.press("button:~Project: ")
        w.press(choose)
        w.fill("field:Issue title...", title)
        w.press("button:Create Issue")
        row = j.until(f"{title} is stored", lambda: j.run.sql("SELECT * FROM issues WHERE title = ?", title))
        return (row[0]["project_id"] or "") if row else None
    j.equal("in the project that was chosen", made("For beta", "~beta"), ids["beta"])
    j.equal("and in none", made("For nobody", "~No project"), "")
    w.press(next(n for n in w.settle().find("button:New Issue")))
    w.press("button:~Project: ")
    j.picture("the choice")


@journey("Pull requests")
def choose_the_project_of_a_new_pull_request(j):
    w = j.ui
    with_pulls(j)
    j.run.call("project.create", name="beta", rootPath=j.run.seed_repo("beta"))
    j.run.call("project.create", name="gamma", repoUrl="https://example.invalid/org/gamma.git")
    w.press("button:New PR")
    w.press("button:~Project: ")
    j.shows("This project has no folder", called="one without a folder says why it can't be chosen")
    j.picture("the choice")
    w.press("~alpha")
    w.fill("field:Pull request title...", "From alpha")
    w.fill("field:Head branch (e.g. feat/ui)", "feature")
    w.press("button:Create PR")
    j.until("gh made it", lambda: any(p["title"] == "From alpha" for p in j.run.pulls().values()))
    where = [x["start"]["cwd"] for x in j.run.heard("gh") if "start" in x and x["start"]["argv"][:2] == ["pr", "create"]]
    j.check("in the folder of the project that was chosen", where and where[-1].endswith("alpha"), where)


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


@journey("Automations")
def templates_pause_and_cancel(j):
    w = j.ui
    page(j, "Automations")
    uses = w.settle().find("button:Use")
    if not j.equal("there are three templates", len(uses), 3): return
    w.press(uses[1])
    name = next(n for n in w.settle().nodes if n.role == "field" and n.value == "Test Failure Triage")
    j.check("a template fills the editor", name)
    j.equal("and makes nothing yet", j.run.sql("SELECT * FROM automations"), [])
    w.fill(name, "Wait for me")
    text = max((n for n in w.settle().nodes if n.role in ("field", "group") and "Instructions" in n.label), key=lambda n: n.h)
    w.fill(text, "[hang] Wait")
    w.press("button:Save Automation")
    row = lambda: j.run.sql("SELECT * FROM automations WHERE name = 'Wait for me'")
    if not j.until("Save Automation makes it", row): return
    w.press("button:Close editor") if w.has("button:Close editor") else None
    on = row()[0]["enabled"]
    w.press("button:Pause" if on else "button:Enable")
    j.until("Pause and Enable turn it", lambda: row()[0]["enabled"] != on)
    w.press("button:Enable" if on else "button:Pause")
    j.until("and back", lambda: row()[0]["enabled"] == on)
    w.press(next(n for n in w.settle().find("button:Wait for me") if n.x > 240))
    w.press("button:Run Now")
    run = lambda: j.run.sql("SELECT * FROM automation_runs")
    j.until("a run waits", lambda: run() and run()[0]["status"] in ("pending", "running"))
    w.press("button:Cancel Run", limit=10)
    j.shows("Automation run canceled")
    j.until("Cancel Run ends it", lambda: run()[0]["status"] not in ("pending", "running"))
    w.press("button:Open Thread")
    j.check("Open Thread shows what it did", w.has("button:Chat"))


@journey("Automations")
def an_edited_automation_asks_before_it_is_left(j):
    w = j.ui
    for name in ("First one", "Second one"): j.run.call("automation.create", name=name, prompt="Say hello", cronExpr="0 9 * * *", enabled=False)
    page(j, "Automations")
    row = lambda name: next(n for n in w.settle().find("button:~" + name) if n.x > 240 and n.y > 80)
    names = lambda: sorted(r["name"] for r in j.run.sql("SELECT name FROM automations"))
    asked = lambda: w.has("text:~Save changes to")
    title = lambda: next((n.value for n in w.settle().nodes if n.role == "field" and n.label == "Daily PR Digest"), None)
    j.shows("First one")
    w.press(row("First one"))
    w.press(row("Second one"))
    j.check("without edits another one opens at once", not asked() and title() == "Second one", title())
    w.fill("field:Daily PR Digest", "Second, edited")
    w.press(row("First one"))
    if not j.check("with edits there is a question", asked()): return
    j.picture("the question")
    w.press("button:Cancel")
    j.check("Cancel keeps the edits", not asked() and title() == "Second, edited", title())
    w.press("button:Close editor")
    w.press("button:Discard")
    j.check("Discard closes the editor", not asked() and not w.has("button:Close editor"))
    j.equal("and saves nothing", names(), ["First one", "Second one"])
    w.press(row("Second one"))
    j.equal("the edits are gone", title(), "Second one")
    w.fill("field:Daily PR Digest", "Second, saved")
    w.press(row("First one"))
    w.press("button:Save", limit=5)
    j.until("Save stores them", lambda: names() == ["First one", "Second, saved"])
    j.check("and the other one is open", not asked() and title() == "First one", title())
