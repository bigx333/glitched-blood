"""The menu bar's shortcuts. The menu gets them before the window does, so they take another way than a click."""
from journeys_runner import journey

FIELD = "field:~Search threads, issues"


def tabs(j): return [n.label for n in j.ui.settle().nodes if n.role == "button" and n.y < 16 and n.x >= 240 and 60 < n.w < 260 and n.label != "Local" and not n.label.startswith("Close ")]


@journey("Menu bar and shortcuts", daemons=("ours",))
def menu_shortcuts(j):
    w = j.ui
    w.key("Cmd+K")
    j.check("⌘K opens the palette", w.has(FIELD))
    w.type("shortcuts")
    w.settle()
    j.check("and one can type at once", w.has(FIELD) and w.one(FIELD).value == "shortcuts", w.has(FIELD) and w.one(FIELD).line())
    w.key("Escape")
    if w.has(FIELD): w.key("Escape")
    w.key("Cmd+,")
    j.check("⌘, opens Settings", w.has("button:Back to Workspace"))
    w.key("Cmd+N")
    j.check("⌘N goes to a new thread", w.has("What should we build?"))
    t = j.thread("One")
    j.turn(t["id"])
    before = tabs(j)
    w.key("Cmd+T")
    j.equal("⌘T opens a tab", len(tabs(j)), len(before) + 1)
    w.key("Cmd+W")
    j.equal("⌘W closes it", tabs(j), before)
    w.key("Cmd+Shift+T")
    j.equal("⇧⌘T brings it back", len(tabs(j)), len(before) + 1)
    w.key("Cmd+W")
    w.key("Cmd+B")
    j.check("⌘B hides the sidebar", not w.has("field:Filter threads..."))
    w.key("Cmd+B")
    shown = w.has("button:Diffs")
    w.key("Cmd+\\")
    j.check("⌘\\ turns the side panel", w.has("button:Diffs") != shown)
