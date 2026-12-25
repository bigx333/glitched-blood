"""The keyboard: the menu bar's shortcuts, which the menu gets before the window does, and Tab, Space and Escape."""
import time
from journeys_runner import journey
from ui import Failed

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


def focus(j):
    t = j.ui.settle()
    n = t.by_id.get(t.focus)
    return n.line() if n else "nothing"


def tab_to(j, name, most=70):
    """Goes on with Tab until the control has the focus."""
    for _ in range(most):
        t = j.ui.tree()
        n = t.by_id.get(t.focus)
        if n and n.role == "button" and n.label.startswith(name): return n
        j.ui.key("Tab", settle=False)
        time.sleep(0.04)
    raise Failed(f"Tab never came to {name!r}")


def open_and_leave(j, name):
    """Opens what a button opens with Space and closes it with Escape: it has the keyboard while it is open, and then the button has."""
    w = j.ui
    button = tab_to(j, name)
    what = button.label.split(":")[0]
    before = len(w.settle().nodes)
    w.key("Space")
    if not j.until(f"{what}: Space opens it", lambda: len(w.settle().nodes) > before + 1, limit=2.0): return
    for _ in range(2):  # the first may only close the tip of what has the focus
        w.key("Escape")
        if len(w.settle().nodes) <= before + 1: break
    j.until(f"{what}: Escape closes it", lambda: len(w.settle().nodes) <= before + 1, limit=2.0)
    j.until(f"{what}: the button has the focus again", lambda: f'"{button.label}"' in focus(j), limit=2.0)


@journey("Menu bar and shortcuts", daemons=("ours",))
def menus_and_pickers_by_keyboard(j):
    for name in ("Sidebar display options", "Claude Code usage limits", "Model: ", "Permissions: ", "Host: ", "Project: "): open_and_leave(j, name)


@journey("Menu bar and shortcuts", daemons=("ours",))
def menus_of_a_chat_by_keyboard(j):
    t = j.thread("One")
    j.turn(t["id"])
    for name in ("Thread actions", "Open pane tab", "Model: ", "Context ", "Workspace ", "Branch "): open_and_leave(j, name)
