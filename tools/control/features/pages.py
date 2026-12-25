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


@journey("Pull requests", needs="the Pull requests page")
def pull_requests(j):
    j.ui.press("button:Pull requests")
    j.ui.one("button:Refresh", limit=2)


@journey("Automations", needs="the Automations page")
def automations(j):
    j.ui.press("button:Automations")
    j.ui.press("button:~New Automation", limit=2)
