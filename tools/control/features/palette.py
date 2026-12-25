"""The command palette."""
from journeys_runner import journey

FIELD = "field:~Search threads, issues"


@journey("Command palette", daemons=("ours",))
def command_palette(j):
    w = j.ui
    w.press("button:Command Palette")
    j.check("the top bar opens it", w.has(FIELD))
    w.key("Escape")
    j.check("Escape closes it", not w.has(FIELD) and w.has("What should we build?"))
    w.press("key=side/head/actions/search")
    j.check("the sidebar's magnifier opens it", w.has(FIELD))
    w.key("Escape")
    w.key("CmdOrCtrl+Shift+P")
    j.check("⇧⌘P opens it for actions", w.has(FIELD) and w.one(FIELD).value.startswith(">"), w.has(FIELD) and w.one(FIELD).line())
    w.type("Add Project")
    w.settle()
    j.check("actions are filtered", w.has("button:Add Project") and not w.has("button:New Captain"))
    w.key("Escape")
    w.key("CmdOrCtrl+K")
    w.type("Issues")
    w.settle()
    w.press("button:Issues", limit=3) if w.tree().find("button:Issues")[1:] == [] else w.press(w.tree().find("button:Issues")[-1])
    j.check("choosing a page goes there", w.has("button:Close Issues") and not w.has(FIELD))
    w.key("CmdOrCtrl+K")
    w.key("Down")
    w.key("Down")
    w.key("Enter")
    j.check("the arrows and Enter choose", not w.has(FIELD))


@journey("Command palette")
def palette_finds_threads(j):
    t = j.thread("Paint the shed")
    j.turn(t["id"])
    j.ui.press("button:New thread")
    j.ui.key("CmdOrCtrl+K")
    j.ui.type("shed")
    j.ui.settle()
    rows = [n for n in j.ui.tree().find("button:" + t["title"]) if n.x > 380 and 100 < n.y < 520]
    if j.check("a word of the title finds the thread", rows, j.ui.tree().text()[-600:]):
        j.ui.press(rows[0])
        j.shows("Echo: Paint the shed", called="and opens it")
