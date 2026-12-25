"""Issues, pull requests and automations."""
from journeys_runner import journey


@journey("Issues", needs="the Issues page")
def issues(j):
    w = j.ui
    w.press("button:Issues")
    w.press("button:New Issue", limit=2)
    w.fill("field:~itle", "Verify parser crash")
    w.press("button:Create Issue")
    row = j.until("the issue is stored", lambda: j.run.sql("SELECT * FROM issues WHERE title = 'Verify parser crash'"))
    j.shows("Verify parser crash")
    w.press("button:Board")
    j.shows("Verify parser crash", called="the board has it too")
    w.press("~Verify parser crash")
    w.fill("field:~omment", "Confirmed root cause in tokenizer.")
    w.press("button:~omment")
    j.until("the comment is stored", lambda: j.run.sql("SELECT * FROM issue_comments WHERE body LIKE 'Confirmed root%'"))


@journey("Issues", needs="the Issues page")
def issue_made_by_an_agent(j):
    j.ui.press("button:Issues")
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
